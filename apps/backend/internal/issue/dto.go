package issue

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"todoflow/backend/internal/platform/db/sqlcgen"
)

type AcceptanceCriterion struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Completed bool   `json:"completed"`
}

type CreateIssueRequest struct {
	Title              string                `json:"title" binding:"required,min=2,max=255"`
	Description        string                `json:"description"`
	AcceptanceCriteria []AcceptanceCriterion `json:"acceptance_criteria"`
	Status             string                `json:"status" binding:"omitempty,oneof=backlog todo in_progress in_review done"`
	Priority           string                `json:"priority" binding:"omitempty,oneof=low medium high urgent"`
	Labels             []string              `json:"labels"`
	ParentIssueID      *uuid.UUID            `json:"parent_issue_id"`
	AssigneeID         *uuid.UUID            `json:"assignee_id"`
}

type UpdateIssueRequest struct {
	Title              *string                `json:"title" binding:"omitempty,min=2,max=255"`
	Description        *string                `json:"description"`
	AcceptanceCriteria *[]AcceptanceCriterion `json:"acceptance_criteria"`
	Status             *string                `json:"status" binding:"omitempty,oneof=backlog todo in_progress in_review done"`
	Priority           *string                `json:"priority" binding:"omitempty,oneof=low medium high urgent"`
	Labels             *[]string              `json:"labels"`
	Position           *float64               `json:"position"`
	AssigneeID         *uuid.UUID             `json:"assignee_id"`
	BranchName         *string                `json:"branch_name"`
	PrURL              *string                `json:"pr_url"`
	PrNumber           *int32                 `json:"pr_number"`
}

type AddCommentRequest struct {
	Body string `json:"body" binding:"required,min=1"`
}

type IssueDTO struct {
	ID                 uuid.UUID             `json:"id"`
	WorkspaceID        uuid.UUID             `json:"workspace_id"`
	ProjectID          uuid.UUID             `json:"project_id"`
	ParentIssueID      *uuid.UUID            `json:"parent_issue_id"`
	IssueKey           string                `json:"issue_key"`
	Title              string                `json:"title"`
	Description        string                `json:"description"`
	AcceptanceCriteria []AcceptanceCriterion `json:"acceptance_criteria"`
	Status             string                `json:"status"`
	Priority           string                `json:"priority"`
	Labels             []string              `json:"labels"`
	Position           float64               `json:"position"`
	AssigneeID         *uuid.UUID            `json:"assignee_id"`
	PrURL              string                `json:"pr_url"`
	PrNumber           *int32                `json:"pr_number"`
	BranchName         string                `json:"branch_name"`
	CreatedBy          *uuid.UUID            `json:"created_by"`
	CreatedAt          time.Time             `json:"created_at"`
	UpdatedAt          time.Time             `json:"updated_at"`
}

type CommentDTO struct {
	ID           uuid.UUID  `json:"id"`
	IssueID      uuid.UUID  `json:"issue_id"`
	AuthorType   string     `json:"author_type"`
	AuthorID     *uuid.UUID `json:"author_id"`
	AgentRunID   *uuid.UUID `json:"agent_run_id"`
	AuthorName   string     `json:"author_name"`
	AuthorAvatar string     `json:"author_avatar"`
	Body         string     `json:"body"`
	CreatedAt    time.Time  `json:"created_at"`
}

type AgentRunSummaryDTO struct {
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

type IssueDetailDTO struct {
	Issue     IssueDTO             `json:"issue"`
	SubIssues []IssueDTO           `json:"sub_issues"`
	Comments  []CommentDTO         `json:"comments"`
	AgentRuns []AgentRunSummaryDTO `json:"agent_runs"`
}

func ToDTO(i sqlcgen.Issue) IssueDTO {
	ac := make([]AcceptanceCriterion, 0)
	if len(i.AcceptanceCriteria) > 0 {
		_ = json.Unmarshal(i.AcceptanceCriteria, &ac)
	}
	labels := i.Labels
	if labels == nil {
		labels = []string{}
	}
	var prNum *int32
	if i.PrNumber.Valid {
		v := i.PrNumber.Int32
		prNum = &v
	}

	return IssueDTO{
		ID:                 i.ID,
		WorkspaceID:        i.WorkspaceID,
		ProjectID:          i.ProjectID,
		ParentIssueID:      i.ParentIssueID,
		IssueKey:           i.IssueKey,
		Title:              i.Title,
		Description:        i.Description,
		AcceptanceCriteria: ac,
		Status:             i.Status,
		Priority:           i.Priority,
		Labels:             labels,
		Position:           i.Position,
		AssigneeID:         i.AssigneeID,
		PrURL:              i.PrUrl,
		PrNumber:           prNum,
		BranchName:         i.BranchName,
		CreatedBy:          i.CreatedBy,
		CreatedAt:          i.CreatedAt,
		UpdatedAt:          i.UpdatedAt,
	}
}
