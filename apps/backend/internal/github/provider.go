package github

import "context"

// Installation represents a workspace GitHub App installation or PAT fallback binding.
type Installation struct {
	AuthMode       string // "github_app" | "pat_fallback"
	InstallationID int64
	AccountLogin   string
	AccessToken    string
}

type Repository struct {
	Owner         string `json:"owner"`
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
}

type CreatePRRequest struct {
	Owner      string
	Repo       string
	HeadBranch string
	BaseBranch string
	Title      string
	Body       string
	Draft      bool
}

type PRResult struct {
	Number int32  `json:"number"`
	URL    string `json:"url"`
}

// GitProvider abstracts GitHub App and PAT fallback operations for Milestone 2.
type GitProvider interface {
	GetCloneToken(ctx context.Context, inst Installation) (string, error)
	ListRepositories(ctx context.Context, inst Installation) ([]Repository, error)
	CreatePullRequest(ctx context.Context, inst Installation, req CreatePRRequest) (PRResult, error)
}
