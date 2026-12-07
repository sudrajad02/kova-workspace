package agentrun

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"todoflow/backend/internal/platform/db/sqlcgen"
)

type TriggerRunRequest struct {
	RunnerType      string  `json:"runner_type" binding:"omitempty,oneof=opencode claude_code codex agy mock"`
	ExecutionMode   string  `json:"execution_mode" binding:"omitempty,oneof=local_worktree github_docker"`
	BranchMode      string  `json:"branch_mode" binding:"omitempty,oneof=new_branch active_branch"`
	Model           *string `json:"model" binding:"omitempty,max=120"`
	ReasoningEffort *string `json:"reasoning_effort" binding:"omitempty,max=24"`
}

type CleanupWorktreeRequest struct {
	DeleteBranch bool `json:"delete_branch"`
}

type AgentRunDiffDTO struct {
	RunID         uuid.UUID `json:"run_id"`
	BranchName    string    `json:"branch_name"`
	WorktreePath  string    `json:"worktree_path"`
	BaseCommitSHA string    `json:"base_commit_sha"`
	HeadCommitSHA string    `json:"head_commit_sha"`
	DiffStat      string    `json:"diff_stat"`
	Patch         string    `json:"patch"`
}

type AgentRunDTO struct {
	ID              uuid.UUID  `json:"id"`
	WorkspaceID     uuid.UUID  `json:"workspace_id"`
	ProjectID       uuid.UUID  `json:"project_id"`
	IssueID         uuid.UUID  `json:"issue_id"`
	IssueKey        string     `json:"issue_key"`
	IssueTitle      string     `json:"issue_title"`
	ProjectKey      string     `json:"project_key"`
	ProjectName     string     `json:"project_name"`
	TriggeredBy     *uuid.UUID `json:"triggered_by"`
	RunnerType      string     `json:"runner_type"`
	Model           string     `json:"model"`
	ReasoningEffort string     `json:"reasoning_effort"`
	SandboxProvider string     `json:"sandbox_provider"`
	SandboxID       string     `json:"sandbox_id"`
	Status          string     `json:"status"`
	BranchMode      string     `json:"branch_mode"`
	BaseBranch      string     `json:"base_branch"`
	BranchName      string     `json:"branch_name"`
	PrURL           string     `json:"pr_url"`
	Summary         string     `json:"summary"`
	ErrorMessage    string     `json:"error_message"`
	WorktreePath    string     `json:"worktree_path"`
	DiffSummary     string     `json:"diff_summary"`
	BaseCommitSHA   string     `json:"base_commit_sha"`
	HeadCommitSHA   string     `json:"head_commit_sha"`
	StartedAt       *time.Time `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

type AgentRunEventDTO struct {
	ID         int64          `json:"id"`
	AgentRunID uuid.UUID      `json:"agent_run_id"`
	Seq        int32          `json:"seq"`
	EventType  string         `json:"event_type"`
	Payload    map[string]any `json:"payload"`
	CreatedAt  time.Time      `json:"created_at"`
}

type AgentRunDetailDTO struct {
	Run          AgentRunDTO        `json:"run"`
	Events       []AgentRunEventDTO `json:"events"`
	WorkerOnline bool               `json:"worker_online"`
}

func fromGetRow(r sqlcgen.GetAgentRunByIDRow) AgentRunDTO {
	return AgentRunDTO{
		ID:              r.ID,
		WorkspaceID:     r.WorkspaceID,
		ProjectID:       r.ProjectID,
		IssueID:         r.IssueID,
		IssueKey:        r.IssueKey,
		IssueTitle:      r.IssueTitle,
		ProjectKey:      r.ProjectKey,
		ProjectName:     r.ProjectName,
		TriggeredBy:     r.TriggeredBy,
		RunnerType:      r.RunnerType,
		Model:           r.Model,
		ReasoningEffort: r.ReasoningEffort,
		SandboxProvider: r.SandboxProvider,
		SandboxID:       r.SandboxID,
		Status:          r.Status,
		BranchMode:      r.BranchMode,
		BaseBranch:      r.BaseBranch,
		BranchName:      r.BranchName,
		PrURL:           r.PrUrl,
		Summary:         r.Summary,
		ErrorMessage:    r.ErrorMessage,
		WorktreePath:    r.WorktreePath,
		DiffSummary:     r.DiffSummary,
		BaseCommitSHA:   r.BaseCommitSha,
		HeadCommitSHA:   r.HeadCommitSha,
		StartedAt:       r.StartedAt,
		FinishedAt:      r.FinishedAt,
		CreatedAt:       r.CreatedAt,
	}
}

func fromListRow(r sqlcgen.ListAgentRunsByWorkspaceRow) AgentRunDTO {
	return AgentRunDTO{
		ID:              r.ID,
		WorkspaceID:     r.WorkspaceID,
		ProjectID:       r.ProjectID,
		IssueID:         r.IssueID,
		IssueKey:        r.IssueKey,
		IssueTitle:      r.IssueTitle,
		ProjectKey:      r.ProjectKey,
		ProjectName:     r.ProjectName,
		TriggeredBy:     r.TriggeredBy,
		RunnerType:      r.RunnerType,
		Model:           r.Model,
		ReasoningEffort: r.ReasoningEffort,
		SandboxProvider: r.SandboxProvider,
		SandboxID:       r.SandboxID,
		Status:          r.Status,
		BranchMode:      r.BranchMode,
		BaseBranch:      r.BaseBranch,
		BranchName:      r.BranchName,
		PrURL:           r.PrUrl,
		Summary:         r.Summary,
		ErrorMessage:    r.ErrorMessage,
		WorktreePath:    r.WorktreePath,
		DiffSummary:     r.DiffSummary,
		BaseCommitSHA:   r.BaseCommitSha,
		HeadCommitSHA:   r.HeadCommitSha,
		StartedAt:       r.StartedAt,
		FinishedAt:      r.FinishedAt,
		CreatedAt:       r.CreatedAt,
	}
}

func toEventDTO(e sqlcgen.AgentRunEvent) AgentRunEventDTO {
	payload := make(map[string]any)
	if len(e.Payload) > 0 {
		_ = json.Unmarshal(e.Payload, &payload)
	}
	return AgentRunEventDTO{
		ID:         e.ID,
		AgentRunID: e.AgentRunID,
		Seq:        e.Seq,
		EventType:  e.EventType,
		Payload:    payload,
		CreatedAt:  e.CreatedAt,
	}
}
