package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"todoflow/backend/internal/auth"
	"todoflow/backend/internal/config"
	"todoflow/backend/internal/github"
	"todoflow/backend/internal/gitops"
	"todoflow/backend/internal/issue"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/platform/db/sqlcgen"
	"todoflow/backend/internal/platform/redis"
	"todoflow/backend/internal/workspace"
)

var nonBranchChars = regexp.MustCompile(`[^a-z0-9-]+`)

// Executor runs queued agent runs across LocalWorktree and Docker Sandbox providers.
type Executor struct {
	cfg        config.Config
	store      *db.Store
	rds        *redis.Client
	tokens     *auth.TokenManager
	workspaces *workspace.Service
	issues     *issue.Service
	git        github.GitProvider
	providers  map[string]SandboxProvider
}

func NewExecutor(
	cfg config.Config,
	store *db.Store,
	rds *redis.Client,
	tokens *auth.TokenManager,
	workspaces *workspace.Service,
	issues *issue.Service,
	gitProvider github.GitProvider,
	providers ...SandboxProvider,
) *Executor {
	pmap := make(map[string]SandboxProvider, len(providers))
	for _, p := range providers {
		if p != nil {
			pmap[p.Name()] = p
		}
	}
	return &Executor{
		cfg:        cfg,
		store:      store,
		rds:        rds,
		tokens:     tokens,
		workspaces: workspaces,
		issues:     issues,
		git:        gitProvider,
		providers:  pmap,
	}
}

