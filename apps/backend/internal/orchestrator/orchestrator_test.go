package orchestrator

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/joho/godotenv"

	"todoflow/backend/internal/agentrun"
	"todoflow/backend/internal/auth"
	"todoflow/backend/internal/config"
	"todoflow/backend/internal/github"
	"todoflow/backend/internal/gitops"
	"todoflow/backend/internal/issue"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/platform/middleware"
	"todoflow/backend/internal/platform/redis"
	"todoflow/backend/internal/project"
	"todoflow/backend/internal/workspace"
)

func TestRedactorMasksSecretsAndURLEncoded(t *testing.T) {
	secretA := "sk-ant-secret-key+123/abc="
	secretB := "tfr_short_run_token_xyz"
	r := NewRedactor(secretA, secretB, "tiny")

	raw := "Connecting with key=" + secretA + " url_key=sk-ant-secret-key%2B123%2Fabc%3D and bearer " + secretB + " tiny"
	redacted := r.Redact(raw)

	if strings.Contains(redacted, secretA) || strings.Contains(redacted, secretB) || strings.Contains(redacted, "%2B") {
		t.Fatalf("secret leaked in redacted output: %s", redacted)
	}
	if !strings.Contains(redacted, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] marker in %s", redacted)
	}
	if !strings.Contains(redacted, "tiny") {
		t.Fatalf("short non-secret word should remain intact: %s", redacted)
	}
}

func initTempGitRepo(t *testing.T) string {
	t.Helper()
	repoDir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %s (%v)", args, string(out), err)
		}
	}
	run("init", "-b", "main")
	run("config", "user.name", "Test Author")
	run("config", "user.email", "test@todoflow.local")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# Test Repo\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	run("add", "README.md")
	run("commit", "-m", "initial commit")
	return repoDir
}

