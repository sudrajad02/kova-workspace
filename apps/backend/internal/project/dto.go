package project

import (
	"time"

	"github.com/google/uuid"

	"todoflow/backend/internal/platform/db/sqlcgen"
)

type CreateProjectRequest struct {
	Key                string `json:"key" binding:"required,min=2,max=16"`
	Name               string `json:"name" binding:"required,min=2,max=120"`
	Description        string `json:"description"`
	RepoOwner          string `json:"repo_owner" binding:"max=120"`
	RepoName           string `json:"repo_name" binding:"max=120"`
	DefaultBranch      string `json:"default_branch" binding:"max=120"`
	DefaultRunner      string `json:"default_runner" binding:"omitempty,oneof=opencode claude_code codex agy mock"`
	DefaultModel       string `json:"default_model" binding:"max=120"`
	DefaultEffort      string `json:"default_effort" binding:"omitempty,max=24"`
	AgentInstructions  string `json:"agent_instructions"`
	ExecutionMode      string `json:"execution_mode" binding:"omitempty,oneof=local_worktree github_docker hybrid"`
	LocalRepoPath      string `json:"local_repo_path"`
	LocalBranchMode    string `json:"local_branch_mode" binding:"omitempty,oneof=new_branch active_branch"`
	AutoDispatchOnTodo *bool  `json:"auto_dispatch_on_todo"`
}

type UpdateProjectRequest struct {
	Name               *string `json:"name" binding:"omitempty,min=2,max=120"`
	Description        *string `json:"description"`
	RepoOwner          *string `json:"repo_owner" binding:"omitempty,max=120"`
	RepoName           *string `json:"repo_name" binding:"omitempty,max=120"`
	DefaultBranch      *string `json:"default_branch" binding:"omitempty,max=120"`
	DefaultRunner      *string `json:"default_runner" binding:"omitempty,oneof=opencode claude_code codex agy mock"`
	DefaultModel       *string `json:"default_model" binding:"omitempty,max=120"`
	DefaultEffort      *string `json:"default_effort" binding:"omitempty,max=24"`
	AgentInstructions  *string `json:"agent_instructions"`
	ExecutionMode      *string `json:"execution_mode" binding:"omitempty,oneof=local_worktree github_docker hybrid"`
	LocalRepoPath      *string `json:"local_repo_path"`
	LocalBranchMode    *string `json:"local_branch_mode" binding:"omitempty,oneof=new_branch active_branch"`
	AutoDispatchOnTodo *bool   `json:"auto_dispatch_on_todo"`
}

type InspectLocalRepoRequest struct {
	LocalRepoPath string `json:"local_repo_path" binding:"required"`
}

type ProjectDTO struct {
	ID                 uuid.UUID `json:"id"`
	WorkspaceID        uuid.UUID `json:"workspace_id"`
	Key                string    `json:"key"`
	Name               string    `json:"name"`
	Description        string    `json:"description"`
	RepoOwner          string    `json:"repo_owner"`
	RepoName           string    `json:"repo_name"`
	DefaultBranch      string    `json:"default_branch"`
	DefaultRunner      string    `json:"default_runner"`
	DefaultModel       string    `json:"default_model"`
	DefaultEffort      string    `json:"default_effort"`
	AgentInstructions  string    `json:"agent_instructions"`
	ExecutionMode      string    `json:"execution_mode"`
	LocalRepoPath      string    `json:"local_repo_path"`
	LocalBranchMode    string    `json:"local_branch_mode"`
	AutoDispatchOnTodo bool      `json:"auto_dispatch_on_todo"`
	IssueSeq           int32     `json:"issue_seq"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

func ToDTO(p sqlcgen.Project) ProjectDTO {
	return ProjectDTO{
		ID:                 p.ID,
		WorkspaceID:        p.WorkspaceID,
		Key:                p.Key,
		Name:               p.Name,
		Description:        p.Description,
		RepoOwner:          p.RepoOwner,
		RepoName:           p.RepoName,
		DefaultBranch:      p.DefaultBranch,
		DefaultRunner:      p.DefaultRunner,
		DefaultModel:       p.DefaultModel,
		DefaultEffort:      p.DefaultEffort,
		AgentInstructions:  p.AgentInstructions,
		ExecutionMode:      p.ExecutionMode,
		LocalRepoPath:      p.LocalRepoPath,
		LocalBranchMode:    p.LocalBranchMode,
		AutoDispatchOnTodo: p.AutoDispatchOnTodo,
		IssueSeq:           p.IssueSeq,
		CreatedAt:          p.CreatedAt,
		UpdatedAt:          p.UpdatedAt,
	}
}