// Execute claims and executes a queued AgentRun from start to finish.
func (e *Executor) Execute(ctx context.Context, payload redis.AgentRunTaskPayload) error {
	run, err := e.store.Queries.GetAgentRunRawByID(ctx, payload.AgentRunID)
	if err != nil {
		return fmt.Errorf("load agent run %s: %w", payload.AgentRunID, err)
	}
	if run.Status == "cancelled" || run.Status == "succeeded" {
		return nil
	}

	emitter := newRunEmitter(e.store, e.rds, run.ID)
	if err := emitter.initSeq(ctx); err != nil {
		slog.Warn("failed to initialize run event seq", "run_id", run.ID, "err", err)
	}

	// Check if cancellation was already requested while queued.
	if cancelled, _ := e.rds.IsRunCancelled(ctx, run.ID); cancelled {
		return e.markCancelled(ctx, run, emitter, "Run cancelled before execution started")
	}

	proj, err := e.store.Queries.GetProjectByID(ctx, sqlcgen.GetProjectByIDParams{
		ID:          run.ProjectID,
		WorkspaceID: run.WorkspaceID,
	})
	if err != nil {
		return e.failRun(ctx, run, emitter, nil, fmt.Errorf("load project: %w", err))
	}

	detail, err := e.issues.GetDetail(ctx, run.WorkspaceID, run.IssueID)
	if err != nil {
		return e.failRun(ctx, run, emitter, nil, fmt.Errorf("load issue detail: %w", err))
	}

	provider, ok := e.providers[run.SandboxProvider]
	if !ok {
		return e.failRun(ctx, run, emitter, nil, fmt.Errorf("sandbox provider %q is not configured", run.SandboxProvider))
	}

	runner, err := GetRunner(run.RunnerType)
	if err != nil {
		return e.failRun(ctx, run, emitter, nil, err)
	}

	mcpEndpoint := e.cfg.MCPPublicURL
	if provider.Name() == "docker" {
		mcpEndpoint = e.cfg.MCPSandboxURL
	}

	if preflight, ok := runner.(PreflightRunner); ok {
		if err := preflight.Preflight(ctx, RunnerInput{
			IssueKey:        detail.Issue.IssueKey,
			MCPEndpoint:     mcpEndpoint,
			Model:           strings.TrimSpace(run.Model),
			ReasoningEffort: strings.TrimSpace(run.ReasoningEffort),
			IsSandboxed:     provider.Name() == "docker",
		}); err != nil {
			return e.failRun(ctx, run, emitter, nil, fmt.Errorf("runner MCP preflight failed: %w", err))
		}
	}

	// Setup cancellation listener + hard execution timeout.
	timeout := e.cfg.SandboxTimeout
	if timeout <= 0 {
		timeout = 20 * time.Minute
	}
	runCtx, cancelTimeout := context.WithTimeout(ctx, timeout)
	defer cancelTimeout()

	cancelFlag := &atomicCancel{}
	stopCancelWatch := e.watchCancelSignal(runCtx, run.ID, cancelTimeout, cancelFlag)
	defer stopCancelWatch()

	now := time.Now().UTC()
	branchMode := strings.TrimSpace(run.BranchMode)
	if branchMode == "" || provider.Name() == "docker" {
		branchMode = "new_branch"
	}
	isActiveBranchMode := provider.Name() == "local_worktree" && branchMode == "active_branch"

	var branchName string
	if !isActiveBranchMode {
		branchName = BuildBranchName(detail.Issue.IssueKey, detail.Issue.Title, run.ID)
	}

	_, err = e.store.Queries.UpdateAgentRunState(ctx, sqlcgen.UpdateAgentRunStateParams{
		ID:         run.ID,
		Status:     "provisioning",
		BranchName: pgTextVal(branchName),
		StartedAt:  &now,
	})
	if err != nil {
		return e.failRun(ctx, run, emitter, nil, fmt.Errorf("mark provisioning: %w", err))
	}
	switch {
	case isActiveBranchMode:
		emitter.emitStatus(ctx, "provisioning", fmt.Sprintf("Checking active branch in %s for %s (in-place mode)", proj.LocalRepoPath, detail.Issue.IssueKey))
	case provider.Name() == "local_worktree":
		emitter.emitStatus(ctx, "provisioning", fmt.Sprintf("Preparing git worktree from %s for %s (branch %s)", proj.LocalRepoPath, detail.Issue.IssueKey, branchName))
	default:
		emitter.emitStatus(ctx, "provisioning", fmt.Sprintf("Starting isolated Docker container and cloning %s/%s (branch %s)", proj.RepoOwner, proj.RepoName, branchName))
	}

	// Resolve secrets (BYOK LLM key, GitHub clone token, scoped MCP run token).
	llmProvider, llmKey := e.resolveLLMKey(ctx, run.WorkspaceID, run.RunnerType, run.Model)
	mcpRunToken, err := e.tokens.GenerateRunToken(run.WorkspaceID, run.IssueID, run.ID, timeout+5*time.Minute)
	if err != nil {
		return e.failRun(ctx, run, emitter, nil, fmt.Errorf("mint scoped MCP run token: %w", err))
	}

	var gitInst github.Installation
	var gitToken string
	var repoCloneURL string
	if provider.Name() == "docker" {
		if proj.RepoOwner == "" || proj.RepoName == "" {
			return e.failRun(ctx, run, emitter, nil, errors.New("project repo_owner and repo_name are required for github_docker mode"))
		}
		repoCloneURL = fmt.Sprintf("https://github.com/%s/%s.git", proj.RepoOwner, proj.RepoName)
		gitInst, gitToken, err = e.resolveGitHubToken(ctx, run.WorkspaceID, proj)
		if err != nil {
			return e.failRun(ctx, run, emitter, nil, err)
		}
	}

	redactor := NewRedactor(llmKey, gitToken, mcpRunToken)
	emitter.setRedactor(redactor)

	spec := SandboxSpec{
		RunID:         run.ID.String(),
		IssueKey:      detail.Issue.IssueKey,
		BranchName:    branchName,
		BaseBranch:    proj.DefaultBranch,
		BranchMode:    branchMode,
		LocalRepoPath: proj.LocalRepoPath,
		RepoCloneURL:  repoCloneURL,
		GitAuthToken:  gitToken,
		Image:         e.cfg.SandboxDockerImage,
		CPULimitNano:  e.cfg.SandboxCPULimitNano,
		MemoryBytes:   e.cfg.SandboxMemoryBytes,
		Timeout:       timeout,
	}

	handle, err := provider.Provision(runCtx, spec)
	if err != nil {
		if cancelFlag.IsSet() {
			return e.markCancelled(ctx, run, emitter, "Run cancelled during provisioning")
		}
		return e.failRun(ctx, run, emitter, redactor, fmt.Errorf("provision %s: %w", provider.Name(), err))
	}

	if strings.TrimSpace(handle.BranchName) != "" {
		branchName = strings.TrimSpace(handle.BranchName)
	}
	baseBranch := strings.TrimSpace(handle.BaseBranch)
	if baseBranch == "" {
		baseBranch = proj.DefaultBranch
	}

	// Ensure docker containers are always destroyed; local worktrees are kept only on success for user review.
	// In-place runs never touch or destroy the primary local repository.
	cleanupOnExit := provider.Name() == "docker"
	defer func() {
		if cleanupOnExit && !handle.InPlace {
			destroyCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if dErr := provider.Destroy(destroyCtx, handle); dErr != nil {
				slog.Warn("failed to destroy sandbox", "provider", provider.Name(), "sandbox_id", handle.ID, "err", dErr)
			}
		}
	}()

	var worktreePath string
	if provider.Name() == "local_worktree" && !handle.InPlace {
		worktreePath = handle.WorkDir
	}

	_, err = e.store.Queries.UpdateAgentRunState(ctx, sqlcgen.UpdateAgentRunStateParams{
		ID:            run.ID,
		Status:        "running",
		SandboxID:     pgTextVal(handle.ID),
		BranchName:    pgTextVal(branchName),
		BaseBranch:    pgTextVal(baseBranch),
		WorktreePath:  pgtype.Text{String: worktreePath, Valid: true},
		BaseCommitSha: pgTextVal(handle.BaseCommit),
	})
	if err != nil {
		if !handle.InPlace {
			cleanupOnExit = true
		}
		return e.failRun(ctx, run, emitter, redactor, fmt.Errorf("mark running: %w", err))
	}

	baseShort := handle.BaseCommit
	if len(baseShort) > 7 {
		baseShort = baseShort[:7]
	}
	if baseShort == "" {
		baseShort = "unborn"
	}
	runnerLabel := runner.Name()
	if strings.TrimSpace(run.Model) != "" {
		runnerLabel += " (" + strings.TrimSpace(run.Model) + ")"
	}
	if strings.TrimSpace(run.ReasoningEffort) != "" {
		runnerLabel += " [" + strings.TrimSpace(run.ReasoningEffort) + "]"
	}
	if handle.InPlace {
		emitter.emitStatus(ctx, "running", fmt.Sprintf("Workspace ready in-place on active branch %s (%s @ %s). Launching %s (MCP: %s)", branchName, handle.WorkDir, baseShort, runnerLabel, mcpEndpoint))
	} else {
		emitter.emitStatus(ctx, "running", fmt.Sprintf("Workspace ready (%s @ %s, base: %s). Launching %s (MCP: %s)", handle.WorkDir, baseShort, baseBranch, runnerLabel, mcpEndpoint))
	}

	prompt := BuildAgentPrompt(proj, detail, branchName, baseBranch, branchMode)
	runnerIn := RunnerInput{
		IssueKey:        detail.Issue.IssueKey,
		Prompt:          prompt,
		MCPEndpoint:     mcpEndpoint,
		MCPRunToken:     mcpRunToken,
		Model:           strings.TrimSpace(run.Model),
		ReasoningEffort: strings.TrimSpace(run.ReasoningEffort),
		LLMProvider:     llmProvider,
		LLMAPIKey:       llmKey,
		RepoDir:         handle.WorkDir,
		IsSandboxed:     provider.Name() == "docker",
	}

	cmd := runner.BuildCommand(runnerIn)
	env := runner.BuildEnv(runnerIn)

	execRes, execErr := provider.Exec(runCtx, handle, cmd, env, func(stream, line string) {
		emitter.emitLog(ctx, stream, line)
	})
	if cancelFlag.IsSet() {
		if !handle.InPlace {
			cleanupOnExit = true
		}
		return e.markCancelled(ctx, run, emitter, "Run cancelled by user")
	}
	if execErr != nil || execRes.ExitCode != 0 {
		if !handle.InPlace {
			cleanupOnExit = true
		}
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return e.failRun(ctx, run, emitter, redactor, fmt.Errorf("agent execution timed out after %s", timeout))
		}
		if execErr != nil {
			return e.failRun(ctx, run, emitter, redactor, fmt.Errorf("agent execution error: %w", execErr))
		}
		detailErr := summarizeRunnerFailure(execRes.Stderr, execRes.Stdout)
		if detailErr != "" {
			return e.failRun(ctx, run, emitter, redactor, fmt.Errorf("agent runner exited with code %d: %s", execRes.ExitCode, detailErr))
		}
		return e.failRun(ctx, run, emitter, redactor, fmt.Errorf("agent runner exited with code %d", execRes.ExitCode))
	}

	emitter.emitStatus(ctx, "running", "Runner finished. Inspecting git status and capturing diff...")

	var headSHA, diffStat string
	var hasChanges bool
	if handle.InPlace {
		// In-place runs intentionally skip auto-commit so the user can inspect and commit manually.
		headSHA, diffStat, hasChanges, err = e.inspectInPlaceChanges(runCtx, handle.WorkDir, handle.BaseCommit)
		if err != nil {
			return e.failRun(ctx, run, emitter, redactor, fmt.Errorf("inspect local working tree diff: %w", err))
		}
	} else {
		// Capture uncommitted work, calculate diff, and push/create PR if running in GitHub Docker mode.
		headSHA, diffStat, err = e.finalizeGitChanges(runCtx, provider, handle, detail.Issue.IssueKey, detail.Issue.Title)
		if err != nil {
			cleanupOnExit = true
			return e.failRun(ctx, run, emitter, redactor, fmt.Errorf("finalize git changes: %w", err))
		}
		hasChanges = headSHA != "" && headSHA != handle.BaseCommit
	}

	var prResult github.PRResult
	if provider.Name() == "docker" && hasChanges {
		emitter.emitStatus(ctx, "running", fmt.Sprintf("Pushing branch %s and opening Pull Request", branchName))
		if err := e.pushBranchFromProvider(runCtx, provider, handle, branchName, gitToken); err != nil {
			return e.failRun(ctx, run, emitter, redactor, fmt.Errorf("git push failed: %w", err))
		}
		prBody := buildPRBody(detail, diffStat)
		prResult, err = e.git.CreatePullRequest(runCtx, gitInst, github.CreatePRRequest{
			Owner:      proj.RepoOwner,
			Repo:       proj.RepoName,
			HeadBranch: branchName,
			BaseBranch: baseBranch,
			Title:      fmt.Sprintf("[%s] %s", detail.Issue.IssueKey, detail.Issue.Title),
			Body:       prBody,
		})
		if err != nil {
			return e.failRun(ctx, run, emitter, redactor, fmt.Errorf("create pull request: %w", err))
		}
	}

	summary := buildRunSummary(provider.Name(), runner.Name(), run.Model, run.ReasoningEffort, branchName, diffStat, prResult.URL, hasChanges, handle.InPlace)
	finishedAt := time.Now().UTC()

	_, err = e.store.Queries.UpdateAgentRunState(ctx, sqlcgen.UpdateAgentRunStateParams{
		ID:            run.ID,
		Status:        "succeeded",
		BranchName:    pgTextVal(branchName),
		BaseBranch:    pgTextVal(baseBranch),
		PrUrl:         pgTextVal(prResult.URL),
		Summary:       pgTextVal(summary),
		WorktreePath:  pgtype.Text{String: worktreePath, Valid: true},
		DiffSummary:   pgTextVal(diffStat),
		BaseCommitSha: pgTextVal(handle.BaseCommit),
		HeadCommitSha: pgTextVal(headSHA),
		FinishedAt:    &finishedAt,
	})
	if err != nil {
		return fmt.Errorf("update succeeded state: %w", err)
	}

	// Move issue to in_review and attach branch/PR metadata.
	inReview := "in_review"
	updateReq := issue.UpdateIssueRequest{
		Status:     &inReview,
		BranchName: &branchName,
	}
	if prResult.URL != "" {
		updateReq.PrURL = &prResult.URL
		updateReq.PrNumber = &prResult.Number
	}
	if _, uErr := e.issues.Update(ctx, run.WorkspaceID, run.IssueID, updateReq); uErr != nil {
		slog.Warn("failed to update issue to in_review", "issue_id", run.IssueID, "err", uErr)
	}

	if _, cErr := e.issues.AddComment(ctx, run.WorkspaceID, run.IssueID, "agent", nil, &run.ID, summary); cErr != nil {
		slog.Warn("failed to add agent summary comment", "issue_id", run.IssueID, "err", cErr)
	}

	emitter.emitStatus(ctx, "succeeded", summary)
	return nil
}

