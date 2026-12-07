package agentrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"todoflow/backend/internal/github"
	"todoflow/backend/internal/gitops"
	"todoflow/backend/internal/platform/crypto"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/platform/db/sqlcgen"
	"todoflow/backend/internal/platform/errs"
	"todoflow/backend/internal/platform/redis"
	"todoflow/backend/internal/platform/validate"
	"todoflow/backend/internal/workspace"
)

type TaskEnqueuer interface {
	EnqueueAgentRun(ctx context.Context, payload redis.AgentRunTaskPayload) error
}

type Service struct {
	store            *db.Store
	enqueuer         TaskEnqueuer
	rds              *redis.Client
	workspaces       *workspace.Service
	git              github.GitProvider
	allowedRepoRoots []string
}

func NewService(store *db.Store, enqueuer TaskEnqueuer) *Service {
	svc := &Service{store: store, enqueuer: enqueuer}
	if rds, ok := enqueuer.(*redis.Client); ok {
		svc.rds = rds
	}
	return svc
}

func (s *Service) Configure(rds *redis.Client, workspaces *workspace.Service, gitProvider github.GitProvider, allowedRepoRoots []string) {
	if rds != nil {
		s.rds = rds
		if s.enqueuer == nil {
			s.enqueuer = rds
		}
	}
	s.workspaces = workspaces
	s.git = gitProvider
	s.allowedRepoRoots = allowedRepoRoots
}

func (s *Service) Trigger(ctx context.Context, workspaceID, issueID uuid.UUID, triggeredBy *uuid.UUID, runnerType string) (AgentRunDTO, error) {
	return s.TriggerWithOptions(ctx, workspaceID, issueID, triggeredBy, runnerType, "", "", nil, nil)
}

func (s *Service) TriggerAutoIfIdle(ctx context.Context, workspaceID, issueID uuid.UUID, triggeredBy *uuid.UUID) error {
	hasActive, err := s.store.Queries.HasActiveAgentRunForIssue(ctx, issueID)
	if err != nil {
		return err
	}
	if hasActive {
		return nil
	}
	_, err = s.TriggerWithOptions(ctx, workspaceID, issueID, triggeredBy, "", "", "", nil, nil)
	return err
}

func (s *Service) TriggerWithMode(
	ctx context.Context,
	workspaceID, issueID uuid.UUID,
	triggeredBy *uuid.UUID,
	runnerType, executionMode string,
) (AgentRunDTO, error) {
	return s.TriggerWithOptions(ctx, workspaceID, issueID, triggeredBy, runnerType, executionMode, "", nil, nil)
}

