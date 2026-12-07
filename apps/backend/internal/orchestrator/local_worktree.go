package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"todoflow/backend/internal/gitops"
)

// LocalWorktreeProvider isolates agent runs on the local host using dedicated git worktrees.
type LocalWorktreeProvider struct {
	allowedRoots    []string
	baseWorktreeDir string
}

func NewLocalWorktreeProvider(allowedRoots []string, baseWorktreeDir string) *LocalWorktreeProvider {
	cleaned := make([]string, 0, len(allowedRoots))
	for _, r := range allowedRoots {
		trimmed := strings.TrimSpace(r)
		if trimmed == "" {
			continue
		}
		cleaned = append(cleaned, trimmed)
	}
	if strings.TrimSpace(baseWorktreeDir) == "" {
		baseWorktreeDir = filepath.Join(os.TempDir(), "todoflow-worktrees")
	}
	return &LocalWorktreeProvider{
		allowedRoots:    cleaned,
		baseWorktreeDir: filepath.Clean(baseWorktreeDir),
	}
}

func (p *LocalWorktreeProvider) Name() string {
	return "local_worktree"
}

func (p *LocalWorktreeProvider) Provision(ctx context.Context, spec SandboxSpec) (SandboxHandle, error) {
	repoPath, err := gitops.ValidateRepoPath(p.allowedRoots, spec.LocalRepoPath)
	if err != nil {
		return SandboxHandle{}, err
	}

	activeBranch, detached, branchErr := gitops.GetActiveBranch(ctx, repoPath)
	branchMode := strings.TrimSpace(spec.BranchMode)
	if branchMode == "" {
		branchMode = "new_branch"
	}

	if branchMode == "active_branch" {
		if branchErr != nil {
			return SandboxHandle{}, branchErr
		}
		if detached || activeBranch == "" {
			return SandboxHandle{}, errors.New("local repository is in detached HEAD state; checkout a branch before running in active_branch mode")
		}
		var baseCommit string
		if out, revErr := gitops.RunGit(ctx, repoPath, "rev-parse", "--verify", "HEAD"); revErr == nil {
			baseCommit = strings.TrimSpace(out)
		}
		return SandboxHandle{
			ID:         spec.RunID,
			Provider:   p.Name(),
			WorkDir:    repoPath,
			BaseCommit: baseCommit,
			BranchName: activeBranch,
			BaseBranch: activeBranch,
			InPlace:    true,
			Meta: map[string]string{
				"repo_path":   repoPath,
				"branch_name": activeBranch,
				"in_place":    "true",
			},
		}, nil
	}

	if err := os.MkdirAll(p.baseWorktreeDir, 0o755); err != nil {
		return SandboxHandle{}, fmt.Errorf("create worktree base dir: %w", err)
	}

	worktreeDir := filepath.Join(p.baseWorktreeDir, spec.RunID)
	resolvedBaseBranch, baseCommit, err := resolveNewBranchBase(ctx, repoPath, activeBranch, detached, branchErr, spec.BaseBranch)
	if err != nil {
		return SandboxHandle{}, err
	}

	if _, err := gitops.RunGit(ctx, repoPath, "worktree", "add", "-b", spec.BranchName, worktreeDir, baseCommit); err != nil {
		return SandboxHandle{}, fmt.Errorf("git worktree add: %w", err)
	}

	return SandboxHandle{
		ID:         spec.RunID,
		Provider:   p.Name(),
		WorkDir:    worktreeDir,
		BaseCommit: baseCommit,
		BranchName: spec.BranchName,
		BaseBranch: resolvedBaseBranch,
		InPlace:    false,
		Meta: map[string]string{
			"repo_path":   repoPath,
			"branch_name": spec.BranchName,
			"base_branch": resolvedBaseBranch,
		},
	}, nil
}

func resolveNewBranchBase(
	ctx context.Context,
	repoPath, activeBranch string,
	detached bool,
	branchErr error,
	fallbackBase string,
) (baseBranch string, baseCommit string, err error) {
	if branchErr == nil && !detached && activeBranch != "" {
		out, revErr := gitops.RunGit(ctx, repoPath, "rev-parse", "--verify", activeBranch)
		if revErr != nil {
			return "", "", fmt.Errorf("active branch %q has no valid commit yet: %w", activeBranch, revErr)
		}
		return activeBranch, strings.TrimSpace(out), nil
	}

	candidate := strings.TrimSpace(fallbackBase)
	if candidate == "" {
		candidate = "HEAD"
	}
	if out, revErr := gitops.RunGit(ctx, repoPath, "rev-parse", "--verify", candidate); revErr == nil {
		return candidate, strings.TrimSpace(out), nil
	}

	out, headErr := gitops.RunGit(ctx, repoPath, "rev-parse", "--verify", "HEAD")
	if headErr != nil {
		return "", "", fmt.Errorf("resolve base commit for %q: %w", candidate, headErr)
	}
	return "HEAD", strings.TrimSpace(out), nil
}

func (p *LocalWorktreeProvider) Exec(
	ctx context.Context,
	handle SandboxHandle,
	cmdArgs []string,
	env map[string]string,
	sink LogSink,
) (ExecResult, error) {
	if len(cmdArgs) == 0 {
		return ExecResult{}, errors.New("empty command")
	}

	cmd := exec.CommandContext(ctx, cmdArgs[0], cmdArgs[1:]...)
	cmd.Dir = handle.WorkDir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}

	cmd.Env = gitops.MergeEnv(os.Environ(), env)
	return runStreamingCommand(ctx, cmd, sink)
}

func (p *LocalWorktreeProvider) Destroy(ctx context.Context, handle SandboxHandle) error {
	if handle.InPlace || handle.Meta["in_place"] == "true" {
		return nil
	}
	return gitops.RemoveLocalWorktree(ctx, handle.Meta["repo_path"], handle.WorkDir, "", false)
}