func TestLocalWorktreeProviderIsolationAndMerge(t *testing.T) {
	repoDir := initTempGitRepo(t)
	worktreeBase := t.TempDir()
	provider := NewLocalWorktreeProvider([]string{filepath.Dir(repoDir)}, worktreeBase)

	// Disallowed root must be rejected.
	if _, err := gitops.ValidateRepoPath([]string{"/nonexistent-allowed-root"}, repoDir); err == nil {
		t.Fatal("expected ValidateRepoPath to reject path outside allowedRoots")
	}

	ctx := context.Background()
	runID := uuid.New().String()
	branch := "todoflow/tf-1-worktree-test"

	handle, err := provider.Provision(ctx, SandboxSpec{
		RunID:         runID,
		IssueKey:      "TF-1",
		BranchName:    branch,
		BaseBranch:    "main",
		LocalRepoPath: repoDir,
	})
	if err != nil {
		t.Fatalf("provision worktree: %v", err)
	}

	runner := &MockRunner{}
	cmd := runner.BuildCommand(RunnerInput{IssueKey: "TF-1"})
	res, err := provider.Exec(ctx, handle, cmd, nil, nil)
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("mock runner exec failed: exit=%d err=%v stderr=%s", res.ExitCode, err, res.Stderr)
	}

	// Main repo working tree must remain completely clean while changes live in worktree.
	mainStatus, err := gitops.RunGit(ctx, repoDir, "status", "--porcelain")
	if err != nil || strings.TrimSpace(mainStatus) != "" {
		t.Fatalf("expected main repo to remain clean, got status=%q err=%v", mainStatus, err)
	}

	// Commit inside worktree and inspect diff.
	if _, err := gitops.RunGit(ctx, handle.WorkDir, "config", "user.name", "Agent"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitops.RunGit(ctx, handle.WorkDir, "config", "user.email", "agent@todoflow.local"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitops.RunGit(ctx, handle.WorkDir, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitops.RunGit(ctx, handle.WorkDir, "commit", "-m", "[TF-1] mock fix"); err != nil {
		t.Fatal(err)
	}
	headSHA, err := gitops.RunGit(ctx, handle.WorkDir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	stat, patch, err := gitops.ReadWorktreeDiff(ctx, repoDir, handle.WorkDir, handle.BaseCommit, strings.TrimSpace(headSHA))
	if err != nil {
		t.Fatalf("ReadWorktreeDiff failed: %v", err)
	}
	if !strings.Contains(stat, ".todoflow-mock/TF-1.md") || !strings.Contains(patch, "TodoFlow MockRunner") {
		t.Fatalf("unexpected diff stat=%q patch=%q", stat, patch)
	}

	if err := gitops.MergeLocalBranch(ctx, repoDir, handle.WorkDir, "main", branch); err != nil {
		t.Fatalf("MergeLocalBranch failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repoDir, ".todoflow-mock", "TF-1.md")); err != nil {
		t.Fatalf("expected merged file in main repo: %v", err)
	}
	if _, err := os.Stat(handle.WorkDir); !os.IsNotExist(err) {
		t.Fatalf("expected worktree dir to be cleaned up after merge")
	}
}

func setupIntegrationDeps(t *testing.T) (*db.Store, *redis.Client, config.Config, func()) {
	t.Helper()
	_ = godotenv.Load("../../../../.env")
	dbURL := os.Getenv("DATABASE_URL")
	redisURL := os.Getenv("REDIS_URL")
	if dbURL == "" || redisURL == "" {
		t.Skip("DATABASE_URL or REDIS_URL not configured; skipping orchestrator integration test")
	}

	ctx := context.Background()
	store, err := db.Connect(ctx, dbURL)
	if err != nil {
		t.Skipf("postgres unavailable (%v); skipping integration test", err)
	}
	if err := db.RunMigrations(dbURL); err != nil {
		store.Close()
		t.Fatalf("migrations failed: %v", err)
	}
	rds, err := redis.Connect(ctx, redisURL)
	if err != nil {
		store.Close()
		t.Skipf("redis unavailable (%v); skipping integration test", err)
	}

	cfg := config.Config{
		JWTSecret:             "test-secret-key-at-least-32-bytes-long!!",
		JWTAccessTTL:          15 * time.Minute,
		JWTRefreshTTL:         24 * time.Hour,
		EncryptionKey:         []byte("0123456789abcdef0123456789abcdef"),
		MCPPublicURL:          "http://localhost:8080/mcp",
		MCPSandboxURL:         "http://host.docker.internal:8080/mcp",
		LocalRepoAllowedRoots: []string{os.TempDir()},
		WorktreeBaseDir:       t.TempDir(),
		SandboxDockerImage:    "todoflow-sandbox:latest",
		SandboxTimeout:        2 * time.Minute,
	}

	return store, rds, cfg, func() {
		rds.Close()
		store.Close()
	}
}

func TestExecutorHybridAutoDispatchEndToEnd(t *testing.T) {
	store, rds, cfg, cleanup := setupIntegrationDeps(t)
	defer cleanup()

	ctx := context.Background()
	repoDir := initTempGitRepo(t)
	cfg.LocalRepoAllowedRoots = append(cfg.LocalRepoAllowedRoots, filepath.Dir(repoDir))

	tokenMgr := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
	authSvc := auth.NewService(store, tokenMgr)
	wsSvc := workspace.NewService(store, cfg.EncryptionKey)
	projSvc := project.NewService(store)
	issueSvc := issue.NewService(store)
	gitProvider, _ := github.NewHybridGitProvider(0, "")

	runSvc := agentrun.NewService(store, rds)
	runSvc.Configure(rds, wsSvc, gitProvider, cfg.LocalRepoAllowedRoots)
	issueSvc.SetAutoDispatcher(runSvc)

	email := "orch-" + time.Now().UTC().Format("20060102150405.000000") + "@example.com"
	reg, err := authSvc.Register(ctx, auth.RegisterRequest{
		FullName: "Orchestrator Tester",
		Email:    email,
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	wsID := reg.DefaultWorkspace.ID

	// Save a dummy BYOK secret to verify secret redaction on run events.
	secretVal := "sk-super-secret-byok-987654321"
	if _, err := wsSvc.UpsertSecret(ctx, wsID, reg.User.ID, workspace.UpsertSecretRequest{
		Provider: "anthropic",
		Label:    "Test Key",
		Value:    secretVal,
	}); err != nil {
		t.Fatalf("save secret: %v", err)
	}

	autoDispatch := true
	proj, err := projSvc.Create(ctx, wsID, project.CreateProjectRequest{
		Key:                "HYB",
		Name:               "Hybrid Test Project",
		DefaultBranch:      "main",
		DefaultRunner:      "mock",
		ExecutionMode:      "local_worktree",
		LocalRepoPath:      repoDir,
		AutoDispatchOnTodo: &autoDispatch,
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	// Creating an issue in "todo" on a project with auto_dispatch_on_todo=true must queue a run automatically.
	createdIssue, err := issueSvc.Create(ctx, wsID, proj.ID, &reg.User.ID, issue.CreateIssueRequest{
		Title:       "Implement automated mock fix",
		Description: "Verify full hybrid orchestrator loop.",
		Status:      "todo",
	})
	if err != nil {
		t.Fatalf("create issue: %v", err)
	}

	runs, err := runSvc.List(ctx, wsID, &createdIssue.ID, "", 10, 0)
	if err != nil || len(runs) != 1 {
		t.Fatalf("expected 1 auto-dispatched agent run, got len=%d err=%v", len(runs), err)
	}
	run := runs[0]
	if run.SandboxProvider != "local_worktree" || run.Status != "queued" {
		t.Fatalf("unexpected auto-dispatched run: %+v", run)
	}

	// Calling TriggerAutoIfIdle again must not enqueue a duplicate active run.
	if err := runSvc.TriggerAutoIfIdle(ctx, wsID, createdIssue.ID, &reg.User.ID); err != nil {
		t.Fatalf("TriggerAutoIfIdle failed: %v", err)
	}
	runsAfter, _ := runSvc.List(ctx, wsID, &createdIssue.ID, "", 10, 0)
	if len(runsAfter) != 1 {
		t.Fatalf("expected duplicate auto-dispatch guard to keep 1 run, got %d", len(runsAfter))
	}

	localProvider := NewLocalWorktreeProvider(cfg.LocalRepoAllowedRoots, cfg.WorktreeBaseDir)
	executor := NewExecutor(cfg, store, rds, tokenMgr, wsSvc, issueSvc, gitProvider, localProvider)

	if err := executor.Execute(ctx, redis.AgentRunTaskPayload{
		AgentRunID:  run.ID,
		WorkspaceID: wsID,
		ProjectID:   proj.ID,
		IssueID:     createdIssue.ID,
	}); err != nil {
		t.Fatalf("executor.Execute failed: %v", err)
	}

	detail, err := runSvc.GetDetail(ctx, wsID, run.ID)
	if err != nil {
		t.Fatalf("GetDetail failed: %v", err)
	}
	if detail.Run.Status != "succeeded" {
		t.Fatalf("expected succeeded run, got %s (err=%s)", detail.Run.Status, detail.Run.ErrorMessage)
	}
	if detail.Run.WorktreePath == "" || detail.Run.DiffSummary == "" || detail.Run.HeadCommitSHA == "" {
		t.Fatalf("expected worktree, diff summary, and head SHA to be populated: %+v", detail.Run)
	}
	for _, ev := range detail.Events {
		raw, _ := json.Marshal(ev.Payload)
		if strings.Contains(string(raw), secretVal) {
			t.Fatalf("secret leaked in event payload: %s", string(raw))
		}
	}

	// Verify issue moved automatically to in_review and received an agent comment.
	issDetail, err := issueSvc.GetDetail(ctx, wsID, createdIssue.ID)
	if err != nil {
		t.Fatalf("issue GetDetail failed: %v", err)
	}
	if issDetail.Issue.Status != "in_review" {
		t.Fatalf("expected issue status in_review, got %s", issDetail.Issue.Status)
	}
	if len(issDetail.Comments) == 0 || issDetail.Comments[0].AuthorType != "agent" {
		t.Fatalf("expected agent summary comment on issue, got %+v", issDetail.Comments)
	}

	// Verify SSE replay endpoint returns stored events and done event.
	gin.SetMode(gin.TestMode)
	r := gin.New()
	wsGroup := r.Group("/api/v1/workspaces/:workspaceId", middleware.Auth(tokenMgr), middleware.WorkspaceMember(store.Queries))
	agentrun.NewHandler(runSvc).RegisterRoutes(wsGroup)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+wsID.String()+"/agent-runs/"+run.ID.String()+"/stream", nil)
	req.Header.Set("Authorization", "Bearer "+reg.AccessToken)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from SSE stream, got %d (%s)", rec.Code, rec.Body.String())
	}
	sseBody := rec.Body.String()
	if !strings.Contains(sseBody, "event: agent_event") || !strings.Contains(sseBody, "event: done") {
		t.Fatalf("unexpected SSE stream body: %s", sseBody)
	}

	// Verify Diff API and MergeLocal workflow mark issue done and clean worktree.
	diffDTO, err := runSvc.GetDiff(ctx, wsID, run.ID)
	if err != nil || !strings.Contains(diffDTO.Patch, "MockRunner") {
		t.Fatalf("unexpected GetDiff: %+v err=%v", diffDTO, err)
	}
	if _, err := runSvc.MergeLocal(ctx, wsID, run.ID); err != nil {
		t.Fatalf("MergeLocal failed: %v", err)
	}
	issAfterMerge, err := issueSvc.GetDetail(ctx, wsID, createdIssue.ID)
	if err != nil || issAfterMerge.Issue.Status != "done" {
		t.Fatalf("expected issue status done after local merge, got %+v err=%v", issAfterMerge.Issue.Status, err)
	}

	// Verify Cancel on queued run updates status to cancelled.
	queuedRun, err := runSvc.TriggerWithMode(ctx, wsID, createdIssue.ID, &reg.User.ID, "mock", "local_worktree")
	if err != nil {
		t.Fatalf("TriggerWithMode failed: %v", err)
	}
	cancelledRun, err := runSvc.Cancel(ctx, wsID, queuedRun.ID)
	if err != nil || cancelledRun.Status != "cancelled" {
		t.Fatalf("expected cancelled run, got %+v err=%v", cancelledRun, err)
	}
}

func TestLocalWorktreeActiveProcessCancel(t *testing.T) {
	repoDir := initTempGitRepo(t)
	provider := NewLocalWorktreeProvider([]string{filepath.Dir(repoDir)}, t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	handle, err := provider.Provision(ctx, SandboxSpec{
		RunID:         uuid.New().String(),
		IssueKey:      "TF-CANCEL",
		BranchName:    "todoflow/tf-cancel",
		BaseBranch:    "main",
		LocalRepoPath: repoDir,
	})
	if err != nil {
		t.Fatalf("provision failed: %v", err)
	}
	defer func() { _ = provider.Destroy(context.Background(), handle) }()

	go func() {
		time.Sleep(150 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	_, execErr := provider.Exec(ctx, handle, []string{"sh", "-c", "sleep 30"}, nil, nil)
	if execErr == nil {
		t.Fatal("expected context cancellation error from running process")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("expected process group kill to finish quickly, took %s", time.Since(start))
	}
}

func TestCodexRunnerFlagsNoConflict(t *testing.T) {
	r := &CodexRunner{}
	cmd := r.BuildCommand(RunnerInput{
		Prompt:      "test prompt",
		MCPEndpoint: "http://localhost:8080/mcp",
		MCPRunToken: "tfr_abc",
		RepoDir:     "/tmp/wt",
		IsSandboxed: false,
	})
	joined := strings.Join(cmd, " ")
	if strings.Contains(joined, "--approve-for-me") && (strings.Contains(joined, " -s ") || strings.Contains(joined, "--sandbox")) {
		t.Fatalf("CodexRunner must not combine --sandbox/-s with --approve-for-me: %s", joined)
	}
	if !strings.Contains(joined, "--approve-for-me") {
		t.Fatalf("expected --approve-for-me in non-sandboxed Codex command: %s", joined)
	}
}

func TestRunnerModelFlags(t *testing.T) {
	codex := &CodexRunner{}
	cmd := codex.BuildCommand(RunnerInput{Prompt: "fix bug", Model: "gpt-6.2-astra", ReasoningEffort: "xhigh"})
	joined := strings.Join(cmd, " ")
	if !strings.Contains(joined, " -m gpt-6.2-astra ") {
		t.Fatalf("expected -m gpt-6.2-astra in Codex command, got: %s", joined)
	}
	if !strings.Contains(joined, `-c model_reasoning_effort="xhigh"`) {
		t.Fatalf("expected model_reasoning_effort override in Codex command, got: %s", joined)
	}
	cmdNoModel := codex.BuildCommand(RunnerInput{Prompt: "fix bug"})
	if strings.Contains(strings.Join(cmdNoModel, " "), " -m ") || strings.Contains(strings.Join(cmdNoModel, " "), "model_reasoning_effort") {
		t.Fatalf("expected no -m or effort flag when empty, got: %v", cmdNoModel)
	}

	claude := &ClaudeCodeRunner{}
	claudeCmd := strings.Join(claude.BuildCommand(RunnerInput{Prompt: "fix bug", Model: "claude-sonnet-4-6"}), " ")
	if !strings.Contains(claudeCmd, "--model claude-sonnet-4-6") {
		t.Fatalf("expected --model claude-sonnet-4-6 in Claude command, got: %s", claudeCmd)
	}

	openCode := &OpenCodeRunner{}
	openCmd := strings.Join(openCode.BuildCommand(RunnerInput{Prompt: "fix bug", Model: "anthropic/claude-sonnet-4-6"}), " ")
	if !strings.Contains(openCmd, "--model anthropic/claude-sonnet-4-6") {
		t.Fatalf("expected --model anthropic/claude-sonnet-4-6 in OpenCode command, got: %s", openCmd)
	}

	agy := &AgyRunner{}
	agyCmd := strings.Join(agy.BuildCommand(RunnerInput{Prompt: "fix bug", Model: "gemini-4-hydrogen", ReasoningEffort: "xhigh", RepoDir: "/tmp/wt"}), " ")
	if !strings.Contains(agyCmd, "--model gemini-4-hydrogen-xhigh") || strings.Contains(agyCmd, "--effort") || !strings.Contains(agyCmd, "--mode auto") || !strings.Contains(agyCmd, "--add-dir /tmp/wt") {
		t.Fatalf("unexpected grouped Agy command: %s", agyCmd)
	}

	agyLegacyCmd := strings.Join(agy.BuildCommand(RunnerInput{Prompt: "fix bug", Model: "gemini-4-hydrogen-xhigh", ReasoningEffort: "high", RepoDir: "/tmp/wt"}), " ")
	if !strings.Contains(agyLegacyCmd, "--model gemini-4-hydrogen-high") || strings.Contains(agyLegacyCmd, "--effort") {
		t.Fatalf("expected legacy suffixed Agy model to avoid conflicting --effort, got: %s", agyLegacyCmd)
	}

	agyDefaultModelCmd := strings.Join(agy.BuildCommand(RunnerInput{Prompt: "fix bug", Model: "", ReasoningEffort: "high", RepoDir: "/tmp/wt"}), " ")
	if strings.Contains(agyDefaultModelCmd, "--model") || !strings.Contains(agyDefaultModelCmd, "--effort high") {
		t.Fatalf("expected CLI default Agy model with --effort high, got: %s", agyDefaultModelCmd)
	}
}

func TestGitOpsInspectLocalRepoAndWorkingTreeDiff(t *testing.T) {
	repoDir := initTempGitRepo(t)
	ctx := context.Background()
	allowed := []string{filepath.Dir(repoDir)}

	status := gitops.InspectLocalRepo(ctx, allowed, repoDir)
	if !status.Valid || status.ActiveBranch != "main" || status.DetachedHead || status.IsDirty || status.HeadSHA == "" {
		t.Fatalf("unexpected initial InspectLocalRepo status: %+v", status)
	}

	if _, err := gitops.RunGit(ctx, repoDir, "checkout", "-b", "feat/active-check"); err != nil {
		t.Fatalf("checkout feature branch: %v", err)
	}
	baseSHA, err := gitops.RunGit(ctx, repoDir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	baseSHA = strings.TrimSpace(baseSHA)

	// Modify a tracked file and add an untracked file without committing.
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# Updated Repo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "new_feature.txt"), []byte("hello active branch\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	dirtyStatus := gitops.InspectLocalRepo(ctx, allowed, repoDir)
	if !dirtyStatus.Valid || dirtyStatus.ActiveBranch != "feat/active-check" || !dirtyStatus.IsDirty || dirtyStatus.DirtyFilesCount != 2 {
		t.Fatalf("unexpected dirty InspectLocalRepo status: %+v", dirtyStatus)
	}

	diffStat, patch, hasChanges, err := gitops.ReadWorkingTreeDiff(ctx, repoDir, baseSHA)
	if err != nil {
		t.Fatalf("ReadWorkingTreeDiff failed: %v", err)
	}
	if !hasChanges || !strings.Contains(diffStat, "README.md") || !strings.Contains(diffStat, "new_feature.txt") {
		t.Fatalf("expected tracked + untracked files in diffStat, got hasChanges=%v stat=%q", hasChanges, diffStat)
	}
	if !strings.Contains(patch, "Updated Repo") || !strings.Contains(patch, "hello active branch") {
		t.Fatalf("expected tracked + untracked contents in patch, got: %q", patch)
	}
}

func TestLocalWorktreeBranchModes(t *testing.T) {
	repoDir := initTempGitRepo(t)
	ctx := context.Background()

	// Switch to a non-main active branch with an extra commit.
	if _, err := gitops.RunGit(ctx, repoDir, "checkout", "-b", "feat/base-branch"); err != nil {
		t.Fatalf("checkout feat/base-branch: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "base.txt"), []byte("from feat base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitops.RunGit(ctx, repoDir, "add", "base.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitops.RunGit(ctx, repoDir, "commit", "-m", "feat base commit"); err != nil {
		t.Fatal(err)
	}

	provider := NewLocalWorktreeProvider([]string{filepath.Dir(repoDir)}, t.TempDir())

	// 1. new_branch mode should branch from the active branch ("feat/base-branch"), not main.
	newBranchHandle, err := provider.Provision(ctx, SandboxSpec{
		RunID:         uuid.New().String(),
		IssueKey:      "TF-10",
		BranchName:    "todoflow/tf-10-from-active",
		BaseBranch:    "main",
		BranchMode:    "new_branch",
		LocalRepoPath: repoDir,
	})
	if err != nil {
		t.Fatalf("provision new_branch failed: %v", err)
	}
	if newBranchHandle.InPlace || newBranchHandle.BaseBranch != "feat/base-branch" {
		t.Fatalf("expected worktree based on feat/base-branch, got %+v", newBranchHandle)
	}
	if _, err := os.Stat(filepath.Join(newBranchHandle.WorkDir, "base.txt")); err != nil {
		t.Fatalf("expected worktree to inherit commit from active branch: %v", err)
	}
	if err := provider.Destroy(ctx, newBranchHandle); err != nil {
		t.Fatalf("destroy worktree failed: %v", err)
	}

	// 2. active_branch mode should run in-place and Destroy must never remove the main repo.
	inPlaceHandle, err := provider.Provision(ctx, SandboxSpec{
		RunID:         uuid.New().String(),
		IssueKey:      "TF-11",
		BranchMode:    "active_branch",
		LocalRepoPath: repoDir,
	})
	if err != nil {
		t.Fatalf("provision active_branch failed: %v", err)
	}
	if !inPlaceHandle.InPlace || inPlaceHandle.WorkDir != repoDir || inPlaceHandle.BranchName != "feat/base-branch" {
		t.Fatalf("unexpected in-place handle: %+v", inPlaceHandle)
	}
	if err := provider.Destroy(ctx, inPlaceHandle); err != nil {
		t.Fatalf("destroy in-place handle failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repoDir, "base.txt")); err != nil {
		t.Fatalf("Destroy must never delete primary repo files for in-place runs: %v", err)
	}

	// 3. active_branch mode must reject detached HEAD cleanly.
	headSHA, err := gitops.RunGit(ctx, repoDir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gitops.RunGit(ctx, repoDir, "checkout", "--detach", strings.TrimSpace(headSHA)); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Provision(ctx, SandboxSpec{
		RunID:         uuid.New().String(),
		IssueKey:      "TF-12",
		BranchMode:    "active_branch",
		LocalRepoPath: repoDir,
	}); err == nil {
		t.Fatal("expected active_branch provision to fail on detached HEAD")
	}
}

func TestExecutorInPlaceActiveBranchEndToEnd(t *testing.T) {
	store, rds, cfg, cleanup := setupIntegrationDeps(t)
	defer cleanup()

	ctx := context.Background()
	repoDir := initTempGitRepo(t)
	if _, err := gitops.RunGit(ctx, repoDir, "checkout", "-b", "feat/in-place-e2e"); err != nil {
		t.Fatalf("checkout feature branch: %v", err)
	}
	cfg.LocalRepoAllowedRoots = append(cfg.LocalRepoAllowedRoots, filepath.Dir(repoDir))

	tokenMgr := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
	authSvc := auth.NewService(store, tokenMgr)
	wsSvc := workspace.NewService(store, cfg.EncryptionKey)
	projSvc := project.NewService(store)
	issueSvc := issue.NewService(store)
	gitProvider, _ := github.NewHybridGitProvider(0, "")

	runSvc := agentrun.NewService(store, rds)
	runSvc.Configure(rds, wsSvc, gitProvider, cfg.LocalRepoAllowedRoots)

	email := "inplace-" + time.Now().UTC().Format("20060102150405.000000") + "@example.com"
	reg, err := authSvc.Register(ctx, auth.RegisterRequest{
		FullName: "InPlace Tester",
		Email:    email,
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	wsID := reg.DefaultWorkspace.ID

	proj, err := projSvc.Create(ctx, wsID, project.CreateProjectRequest{
		Key:             "INP",
		Name:            "InPlace Test Project",
		DefaultBranch:   "main",
		DefaultRunner:   "mock",
		ExecutionMode:   "hybrid",
		LocalRepoPath:   repoDir,
		LocalBranchMode: "active_branch",
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if proj.LocalBranchMode != "active_branch" {
		t.Fatalf("expected project local_branch_mode=active_branch, got %q", proj.LocalBranchMode)
	}

	iss, err := issueSvc.Create(ctx, wsID, proj.ID, &reg.User.ID, issue.CreateIssueRequest{
		Title:  "Edit in-place without auto-commit",
		Status: "todo",
	})
	if err != nil {
		t.Fatalf("create issue: %v", err)
	}

	run, err := runSvc.TriggerWithOptions(ctx, wsID, iss.ID, &reg.User.ID, "mock", "local_worktree", "", nil, nil)
	if err != nil {
		t.Fatalf("trigger in-place run failed: %v", err)
	}
	if run.BranchMode != "active_branch" {
		t.Fatalf("expected run branch_mode=active_branch, got %q", run.BranchMode)
	}

	// Concurrent active_branch run on the same project must be blocked with conflict.
	if _, err := runSvc.TriggerWithOptions(ctx, wsID, iss.ID, &reg.User.ID, "mock", "local_worktree", "active_branch", nil, nil); err == nil {
		t.Fatal("expected concurrent active_branch run to be rejected")
	}

	localProvider := NewLocalWorktreeProvider(cfg.LocalRepoAllowedRoots, cfg.WorktreeBaseDir)
	executor := NewExecutor(cfg, store, rds, tokenMgr, wsSvc, issueSvc, gitProvider, localProvider)
	if err := executor.Execute(ctx, redis.AgentRunTaskPayload{
		AgentRunID:  run.ID,
		WorkspaceID: wsID,
		ProjectID:   proj.ID,
		IssueID:     iss.ID,
	}); err != nil {
		t.Fatalf("executor.Execute failed: %v", err)
	}

	detail, err := runSvc.GetDetail(ctx, wsID, run.ID)
	if err != nil {
		t.Fatalf("GetDetail failed: %v", err)
	}
	if detail.Run.Status != "succeeded" || detail.Run.BranchName != "feat/in-place-e2e" || detail.Run.WorktreePath != "" {
		t.Fatalf("unexpected in-place run state: %+v", detail.Run)
	}
	if detail.Run.BaseCommitSHA != detail.Run.HeadCommitSHA {
		t.Fatalf("in-place run must NOT auto-commit (base=%s head=%s)", detail.Run.BaseCommitSHA, detail.Run.HeadCommitSHA)
	}

	// Changes must exist uncommitted inside repoDir and show up in GetDiff.
	statusOut, err := gitops.RunGit(ctx, repoDir, "status", "--porcelain")
	if err != nil || !strings.Contains(statusOut, ".todoflow-mock/") {
		t.Fatalf("expected uncommitted mock file in primary repoDir, got status=%q err=%v", statusOut, err)
	}
	diffDTO, err := runSvc.GetDiff(ctx, wsID, run.ID)
	if err != nil || !strings.Contains(diffDTO.Patch, "TodoFlow MockRunner") {
		t.Fatalf("expected working tree diff patch for in-place run, got %+v err=%v", diffDTO, err)
	}

	// MergeLocal and CleanupWorktree must reject active_branch runs safely.
	if _, err := runSvc.MergeLocal(ctx, wsID, run.ID); err == nil {
		t.Fatal("expected MergeLocal to reject active_branch run")
	}
	if _, err := runSvc.CleanupWorktree(ctx, wsID, run.ID, true); err == nil {
		t.Fatal("expected CleanupWorktree to reject active_branch run")
	}
}

func TestFinalizeGitChangesUsesKovaAgentWithoutMutatingRepoConfig(t *testing.T) {
	ctx := context.Background()
	repoDir := initTempGitRepo(t)
	worktreeBase := t.TempDir()
	provider := NewLocalWorktreeProvider([]string{filepath.Dir(repoDir)}, worktreeBase)

	handle, err := provider.Provision(ctx, SandboxSpec{
		RunID:         "run-kova-author",
		LocalRepoPath: repoDir,
		BranchName:    "kova/tf-99-author-check",
		BaseBranch:    "main",
	})
	if err != nil {
		t.Fatalf("provision worktree: %v", err)
	}
	defer func() {
		_ = provider.Destroy(ctx, handle)
	}()

	if err := os.WriteFile(filepath.Join(handle.WorkDir, "kova_change.txt"), []byte("hello kova\n"), 0o644); err != nil {
		t.Fatalf("write change: %v", err)
	}

	exec := &Executor{}
	headSHA, _, err := exec.finalizeGitChanges(ctx, provider, handle, "TF-99", "Verify Kova Agent author")
	if err != nil {
		t.Fatalf("finalizeGitChanges: %v", err)
	}
	if headSHA == "" || headSHA == handle.BaseCommit {
		t.Fatalf("expected new commit SHA, got %q (base %q)", headSHA, handle.BaseCommit)
	}

	authorInfo, err := gitops.RunGit(ctx, handle.WorkDir, "log", "-1", "--format=%an <%ae> | %cn <%ce>")
	if err != nil {
		t.Fatalf("git log: %v", err)
	}
	wantAuthor := "Kova Agent <agent@kova.local> | Kova Agent <agent@kova.local>"
	if strings.TrimSpace(authorInfo) != wantAuthor {
		t.Fatalf("unexpected commit author/committer: got %q, want %q", strings.TrimSpace(authorInfo), wantAuthor)
	}

	// Main repository's local git config must remain untouched.
	repoName, err := gitops.RunGit(ctx, repoDir, "config", "--local", "user.name")
	if err != nil || strings.TrimSpace(repoName) != "Test Author" {
		t.Fatalf("main repo user.name mutated: got %q err=%v", strings.TrimSpace(repoName), err)
	}
	repoEmail, err := gitops.RunGit(ctx, repoDir, "config", "--local", "user.email")
	if err != nil || strings.TrimSpace(repoEmail) != "test@todoflow.local" {
		t.Fatalf("main repo user.email mutated: got %q err=%v", strings.TrimSpace(repoEmail), err)
	}
}