func (e *Executor) inspectInPlaceChanges(
	ctx context.Context,
	repoDir, baseCommit string,
) (headSHA string, diffStat string, hasChanges bool, err error) {
	diffStat, _, hasChanges, err = gitops.ReadWorkingTreeDiff(ctx, repoDir, baseCommit)
	if err != nil {
		return "", "", false, err
	}
	if out, revErr := gitops.RunGit(ctx, repoDir, "rev-parse", "HEAD"); revErr == nil {
		headSHA = strings.TrimSpace(out)
	}
	return headSHA, diffStat, hasChanges, nil
}

func (e *Executor) finalizeGitChanges(
	ctx context.Context,
	provider SandboxProvider,
	handle SandboxHandle,
	issueKey, title string,
) (headSHA string, diffStat string, err error) {
	st, err := provider.Exec(ctx, handle, []string{"git", "status", "--porcelain"}, nil, nil)
	if err != nil {
		return "", "", fmt.Errorf("git status: %w", err)
	}
	if strings.TrimSpace(st.Stdout) != "" {
		if addRes, err := provider.Exec(ctx, handle, []string{"git", "add", "-A"}, nil, nil); err != nil || addRes.ExitCode != 0 {
			return "", "", fmt.Errorf("git add failed (%v): %s", err, addRes.Stderr)
		}
		commitMsg := fmt.Sprintf("[%s] %s", issueKey, title)
		// Pass author config ephemerally via -c so local worktrees never mutate the main repo's .git/config.
		commitArgs := []string{
			"git",
			"-c", "user.name=Kova Agent",
			"-c", "user.email=agent@kova.local",
			"commit", "-m", commitMsg,
		}
		if cmRes, err := provider.Exec(ctx, handle, commitArgs, nil, nil); err != nil || cmRes.ExitCode != 0 {
			return "", "", fmt.Errorf("git commit failed (%v): %s", err, cmRes.Stderr)
		}
	}

	revRes, err := provider.Exec(ctx, handle, []string{"git", "rev-parse", "HEAD"}, nil, nil)
	if err != nil || revRes.ExitCode != 0 {
		return "", "", fmt.Errorf("git rev-parse HEAD failed (%v): %s", err, revRes.Stderr)
	}
	headSHA = strings.TrimSpace(revRes.Stdout)

	if handle.BaseCommit != "" && headSHA != "" && handle.BaseCommit != headSHA {
		diffRes, err := provider.Exec(ctx, handle, []string{"git", "diff", "--stat", handle.BaseCommit + ".." + headSHA}, nil, nil)
		if err == nil && diffRes.ExitCode == 0 {
			diffStat = strings.TrimSpace(diffRes.Stdout)
		}
	}
	return headSHA, diffStat, nil
}

