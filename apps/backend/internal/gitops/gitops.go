package gitops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// LocalRepoStatus describes the checked-out branch and working tree state of a local git repository.
type LocalRepoStatus struct {
	Valid           bool   `json:"valid"`
	RepoPath        string `json:"repo_path"`
	ActiveBranch    string `json:"active_branch"`
	DetachedHead    bool   `json:"detached_head"`
	HeadSHA         string `json:"head_sha"`
	IsDirty         bool   `json:"is_dirty"`
	DirtyFilesCount int    `json:"dirty_files_count"`
	Error           string `json:"error,omitempty"`
}

// GetActiveBranch returns the currently checked-out branch name or whether HEAD is detached.
func GetActiveBranch(ctx context.Context, repoPath string) (branch string, detached bool, err error) {
	out, symErr := RunGit(ctx, repoPath, "symbolic-ref", "--quiet", "--short", "HEAD")
	if symErr == nil {
		return strings.TrimSpace(out), false, nil
	}
	if _, headErr := RunGit(ctx, repoPath, "rev-parse", "--verify", "HEAD"); headErr == nil {
		return "", true, nil
	}
	return "", false, fmt.Errorf("resolve active branch: %w", symErr)
}

// InspectLocalRepo validates rawPath against allowedRoots and returns its active branch and dirty status.
func InspectLocalRepo(ctx context.Context, allowedRoots []string, rawPath string) LocalRepoStatus {
	trimmed := strings.TrimSpace(rawPath)
	resolved, err := ValidateRepoPath(allowedRoots, trimmed)
	if err != nil {
		return LocalRepoStatus{
			Valid:    false,
			RepoPath: trimmed,
			Error:    err.Error(),
		}
	}

	branch, detached, err := GetActiveBranch(ctx, resolved)
	if err != nil {
		return LocalRepoStatus{
			Valid:    false,
			RepoPath: resolved,
			Error:    err.Error(),
		}
	}

	var headSHA string
	if out, headErr := RunGit(ctx, resolved, "rev-parse", "--short", "HEAD"); headErr == nil {
		headSHA = strings.TrimSpace(out)
	}

	statusOut, err := RunGit(ctx, resolved, "status", "--porcelain")
	if err != nil {
		return LocalRepoStatus{
			Valid:    false,
			RepoPath: resolved,
			Error:    fmt.Sprintf("check repo status: %v", err),
		}
	}

	dirtyCount := 0
	for _, line := range strings.Split(strings.TrimRight(statusOut, "\r\n"), "\n") {
		if strings.TrimSpace(line) != "" {
			dirtyCount++
		}
	}

	return LocalRepoStatus{
		Valid:           true,
		RepoPath:        resolved,
		ActiveBranch:    branch,
		DetachedHead:    detached,
		HeadSHA:         headSHA,
		IsDirty:         dirtyCount > 0,
		DirtyFilesCount: dirtyCount,
	}
}

// ValidateRepoPath verifies that rawPath points to an existing Git repository inside allowedRoots.
func ValidateRepoPath(allowedRoots []string, rawPath string) (string, error) {
	if len(allowedRoots) == 0 {
		return "", errors.New("LOCAL_REPO_ALLOWED_ROOTS must be configured before using local_worktree mode")
	}
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", errors.New("project local_repo_path is required for local_worktree mode")
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("resolve local_repo_path: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("local_repo_path does not exist: %w", err)
	}
	resolved = filepath.Clean(resolved)

	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", errors.New("local_repo_path must point to an existing directory")
	}

	allowed := false
	for _, rawRoot := range allowedRoots {
		rootAbs, rErr := filepath.Abs(strings.TrimSpace(rawRoot))
		if rErr != nil {
			continue
		}
		if evalRoot, eErr := filepath.EvalSymlinks(rootAbs); eErr == nil {
			rootAbs = evalRoot
		}
		rootAbs = filepath.Clean(rootAbs)

		rel, relErr := filepath.Rel(rootAbs, resolved)
		if relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", fmt.Errorf("local_repo_path %q is outside LOCAL_REPO_ALLOWED_ROOTS", resolved)
	}

	out, err := RunGit(context.Background(), resolved, "rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(out) != "true" {
		return "", fmt.Errorf("local_repo_path %q is not a valid git repository", resolved)
	}
	return resolved, nil
}