func (s *Service) TriggerWithOptions(
	ctx context.Context,
	workspaceID, issueID uuid.UUID,
	triggeredBy *uuid.UUID,
	runnerType, executionMode, branchMode string,
	model, reasoningEffort *string,
) (AgentRunDTO, error) {
	iss, err := s.store.Queries.GetIssueByID(ctx, sqlcgen.GetIssueByIDParams{
		ID:          issueID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AgentRunDTO{}, errs.New(errs.ErrNotFound, "issue not found")
		}
		return AgentRunDTO{}, err
	}

	proj, err := s.store.Queries.GetProjectByID(ctx, sqlcgen.GetProjectByIDParams{
		ID:          iss.ProjectID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return AgentRunDTO{}, err
	}

	selectedRunner := strings.TrimSpace(runnerType)
	if selectedRunner == "" {
		selectedRunner = proj.DefaultRunner
	}

	var selectedModel string
	if model != nil {
		cleaned, vErr := validate.AgentModel(*model)
		if vErr != nil {
			return AgentRunDTO{}, vErr
		}
		selectedModel = cleaned
	} else if selectedRunner == proj.DefaultRunner {
		selectedModel = proj.DefaultModel
	}

	var selectedEffort string
	if reasoningEffort != nil {
		cleanedEffort, vErr := validate.ReasoningEffort(*reasoningEffort)
		if vErr != nil {
			return AgentRunDTO{}, vErr
		}
		selectedEffort = cleanedEffort
	} else if selectedRunner == proj.DefaultRunner {
		selectedEffort = proj.DefaultEffort
	}

	if selectedRunner == "mock" {
		selectedModel = ""
		selectedEffort = ""
	}
	if selectedRunner != "codex" && selectedRunner != "agy" {
		selectedEffort = ""
	}

	sandboxProvider, err := s.resolveSandboxProvider(proj, executionMode)
	if err != nil {
		return AgentRunDTO{}, err
	}

	selectedBranchMode := "new_branch"
	if sandboxProvider == "local_worktree" {
		reqBranchMode := strings.TrimSpace(branchMode)
		if reqBranchMode != "" {
			if reqBranchMode != "new_branch" && reqBranchMode != "active_branch" {
				return AgentRunDTO{}, errs.New(errs.ErrBadInput, "branch_mode must be new_branch or active_branch")
			}
			selectedBranchMode = reqBranchMode
		} else if proj.LocalBranchMode == "active_branch" {
			selectedBranchMode = "active_branch"
		}
	}

	if selectedBranchMode == "active_branch" {
		hasInPlace, inPlaceErr := s.store.Queries.HasActiveInPlaceRunForProject(ctx, proj.ID)
		if inPlaceErr != nil {
			return AgentRunDTO{}, inPlaceErr
		}
		if hasInPlace {
			return AgentRunDTO{}, errs.New(errs.ErrConflict, "another active_branch agent run is already in progress on this project's local repository; wait for it to finish or switch to new_branch mode")
		}
	}

	workerAlive := false
	if s.rds != nil {
		workerAlive, _ = s.rds.IsWorkerAlive(ctx)
	}
	runnerDesc := selectedRunner
	if selectedModel != "" {
		runnerDesc += " / " + selectedModel
	}
	if selectedEffort != "" {
		runnerDesc += " [" + selectedEffort + "]"
	}
	modeNote := sandboxProvider
	if selectedBranchMode == "active_branch" {
		modeNote += " · active_branch"
	}
	queuedMsg := fmt.Sprintf("Agent run queued (%s via %s)", runnerDesc, modeNote)
	if !workerAlive {
		queuedMsg += " — waiting for worker (run `make dev-worker` or `make dev` in a terminal to execute)"
	}

	runID := crypto.NewID()
	initialPayload, _ := json.Marshal(map[string]any{
		"status":        "queued",
		"message":       queuedMsg,
		"runner":        selectedRunner,
		"model":         selectedModel,
		"effort":        selectedEffort,
		"provider":      sandboxProvider,
		"branch_mode":   selectedBranchMode,
		"worker_online": workerAlive,
	})

	err = s.store.WithTx(ctx, func(q *sqlcgen.Queries) error {
		if _, txErr := q.CreateAgentRun(ctx, sqlcgen.CreateAgentRunParams{
			ID:              runID,
			WorkspaceID:     workspaceID,
			ProjectID:       proj.ID,
			IssueID:         iss.ID,
			TriggeredBy:     triggeredBy,
			RunnerType:      selectedRunner,
			Model:           selectedModel,
			ReasoningEffort: selectedEffort,
			SandboxProvider: sandboxProvider,
			BranchMode:      selectedBranchMode,
			Status:          "queued",
		}); txErr != nil {
			return txErr
		}

		if _, txErr := q.InsertAgentRunEvent(ctx, sqlcgen.InsertAgentRunEventParams{
			AgentRunID: runID,
			Seq:        1,
			EventType:  "status",
			Payload:    initialPayload,
		}); txErr != nil {
			return txErr
		}

		if iss.Status != "in_progress" {
			_, txErr := q.UpdateIssue(ctx, sqlcgen.UpdateIssueParams{
				ID:          iss.ID,
				WorkspaceID: workspaceID,
				Status:      pgtype.Text{String: "in_progress", Valid: true},
			})
			return txErr
		}
		return nil
	})
	if err != nil {
		return AgentRunDTO{}, err
	}

	if s.enqueuer != nil {
		if enqErr := s.enqueuer.EnqueueAgentRun(ctx, redis.AgentRunTaskPayload{
			AgentRunID:  runID,
			WorkspaceID: workspaceID,
			ProjectID:   proj.ID,
			IssueID:     iss.ID,
		}); enqErr != nil {
			_, _ = s.store.Queries.UpdateAgentRunState(ctx, sqlcgen.UpdateAgentRunStateParams{
				ID:           runID,
				Status:       "failed",
				ErrorMessage: pgtype.Text{String: "failed to enqueue task: " + enqErr.Error(), Valid: true},
			})
			return AgentRunDTO{}, enqErr
		}
	}

	row, err := s.store.Queries.GetAgentRunByID(ctx, sqlcgen.GetAgentRunByIDParams{
		ID:          runID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return AgentRunDTO{}, err
	}
	return fromGetRow(row), nil
}

func (s *Service) resolveSandboxProvider(proj sqlcgen.Project, requestedMode string) (string, error) {
	mode := strings.TrimSpace(requestedMode)
	if mode == "" {
		switch proj.ExecutionMode {
		case "local_worktree":
			mode = "local_worktree"
		case "hybrid":
			if strings.TrimSpace(proj.LocalRepoPath) != "" {
				mode = "local_worktree"
			} else {
				mode = "github_docker"
			}
		default:
			mode = "github_docker"
		}
	}

	switch mode {
	case "local_worktree":
		if proj.ExecutionMode == "github_docker" {
			return "", errs.New(errs.ErrBadInput, "project execution_mode is github_docker; switch project to local_worktree or hybrid first")
		}
		if strings.TrimSpace(proj.LocalRepoPath) == "" {
			return "", errs.New(errs.ErrBadInput, "project local_repo_path must be set for local_worktree execution")
		}
		if len(s.allowedRepoRoots) > 0 {
			if _, err := gitops.ValidateRepoPath(s.allowedRepoRoots, proj.LocalRepoPath); err != nil {
				return "", errs.New(errs.ErrBadInput, err.Error())
			}
		}
		return "local_worktree", nil

	case "github_docker":
		if proj.ExecutionMode == "local_worktree" {
			return "", errs.New(errs.ErrBadInput, "project execution_mode is local_worktree; switch project to github_docker or hybrid first")
		}
		if strings.TrimSpace(proj.RepoOwner) == "" || strings.TrimSpace(proj.RepoName) == "" {
			return "", errs.New(errs.ErrBadInput, "project GitHub repo_owner and repo_name are required for github_docker execution")
		}
		return "docker", nil

	default:
		return "", errs.New(errs.ErrBadInput, "execution_mode must be local_worktree or github_docker")
	}
}

func (s *Service) List(ctx context.Context, workspaceID uuid.UUID, issueID *uuid.UUID, status string, limit, offset int32) ([]AgentRunDTO, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var statusParam pgtype.Text
	if st := strings.TrimSpace(status); st != "" {
		statusParam = pgtype.Text{String: st, Valid: true}
	}

	rows, err := s.store.Queries.ListAgentRunsByWorkspace(ctx, sqlcgen.ListAgentRunsByWorkspaceParams{
		WorkspaceID: workspaceID,
		Limit:       limit,
		Offset:      offset,
		IssueID:     issueID,
		Status:      statusParam,
	})
	if err != nil {
		return nil, err
	}
	out := make([]AgentRunDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, fromListRow(r))
	}
	return out, nil
}

func (s *Service) GetDetail(ctx context.Context, workspaceID, runID uuid.UUID) (AgentRunDetailDTO, error) {
	return s.GetDetailAfterSeq(ctx, workspaceID, runID, 0)
}

func (s *Service) GetDetailAfterSeq(ctx context.Context, workspaceID, runID uuid.UUID, afterSeq int32) (AgentRunDetailDTO, error) {
	row, err := s.store.Queries.GetAgentRunByID(ctx, sqlcgen.GetAgentRunByIDParams{
		ID:          runID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AgentRunDetailDTO{}, errs.New(errs.ErrNotFound, "agent run not found")
		}
		return AgentRunDetailDTO{}, err
	}

	evRows, err := s.store.Queries.ListAgentRunEvents(ctx, sqlcgen.ListAgentRunEventsParams{
		AgentRunID: runID,
		Seq:        afterSeq,
	})
	if err != nil {
		return AgentRunDetailDTO{}, err
	}
	events := make([]AgentRunEventDTO, 0, len(evRows))
	for _, ev := range evRows {
		events = append(events, toEventDTO(ev))
	}

	workerOnline := false
	if s.rds != nil {
		workerOnline, _ = s.rds.IsWorkerAlive(ctx)
	}

	return AgentRunDetailDTO{
		Run:          fromGetRow(row),
		Events:       events,
		WorkerOnline: workerOnline,
	}, nil
}

func (s *Service) Cancel(ctx context.Context, workspaceID, runID uuid.UUID) (AgentRunDTO, error) {
	row, err := s.store.Queries.GetAgentRunByID(ctx, sqlcgen.GetAgentRunByIDParams{
		ID:          runID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AgentRunDTO{}, errs.New(errs.ErrNotFound, "agent run not found")
		}
		return AgentRunDTO{}, err
	}

	if row.Status == "succeeded" || row.Status == "failed" || row.Status == "cancelled" {
		return fromGetRow(row), nil
	}

	if s.rds != nil {
		if err := s.rds.RequestRunCancel(ctx, runID); err != nil {
			slog.Warn("failed to publish cancel signal to redis", "run_id", runID, "err", err)
		}
	}

	if row.Status == "queued" {
		now := time.Now().UTC()
		_, err = s.store.Queries.UpdateAgentRunState(ctx, sqlcgen.UpdateAgentRunStateParams{
			ID:           runID,
			Status:       "cancelled",
			ErrorMessage: pgtype.Text{String: "Cancelled while queued", Valid: true},
			FinishedAt:   &now,
		})
		if err != nil {
			return AgentRunDTO{}, err
		}
		s.appendAndPublishEvent(ctx, runID, "status", map[string]any{
			"status":  "cancelled",
			"message": "Cancelled while queued",
		})
	} else {
		s.appendAndPublishEvent(ctx, runID, "status", map[string]any{
			"status":  row.Status,
			"message": "Cancellation signal sent to worker",
		})
	}

	updated, err := s.store.Queries.GetAgentRunByID(ctx, sqlcgen.GetAgentRunByIDParams{
		ID:          runID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return AgentRunDTO{}, err
	}
	return fromGetRow(updated), nil
}

func (s *Service) GetDiff(ctx context.Context, workspaceID, runID uuid.UUID) (AgentRunDiffDTO, error) {
	row, err := s.store.Queries.GetAgentRunByID(ctx, sqlcgen.GetAgentRunByIDParams{
		ID:          runID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AgentRunDiffDTO{}, errs.New(errs.ErrNotFound, "agent run not found")
		}
		return AgentRunDiffDTO{}, err
	}
	if row.SandboxProvider != "local_worktree" {
		return AgentRunDiffDTO{}, errs.New(errs.ErrBadInput, "local diff inspection is only available for local_worktree runs")
	}
	proj, err := s.store.Queries.GetProjectByID(ctx, sqlcgen.GetProjectByIDParams{
		ID:          row.ProjectID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return AgentRunDiffDTO{}, err
	}

	var stat, patch string
	if row.BranchMode == "active_branch" {
		stat, patch, _, err = gitops.ReadWorkingTreeDiff(ctx, proj.LocalRepoPath, row.BaseCommitSha)
	} else {
		stat, patch, err = gitops.ReadWorktreeDiff(ctx, proj.LocalRepoPath, row.WorktreePath, row.BaseCommitSha, row.HeadCommitSha)
	}
	if err != nil {
		return AgentRunDiffDTO{}, errs.New(errs.ErrBadInput, err.Error())
	}

	return AgentRunDiffDTO{
		RunID:         row.ID,
		BranchName:    row.BranchName,
		WorktreePath:  row.WorktreePath,
		BaseCommitSHA: row.BaseCommitSha,
		HeadCommitSHA: row.HeadCommitSha,
		DiffStat:      stat,
		Patch:         patch,
	}, nil
}

func (s *Service) PromoteToPR(ctx context.Context, workspaceID, runID uuid.UUID) (AgentRunDTO, error) {
	row, proj, err := s.loadLocalCompletedRun(ctx, workspaceID, runID)
	if err != nil {
		return AgentRunDTO{}, err
	}
	if row.PrUrl != "" {
		return fromGetRow(row), nil
	}
	if strings.TrimSpace(proj.RepoOwner) == "" || strings.TrimSpace(proj.RepoName) == "" {
		return AgentRunDTO{}, errs.New(errs.ErrBadInput, "project repo_owner and repo_name are required before promoting to a GitHub PR")
	}
	if s.git == nil {
		return AgentRunDTO{}, errors.New("github provider is not configured")
	}

	if row.BranchMode == "active_branch" {
		statusOut, statusErr := gitops.RunGit(ctx, proj.LocalRepoPath, "status", "--porcelain")
		if statusErr != nil {
			return AgentRunDTO{}, errs.New(errs.ErrBadInput, statusErr.Error())
		}
		if strings.TrimSpace(statusOut) != "" {
			return AgentRunDTO{}, errs.New(errs.ErrBadInput, fmt.Sprintf("commit your local changes on branch %q before pushing and creating a Pull Request", row.BranchName))
		}
		defaultBranch := strings.TrimSpace(proj.DefaultBranch)
		if defaultBranch == "" {
			defaultBranch = "main"
		}
		if strings.TrimSpace(row.BranchName) == defaultBranch {
			return AgentRunDTO{}, errs.New(errs.ErrBadInput, fmt.Sprintf("cannot open a Pull Request from default branch %q into itself", defaultBranch))
		}
	}

	inst, token, err := s.resolveWorkspaceGitHub(ctx, workspaceID, proj)
	if err != nil {
		return AgentRunDTO{}, err
	}

	if err := gitops.PushLocalBranch(ctx, proj.LocalRepoPath, row.BranchName, token); err != nil {
		return AgentRunDTO{}, errs.New(errs.ErrBadInput, err.Error())
	}

	prBody := fmt.Sprintf("Promoted from TodoFlow local run `%s` for issue `%s`.\n\n### Diff Summary\n```text\n%s\n```",
		row.ID, row.IssueKey, row.DiffSummary)
	pr, err := s.git.CreatePullRequest(ctx, inst, github.CreatePRRequest{
		Owner:      proj.RepoOwner,
		Repo:       proj.RepoName,
		HeadBranch: row.BranchName,
		BaseBranch: proj.DefaultBranch,
		Title:      fmt.Sprintf("[%s] %s", row.IssueKey, row.IssueTitle),
		Body:       prBody,
	})
	if err != nil {
		return AgentRunDTO{}, errs.New(errs.ErrBadInput, err.Error())
	}

	if row.BranchMode != "active_branch" {
		_ = gitops.RemoveLocalWorktree(ctx, proj.LocalRepoPath, row.WorktreePath, row.BranchName, false)
	}

	err = s.store.WithTx(ctx, func(q *sqlcgen.Queries) error {
		if _, txErr := q.UpdateAgentRunState(ctx, sqlcgen.UpdateAgentRunStateParams{
			ID:           row.ID,
			Status:       row.Status,
			PrUrl:        pgtype.Text{String: pr.URL, Valid: true},
			WorktreePath: pgtype.Text{String: "", Valid: true},
		}); txErr != nil {
			return txErr
		}
		if _, txErr := q.UpdateIssue(ctx, sqlcgen.UpdateIssueParams{
			ID:          row.IssueID,
			WorkspaceID: workspaceID,
			Status:      pgtype.Text{String: "in_review", Valid: true},
			BranchName:  pgtype.Text{String: row.BranchName, Valid: true},
			PrUrl:       pgtype.Text{String: pr.URL, Valid: true},
			PrNumber:    pgtype.Int4{Int32: pr.Number, Valid: true},
		}); txErr != nil {
			return txErr
		}
		_, txErr := q.CreateIssueComment(ctx, sqlcgen.CreateIssueCommentParams{
			ID:         crypto.NewID(),
			IssueID:    row.IssueID,
			AuthorType: "agent",
			AgentRunID: &row.ID,
			Body:       fmt.Sprintf("Promoted local branch `%s` to GitHub Pull Request #%d: %s", row.BranchName, pr.Number, pr.URL),
		})
		return txErr
	})
	if err != nil {
		return AgentRunDTO{}, err
	}

	updated, err := s.store.Queries.GetAgentRunByID(ctx, sqlcgen.GetAgentRunByIDParams{
		ID:          runID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return AgentRunDTO{}, err
	}
	return fromGetRow(updated), nil
}

func (s *Service) MergeLocal(ctx context.Context, workspaceID, runID uuid.UUID) (AgentRunDTO, error) {
	row, proj, err := s.loadLocalCompletedRun(ctx, workspaceID, runID)
	if err != nil {
		return AgentRunDTO{}, err
	}
	if row.BranchMode == "active_branch" {
		return AgentRunDTO{}, errs.New(errs.ErrBadInput, "this run executed directly on the active branch; no local merge is required")
	}

	targetBase := strings.TrimSpace(row.BaseBranch)
	if targetBase == "" {
		targetBase = proj.DefaultBranch
	}

	if err := gitops.MergeLocalBranch(ctx, proj.LocalRepoPath, row.WorktreePath, targetBase, row.BranchName); err != nil {
		return AgentRunDTO{}, errs.New(errs.ErrConflict, err.Error())
	}
	mergedInto, resolveErr := gitops.ResolveTargetBaseBranch(ctx, proj.LocalRepoPath, targetBase)
	if resolveErr != nil || mergedInto == "" {
		mergedInto = "main"
	}

	err = s.store.WithTx(ctx, func(q *sqlcgen.Queries) error {
		if _, txErr := q.UpdateAgentRunState(ctx, sqlcgen.UpdateAgentRunStateParams{
			ID:           row.ID,
			Status:       row.Status,
			WorktreePath: pgtype.Text{String: "", Valid: true},
		}); txErr != nil {
			return txErr
		}
		if _, txErr := q.UpdateIssue(ctx, sqlcgen.UpdateIssueParams{
			ID:          row.IssueID,
			WorkspaceID: workspaceID,
			Status:      pgtype.Text{String: "done", Valid: true},
		}); txErr != nil {
			return txErr
		}
		_, txErr := q.CreateIssueComment(ctx, sqlcgen.CreateIssueCommentParams{
			ID:         crypto.NewID(),
			IssueID:    row.IssueID,
			AuthorType: "agent",
			AgentRunID: &row.ID,
			Body:       fmt.Sprintf("Merged local branch `%s` into `%s`, cleaned up worktree, and marked issue done.", row.BranchName, mergedInto),
		})
		return txErr
	})
	if err != nil {
		return AgentRunDTO{}, err
	}

	updated, err := s.store.Queries.GetAgentRunByID(ctx, sqlcgen.GetAgentRunByIDParams{
		ID:          runID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return AgentRunDTO{}, err
	}
	return fromGetRow(updated), nil
}

func (s *Service) CleanupWorktree(ctx context.Context, workspaceID, runID uuid.UUID, deleteBranch bool) (AgentRunDTO, error) {
	row, err := s.store.Queries.GetAgentRunByID(ctx, sqlcgen.GetAgentRunByIDParams{
		ID:          runID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AgentRunDTO{}, errs.New(errs.ErrNotFound, "agent run not found")
		}
		return AgentRunDTO{}, err
	}
	if row.SandboxProvider != "local_worktree" {
		return AgentRunDTO{}, errs.New(errs.ErrBadInput, "cleanup is only applicable to local_worktree runs")
	}
	if row.BranchMode == "active_branch" {
		return AgentRunDTO{}, errs.New(errs.ErrBadInput, "cleanup is disabled for active_branch in-place runs to protect your local repository")
	}
	proj, err := s.store.Queries.GetProjectByID(ctx, sqlcgen.GetProjectByIDParams{
		ID:          row.ProjectID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return AgentRunDTO{}, err
	}

	if err := gitops.RemoveLocalWorktree(ctx, proj.LocalRepoPath, row.WorktreePath, row.BranchName, deleteBranch); err != nil {
		return AgentRunDTO{}, err
	}

	_, err = s.store.Queries.UpdateAgentRunState(ctx, sqlcgen.UpdateAgentRunStateParams{
		ID:           row.ID,
		Status:       row.Status,
		WorktreePath: pgtype.Text{String: "", Valid: true},
	})
	if err != nil {
		return AgentRunDTO{}, err
	}

	updated, err := s.store.Queries.GetAgentRunByID(ctx, sqlcgen.GetAgentRunByIDParams{
		ID:          runID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return AgentRunDTO{}, err
	}
	return fromGetRow(updated), nil
}

func (s *Service) loadLocalCompletedRun(ctx context.Context, workspaceID, runID uuid.UUID) (sqlcgen.GetAgentRunByIDRow, sqlcgen.Project, error) {
	row, err := s.store.Queries.GetAgentRunByID(ctx, sqlcgen.GetAgentRunByIDParams{
		ID:          runID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlcgen.GetAgentRunByIDRow{}, sqlcgen.Project{}, errs.New(errs.ErrNotFound, "agent run not found")
		}
		return sqlcgen.GetAgentRunByIDRow{}, sqlcgen.Project{}, err
	}
	if row.SandboxProvider != "local_worktree" {
		return sqlcgen.GetAgentRunByIDRow{}, sqlcgen.Project{}, errs.New(errs.ErrBadInput, "operation requires a local_worktree agent run")
	}
	if row.Status != "succeeded" {
		return sqlcgen.GetAgentRunByIDRow{}, sqlcgen.Project{}, errs.New(errs.ErrBadInput, "agent run must be in succeeded state")
	}
	if strings.TrimSpace(row.BranchName) == "" {
		return sqlcgen.GetAgentRunByIDRow{}, sqlcgen.Project{}, errs.New(errs.ErrBadInput, "agent run has no branch_name")
	}
	proj, err := s.store.Queries.GetProjectByID(ctx, sqlcgen.GetProjectByIDParams{
		ID:          row.ProjectID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return sqlcgen.GetAgentRunByIDRow{}, sqlcgen.Project{}, err
	}
	if len(s.allowedRepoRoots) > 0 {
		if _, err := gitops.ValidateRepoPath(s.allowedRepoRoots, proj.LocalRepoPath); err != nil {
			return sqlcgen.GetAgentRunByIDRow{}, sqlcgen.Project{}, errs.New(errs.ErrBadInput, err.Error())
		}
	}
	return row, proj, nil
}

func (s *Service) resolveWorkspaceGitHub(ctx context.Context, workspaceID uuid.UUID, proj sqlcgen.Project) (github.Installation, string, error) {
	if proj.GithubInstallationID != nil {
		instRow, err := s.store.Queries.GetGitHubInstallationByID(ctx, sqlcgen.GetGitHubInstallationByIDParams{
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
			tok, tokErr := s.git.GetCloneToken(ctx, inst)
			if tokErr == nil && tok != "" {
				inst.AccessToken = tok
				return inst, tok, nil
			}
		}
	}
	if s.workspaces != nil {
		pat, err := s.workspaces.GetDecryptedSecret(ctx, workspaceID, "github_pat")
		if err == nil && strings.TrimSpace(pat) != "" {
			return github.Installation{
				AuthMode:    "pat_fallback",
				AccessToken: strings.TrimSpace(pat),
			}, strings.TrimSpace(pat), nil
		}
	}
	return github.Installation{}, "", errs.New(errs.ErrBadInput, "configure a github_pat workspace secret in Settings before pushing to GitHub")
}

func (s *Service) appendAndPublishEvent(ctx context.Context, runID uuid.UUID, eventType string, payload map[string]any) {
	maxSeq, err := s.store.Queries.GetMaxAgentRunEventSeq(ctx, runID)
	if err != nil {
		return
	}
	rawPayload, _ := json.Marshal(payload)
	row, err := s.store.Queries.InsertAgentRunEvent(ctx, sqlcgen.InsertAgentRunEventParams{
		AgentRunID: runID,
		Seq:        maxSeq + 1,
		EventType:  eventType,
		Payload:    rawPayload,
	})
	if err != nil {
		return
	}
	if s.rds != nil {
		if dtoBytes, mErr := json.Marshal(toEventDTO(row)); mErr == nil {
			_ = s.rds.PublishRunEvent(ctx, runID, dtoBytes)
		}
	}
}