func (e *Executor) pushBranchFromProvider(
	ctx context.Context,
	provider SandboxProvider,
	handle SandboxHandle,
	branchName, token string,
) error {
	// Pass credentials cleanly via GIT_ASKPASS shell script without embedding tokens in remotes or logs.
	env := map[string]string{
		"GIT_TERMINAL_PROMPT": "0",
		"GIT_ASKPASS_TOKEN":   token,
	}
	cmd := []string{
		"sh", "-c",
		`ASKPASS=$(mktemp); trap 'rm -f "$ASKPASS"' EXIT; printf '#!/bin/sh\ncase "$1" in\n*Username*) echo "x-access-token" ;;\n*) echo "$GIT_ASKPASS_TOKEN" ;;\nesac\n' > "$ASKPASS"; chmod +x "$ASKPASS"; GIT_ASKPASS="$ASKPASS" git push -u origin "$1"`,
		"sh", branchName,
	}
	res, err := provider.Exec(ctx, handle, cmd, env, nil)
	if err != nil || res.ExitCode != 0 {
		return fmt.Errorf("push exited %d (%v): %s", res.ExitCode, err, strings.TrimSpace(res.Stderr))
	}
	return nil
}

func (e *Executor) resolveLLMKey(ctx context.Context, workspaceID uuid.UUID, runnerType, model string) (provider string, key string) {
	if e.workspaces == nil {
		return "", ""
	}
	var candidates []string
	switch runnerType {
	case "claude_code":
		candidates = []string{"anthropic"}
	case "codex":
		candidates = []string{"openai"}
	case "agy":
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "claude-") {
			candidates = []string{"anthropic", "google"}
		} else {
			candidates = []string{"google", "anthropic"}
		}
	case "opencode":
		candidates = []string{"anthropic", "openai", "google"}
		lowerModel := strings.ToLower(strings.TrimSpace(model))
		switch {
		case strings.HasPrefix(lowerModel, "openai/"):
			candidates = []string{"openai", "anthropic", "google"}
		case strings.HasPrefix(lowerModel, "google/"):
			candidates = []string{"google", "anthropic", "openai"}
		}
	default:
		return "", ""
	}
	for _, p := range candidates {
		val, err := e.workspaces.GetDecryptedSecret(ctx, workspaceID, p)
		if err == nil && strings.TrimSpace(val) != "" {
			return p, strings.TrimSpace(val)
		}
	}
	return "", ""
}

