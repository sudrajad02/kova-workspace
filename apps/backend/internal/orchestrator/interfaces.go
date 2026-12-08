package orchestrator

import (
	"context"
	"time"
)

type SandboxSpec struct {
	RunID         string
	IssueKey      string
	BranchName    string
	BaseBranch    string
	BranchMode    string
	LocalRepoPath string
	RepoCloneURL  string
	GitAuthToken  string
	Image         string
	Env           map[string]string
	CPULimitNano  int64
	MemoryBytes   int64
	Timeout       time.Duration
	WorkDir       string
}

type SandboxHandle struct {
	ID         string
	Provider   string
	WorkDir    string
	BaseCommit string
	BranchName string
	BaseBranch string
	InPlace    bool
	Meta       map[string]string
}

type ExecResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

type LogSink func(stream string, line string)

// SandboxProvider abstracts isolated execution backends (Local Git Worktree, Docker, or Cloud Sandboxes).
type SandboxProvider interface {
	Name() string
	Provision(ctx context.Context, spec SandboxSpec) (SandboxHandle, error)
	Exec(ctx context.Context, handle SandboxHandle, cmd []string, env map[string]string, sink LogSink) (ExecResult, error)
	Destroy(ctx context.Context, handle SandboxHandle) error
}

type RunnerInput struct {
	IssueKey        string
	Prompt          string
	MCPEndpoint     string
	MCPRunToken     string
	Model           string
	ReasoningEffort string
	LLMProvider     string
	LLMAPIKey       string
	RepoDir         string
	IsSandboxed     bool
}

// AgentRunner abstracts coding agent CLI/engines executed inside a sandbox or worktree.
type AgentRunner interface {
	Name() string
	BuildEnv(in RunnerInput) map[string]string
	BuildCommand(in RunnerInput) []string
}

// PreflightRunner is optionally implemented by runners that must validate
// external prerequisites (such as MCP server registration) before execution.
type PreflightRunner interface {
	Preflight(ctx context.Context, in RunnerInput) error
}