// ReadWorktreeDiff inspects git diff --stat and full unified patch for a run's commits or worktree.
func ReadWorktreeDiff(ctx context.Context, repoPath, worktreePath, baseCommit, headCommit string) (diffStat string, patch string, err error) {
	targetDir := strings.TrimSpace(worktreePath)
	if targetDir == "" {
		targetDir = strings.TrimSpace(repoPath)
	}
	if _, statErr := os.Stat(targetDir); statErr != nil {
		targetDir = strings.TrimSpace(repoPath)
	}
	if targetDir == "" {
		return "", "", errors.New("local repository directory is unavailable")
	}

	if baseCommit != "" && headCommit != "" {
		statOut, statErr := RunGit(ctx, targetDir, "diff", "--stat", baseCommit+".."+headCommit)
		if statErr != nil {
			return "", "", statErr
		}
		patchOut, patchErr := RunGit(ctx, targetDir, "diff", baseCommit+".."+headCommit)
		if patchErr != nil {
			return "", "", patchErr
		}
		return strings.TrimSpace(statOut), patchOut, nil
	}

	statOut, err := RunGit(ctx, targetDir, "diff", "--stat")
	if err != nil {
		return "", "", err
	}
	patchOut, err := RunGit(ctx, targetDir, "diff")
	if err != nil {
		return "", "", err
	}
	return strings.TrimSpace(statOut), patchOut, nil
}

// ReadWorkingTreeDiff inspects staged, unstaged, committed-since-base, and untracked changes in an in-place repo.
func ReadWorkingTreeDiff(ctx context.Context, repoPath, baseCommit string) (diffStat string, patch string, hasChanges bool, err error) {
	targetDir := strings.TrimSpace(repoPath)
	if targetDir == "" {
		return "", "", false, errors.New("local repository directory is unavailable")
	}

	statusOut, err := RunGit(ctx, targetDir, "status", "--porcelain")
	if err != nil {
		return "", "", false, err
	}

	headOut, headErr := RunGit(ctx, targetDir, "rev-parse", "HEAD")
	headSHA := strings.TrimSpace(headOut)

	diffRef := strings.TrimSpace(baseCommit)
	if diffRef == "" && headErr == nil {
		diffRef = "HEAD"
	}

	var statParts []string
	var patchParts []string

	if diffRef != "" {
		statOut, statErr := RunGit(ctx, targetDir, "diff", "--stat", diffRef)
		if statErr != nil {
			return "", "", false, statErr
		}
		if s := strings.TrimSpace(statOut); s != "" {
			statParts = append(statParts, s)
		}
		patchOut, patchErr := RunGit(ctx, targetDir, "diff", diffRef)
		if patchErr != nil {
			return "", "", false, patchErr
		}
		if p := strings.TrimSpace(patchOut); p != "" {
			patchParts = append(patchParts, patchOut)
		}
	}

	untrackedOut, uErr := RunGit(ctx, targetDir, "ls-files", "--others", "--exclude-standard")
	if uErr == nil {
		var untrackedFiles []string
		for _, line := range strings.Split(strings.TrimRight(untrackedOut, "\r\n"), "\n") {
			f := strings.TrimSpace(line)
			if f != "" {
				untrackedFiles = append(untrackedFiles, f)
			}
		}
		for _, f := range untrackedFiles {
			statParts = append(statParts, fmt.Sprintf(" %s | (untracked new file)", f))
			if filePatch := readUntrackedFilePatch(ctx, targetDir, f); filePatch != "" {
				patchParts = append(patchParts, filePatch)
			}
		}
	}

	hasChanges = strings.TrimSpace(statusOut) != "" || (baseCommit != "" && headErr == nil && headSHA != baseCommit)
	return strings.Join(statParts, "\n"), strings.Join(patchParts, "\n"), hasChanges, nil
}

func readUntrackedFilePatch(ctx context.Context, repoDir, relPath string) string {
	cmd := exec.CommandContext(ctx, "git", "-C", repoDir, "diff", "--no-index", "--", "/dev/null", relPath)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out)
	}
	var exitErr *exec.ExitError
	// git diff --no-index exits with 1 whenever differences exist.
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return string(out)
	}
	return ""
}