func (e *Executor) resolveGitHubToken(ctx context.Context, workspaceID uuid.UUID, proj sqlcgen.Project) (github.Installation, string, error) {
	if e.git == nil {
		return github.Installation{}, "", errors.New("github provider is not configured")
	}
	if proj.GithubInstallationID != nil {
		instRow, err := e.store.Queries.GetGitHubInstallationByID(ctx, sqlcgen.GetGitHubInstallationByIDParams{
			ID:          *proj.GithubInstallationID,
			WorkspaceID: workspaceID,
		})
		if err == nil {
			var instID int64
			if instRow.InstallationID.Valid {
				instID = instRow.InstallationID.Int64
			}
			inst := github.Installation{
				AuthMode:       instRow.AuthMode,
				InstallationID: instID,
				AccountLogin:   instRow.AccountLogin,
			}
			tok, tokErr := e.git.GetCloneToken(ctx, inst)
			if tokErr == nil && tok != "" {
				inst.AccessToken = tok
				return inst, tok, nil
			}
		}
	}

	if e.workspaces != nil {
		pat, err := e.workspaces.GetDecryptedSecret(ctx, workspaceID, "github_pat")
		if err == nil && strings.TrimSpace(pat) != "" {
			inst := github.Installation{
				AuthMode:    "pat_fallback",
				AccessToken: strings.TrimSpace(pat),
			}
			tok, tokErr := e.git.GetCloneToken(ctx, inst)
			if tokErr != nil {
				return github.Installation{}, "", tokErr
			}
			return inst, tok, nil
		}
	}

	return github.Installation{}, "", errors.New("GitHub PAT or GitHub App installation is required for github_docker mode")
}

func (e *Executor) failRun(ctx context.Context, run sqlcgen.AgentRun, emitter *runEmitter, redactor *Redactor, cause error) error {
	msg := cause.Error()
	if redactor != nil {
		msg = redactor.Redact(msg)
	}
	finished := time.Now().UTC()
	_, _ = e.store.Queries.UpdateAgentRunState(ctx, sqlcgen.UpdateAgentRunStateParams{
		ID:           run.ID,
		Status:       "failed",
		ErrorMessage: pgTextVal(msg),
		FinishedAt:   &finished,
	})
	emitter.emitStatus(ctx, "failed", msg)
	return nil // Do not requeue deterministic failures in Asynq
}

func (e *Executor) markCancelled(ctx context.Context, run sqlcgen.AgentRun, emitter *runEmitter, msg string) error {
	finished := time.Now().UTC()
	_, _ = e.store.Queries.UpdateAgentRunState(ctx, sqlcgen.UpdateAgentRunStateParams{
		ID:           run.ID,
		Status:       "cancelled",
		ErrorMessage: pgTextVal(msg),
		FinishedAt:   &finished,
	})
	emitter.emitStatus(ctx, "cancelled", msg)
	return nil
}

func (e *Executor) watchCancelSignal(ctx context.Context, runID uuid.UUID, cancelFn context.CancelFunc, flag *atomicCancel) func() {
	ps := e.rds.SubscribeRunCancel(ctx, runID)
	if ps == nil {
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		defer func() { _ = ps.Close() }()
		ch := ps.Channel()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case _, ok := <-ch:
				if !ok {
					return
				}
				flag.Set()
				cancelFn()
				return
			}
		}
	}()
	return func() {
		close(done)
	}
}