// ResolveTargetBaseBranch returns the verified base branch (or current HEAD branch fallback) for repoPath.
func ResolveTargetBaseBranch(ctx context.Context, repoPath, baseBranch string) (string, error) {
	targetBase := strings.TrimSpace(baseBranch)
	if targetBase == "" {
		targetBase = "main"
	}
	if _, err := RunGit(ctx, repoPath, "rev-parse", "--verify", targetBase); err != nil {
		cur, curErr := RunGit(ctx, repoPath, "rev-parse", "--abbrev-ref", "HEAD")
		if curErr != nil {
			return "", fmt.Errorf("base branch %q not found: %w", targetBase, err)
		}
		targetBase = strings.TrimSpace(cur)
	}
	return targetBase, nil
}

// MergeLocalBranch safely merges a completed run branch into baseBranch when the main working tree is clean.
func MergeLocalBranch(ctx context.Context, repoPath, worktreePath, baseBranch, branchName string) error {
	if strings.TrimSpace(repoPath) == "" || strings.TrimSpace(branchName) == "" {
		return errors.New("repo_path and branch_name are required")
	}
	statusOut, err := RunGit(ctx, repoPath, "status", "--porcelain")
	if err != nil {
		return fmt.Errorf("check repo status: %w", err)
	}
	if strings.TrimSpace(statusOut) != "" {
		return errors.New("main local repository has uncommitted changes; commit or stash them before merging")
	}

	targetBase, err := ResolveTargetBaseBranch(ctx, repoPath, baseBranch)
	if err != nil {
		return err
	}

	if _, err := RunGit(ctx, repoPath, "checkout", targetBase); err != nil {
		return fmt.Errorf("checkout %s: %w", targetBase, err)
	}
	if _, err := RunGit(ctx, repoPath, "merge", "--no-ff", branchName, "-m", "Merge "+branchName); err != nil {
		_, _ = RunGit(ctx, repoPath, "merge", "--abort")
		return fmt.Errorf("merge %s into %s failed: %w", branchName, targetBase, err)
	}

	return RemoveLocalWorktree(ctx, repoPath, worktreePath, branchName, true)
}

// PushLocalBranch pushes a local branch to GitHub origin using a temporary GIT_ASKPASS script.
func PushLocalBranch(ctx context.Context, repoPath, branchName, token string) error {
	if strings.TrimSpace(repoPath) == "" || strings.TrimSpace(branchName) == "" {
		return errors.New("repo_path and branch_name are required")
	}
	askpassFile, err := os.CreateTemp("", "todoflow-askpass-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(askpassFile.Name()) }()

	script := "#!/bin/sh\ncase \"$1\" in\n*Username*) echo \"x-access-token\" ;;\n*) echo \"$GIT_ASKPASS_TOKEN\" ;;\nesac\n"
	if _, err := askpassFile.WriteString(script); err != nil {
		_ = askpassFile.Close()
		return err
	}
	if err := askpassFile.Close(); err != nil {
		return err
	}
	if err := os.Chmod(askpassFile.Name(), 0o700); err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, "git", "-C", repoPath, "push", "-u", "origin", branchName)
	cmd.Env = MergeEnv(os.Environ(), map[string]string{
		"GIT_TERMINAL_PROMPT": "0",
		"GIT_ASKPASS":         askpassFile.Name(),
		"GIT_ASKPASS_TOKEN":   token,
	})
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git push origin %s: %s (%w)", branchName, strings.TrimSpace(string(out)), err)
	}
	return nil
}

// RemoveLocalWorktree removes the temporary worktree directory and optionally deletes the branch.
func RemoveLocalWorktree(ctx context.Context, repoPath, worktreePath, branchName string, deleteBranch bool) error {
	if strings.TrimSpace(repoPath) != "" && strings.TrimSpace(worktreePath) != "" {
		_, _ = RunGit(ctx, repoPath, "worktree", "remove", "--force", worktreePath)
	}
	if strings.TrimSpace(worktreePath) != "" {
		_ = os.RemoveAll(worktreePath)
	}
	if strings.TrimSpace(repoPath) != "" {
		_, _ = RunGit(ctx, repoPath, "worktree", "prune")
		if deleteBranch && strings.TrimSpace(branchName) != "" {
			_, _ = RunGit(ctx, repoPath, "branch", "-D", branchName)
		}
	}
	return nil
}

// RunGit runs a git command in dir without shell interpolation.
func RunGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %s (%w)", strings.Join(args, " "), strings.TrimSpace(string(out)), err)
	}
	return string(out), nil
}

// MergeEnv merges extra environment key/value pairs onto base.
func MergeEnv(base []string, extra map[string]string) []string {
	if len(extra) == 0 {
		return base
	}
	out := make([]string, 0, len(base)+len(extra))
	out = append(out, base...)
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}