// BuildBranchName creates a clean, collision-free Git branch name for an agent run.
func BuildBranchName(issueKey, title string, runID uuid.UUID) string {
	keySlug := strings.ToLower(strings.TrimSpace(issueKey))
	titleSlug := strings.ToLower(strings.TrimSpace(title))
	titleSlug = nonBranchChars.ReplaceAllString(titleSlug, "-")
	titleSlug = strings.Trim(titleSlug, "-")
	if len(titleSlug) > 32 {
		titleSlug = strings.Trim(titleSlug[:32], "-")
	}
	suffix := strings.ReplaceAll(runID.String(), "-", "")
	if len(suffix) > 6 {
		suffix = suffix[len(suffix)-6:]
	}
	if titleSlug == "" {
		return fmt.Sprintf("todoflow/%s-%s", keySlug, suffix)
	}
	return fmt.Sprintf("todoflow/%s-%s-%s", keySlug, titleSlug, suffix)
}

func buildPRBody(detail issue.IssueDetailDTO, diffStat string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## TodoFlow Issue %s\n\n", detail.Issue.IssueKey)
	fmt.Fprintf(&b, "**Title:** %s\n\n", detail.Issue.Title)
	if strings.TrimSpace(detail.Issue.Description) != "" {
		fmt.Fprintf(&b, "### Description\n%s\n\n", strings.TrimSpace(detail.Issue.Description))
	}
	if diffStat != "" {
		fmt.Fprintf(&b, "### Diff Summary\n```text\n%s\n```\n", diffStat)
	}
	return b.String()
}

func buildRunSummary(providerName, runnerName, model, effort, branchName, diffStat, prURL string, hasChanges, inPlace bool) string {
	var b strings.Builder
	runnerDesc := runnerName
	if strings.TrimSpace(model) != "" {
		runnerDesc += " / " + strings.TrimSpace(model)
	}
	if strings.TrimSpace(effort) != "" {
		runnerDesc += " (" + strings.TrimSpace(effort) + ")"
	}
	if inPlace {
		fmt.Fprintf(&b, "Agent run (%s via %s) completed in-place on active branch `%s`.", runnerDesc, providerName, branchName)
	} else {
		fmt.Fprintf(&b, "Agent run (%s via %s) completed on branch `%s`.", runnerDesc, providerName, branchName)
	}
	if !hasChanges {
		b.WriteString("\n\nNo code modifications were produced.")
		return b.String()
	}
	if prURL != "" {
		fmt.Fprintf(&b, "\n\nPull Request opened: %s", prURL)
	} else if inPlace {
		b.WriteString("\n\nChanges were left uncommitted in the local working tree for manual review and commit.")
	} else {
		b.WriteString("\n\nChanges are committed locally and ready for review.")
	}
	if diffStat != "" {
		fmt.Fprintf(&b, "\n\n```text\n%s\n```", diffStat)
	}
	return b.String()
}

func pgTextVal(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

func summarizeRunnerFailure(stderr, stdout string) string {
	for _, src := range []string{stderr, stdout} {
		lines := strings.Split(strings.TrimSpace(src), "\n")
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			lower := strings.ToLower(trimmed)
			if strings.HasPrefix(lower, "error:") || strings.HasPrefix(lower, "fatal:") {
				if len(trimmed) > 350 {
					return trimmed[:350]
				}
				return trimmed
			}
		}
	}
	for _, src := range []string{stderr, stdout} {
		var nonEmpty []string
		for _, line := range strings.Split(strings.TrimSpace(src), "\n") {
			if t := strings.TrimSpace(line); t != "" {
				nonEmpty = append(nonEmpty, t)
			}
		}
		if len(nonEmpty) > 0 {
			start := 0
			if len(nonEmpty) > 3 {
				start = len(nonEmpty) - 3
			}
			joined := strings.Join(nonEmpty[start:], " | ")
			if len(joined) > 350 {
				return joined[:350]
			}
			return joined
		}
	}
	return ""
}

type atomicCancel struct {
	mu  sync.Mutex
	set bool
}

func (a *atomicCancel) Set() {
	a.mu.Lock()
	a.set = true
	a.mu.Unlock()
}

func (a *atomicCancel) IsSet() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.set
}

type runEmitter struct {
	store    *db.Store
	rds      *redis.Client
	runID    uuid.UUID
	redactor *Redactor
	mu       sync.Mutex
	seq      int32
}

func newRunEmitter(store *db.Store, rds *redis.Client, runID uuid.UUID) *runEmitter {
	return &runEmitter{store: store, rds: rds, runID: runID}
}

func (e *runEmitter) setRedactor(r *Redactor) {
	e.mu.Lock()
	e.redactor = r
	e.mu.Unlock()
}

func (e *runEmitter) initSeq(ctx context.Context) error {
	maxSeq, err := e.store.Queries.GetMaxAgentRunEventSeq(ctx, e.runID)
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.seq = maxSeq
	e.mu.Unlock()
	return nil
}

func (e *runEmitter) emitStatus(ctx context.Context, status, message string) {
	e.emit(ctx, "status", map[string]any{
		"status":  status,
		"message": message,
	})
}

func (e *runEmitter) emitLog(ctx context.Context, stream, line string) {
	evType := "stdout"
	if stream == "stderr" {
		evType = "stderr"
	}
	e.emit(ctx, evType, map[string]any{
		"line": line,
	})
}

func (e *runEmitter) emit(ctx context.Context, eventType string, payload map[string]any) {
	e.mu.Lock()
	e.seq++
	seq := e.seq
	redactor := e.redactor
	e.mu.Unlock()

	if redactor != nil {
		for k, v := range payload {
			if s, ok := v.(string); ok {
				payload[k] = redactor.Redact(s)
			}
		}
	}

	rawPayload, _ := json.Marshal(payload)
	persistCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	row, err := e.store.Queries.InsertAgentRunEvent(persistCtx, sqlcgen.InsertAgentRunEventParams{
		AgentRunID: e.runID,
		Seq:        seq,
		EventType:  eventType,
		Payload:    rawPayload,
	})
	if err != nil {
		slog.Warn("failed to persist agent run event", "run_id", e.runID, "seq", seq, "err", err)
		return
	}

	dto := struct {
		ID         int64          `json:"id"`
		AgentRunID uuid.UUID      `json:"agent_run_id"`
		Seq        int32          `json:"seq"`
		EventType  string         `json:"event_type"`
		Payload    map[string]any `json:"payload"`
		CreatedAt  time.Time      `json:"created_at"`
	}{
		ID:         row.ID,
		AgentRunID: row.AgentRunID,
		Seq:        row.Seq,
		EventType:  row.EventType,
		Payload:    payload,
		CreatedAt:  row.CreatedAt,
	}
	if dtoBytes, mErr := json.Marshal(dto); mErr == nil {
		_ = e.rds.PublishRunEvent(persistCtx, e.runID, dtoBytes)
	}
}
