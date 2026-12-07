package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"todoflow/backend/internal/gitops"
)

// DockerSandboxProvider executes agent runs inside isolated Docker containers.
type DockerSandboxProvider struct {
	defaultImage string
}

func NewDockerSandboxProvider(defaultImage string) *DockerSandboxProvider {
	if strings.TrimSpace(defaultImage) == "" {
		defaultImage = "todoflow-sandbox:latest"
	}
	return &DockerSandboxProvider{defaultImage: defaultImage}
}

func (p *DockerSandboxProvider) Name() string {
	return "docker"
}

func (p *DockerSandboxProvider) Provision(ctx context.Context, spec SandboxSpec) (SandboxHandle, error) {
	if strings.TrimSpace(spec.RepoCloneURL) == "" {
		return SandboxHandle{}, errors.New("RepoCloneURL is required for docker sandbox provisioning")
	}

	image := strings.TrimSpace(spec.Image)
	if image == "" {
		image = p.defaultImage
	}

	shortID := strings.ReplaceAll(spec.RunID, "-", "")
	if len(shortID) > 12 {
		shortID = shortID[:12]
	}
	containerName := "todoflow-run-" + shortID

	args := []string{
		"run", "-d",
		"--name", containerName,
		"--cap-drop=ALL",
		"--security-opt=no-new-privileges",
		"--add-host=host.docker.internal:host-gateway",
		"-w", "/workspace",
	}
	if spec.CPULimitNano > 0 {
		cpus := float64(spec.CPULimitNano) / 1_000_000_000.0
		args = append(args, "--cpus", strconv.FormatFloat(cpus, 'f', 2, 64))
	}
	if spec.MemoryBytes > 0 {
		memMB := spec.MemoryBytes / (1024 * 1024)
		if memMB > 0 {
			args = append(args, "--memory", fmt.Sprintf("%dm", memMB))
		}
	}
	args = append(args, image, "sleep", "infinity")

	runCmd := exec.CommandContext(ctx, "docker", args...)
	if out, err := runCmd.CombinedOutput(); err != nil {
		return SandboxHandle{}, fmt.Errorf("docker run: %s (%w)", strings.TrimSpace(string(out)), err)
	}

	handle := SandboxHandle{
		ID:       containerName,
		Provider: p.Name(),
		WorkDir:  "/workspace",
		Meta: map[string]string{
			"branch_name": spec.BranchName,
		},
	}

	// Clone repository safely inside /workspace via temporary GIT_ASKPASS without logging tokens.
	cloneScript := `
set -e
ASKPASS=$(mktemp)
trap 'rm -f "$ASKPASS"' EXIT
printf '#!/bin/sh\ncase "$1" in\n*Username*) echo "x-access-token" ;;\n*) echo "$GIT_ASKPASS_TOKEN" ;;\nesac\n' > "$ASKPASS"
chmod +x "$ASKPASS"
if [ -n "$TODOFLOW_BASE_BRANCH" ]; then
  GIT_ASKPASS="$ASKPASS" git clone --branch "$TODOFLOW_BASE_BRANCH" "$TODOFLOW_CLONE_URL" /workspace || GIT_ASKPASS="$ASKPASS" git clone "$TODOFLOW_CLONE_URL" /workspace
else
  GIT_ASKPASS="$ASKPASS" git clone "$TODOFLOW_CLONE_URL" /workspace
fi
cd /workspace
git checkout -b "$TODOFLOW_BRANCH_NAME"
git rev-parse HEAD
`
	cloneEnv := map[string]string{
		"GIT_TERMINAL_PROMPT":  "0",
		"GIT_ASKPASS_TOKEN":    spec.GitAuthToken,
		"TODOFLOW_CLONE_URL":   spec.RepoCloneURL,
		"TODOFLOW_BASE_BRANCH": spec.BaseBranch,
		"TODOFLOW_BRANCH_NAME": spec.BranchName,
	}

	res, err := p.Exec(ctx, handle, []string{"sh", "-c", cloneScript}, cloneEnv, nil)
	if err != nil || res.ExitCode != 0 {
		_ = p.Destroy(context.Background(), handle)
		return SandboxHandle{}, fmt.Errorf("clone repository in container: exit=%d err=%v stderr=%s", res.ExitCode, err, strings.TrimSpace(res.Stderr))
	}

	lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
	if len(lines) > 0 {
		handle.BaseCommit = strings.TrimSpace(lines[len(lines)-1])
	}
	return handle, nil
}

func (p *DockerSandboxProvider) Exec(
	ctx context.Context,
	handle SandboxHandle,
	cmdArgs []string,
	env map[string]string,
	sink LogSink,
) (ExecResult, error) {
	if len(cmdArgs) == 0 {
		return ExecResult{}, errors.New("empty command")
	}

	workDir := handle.WorkDir
	if strings.TrimSpace(workDir) == "" {
		workDir = "/workspace"
	}

	dockerArgs := []string{"exec", "-i", "-w", workDir}
	for k := range env {
		// Pass variable name only so Docker reads the secret from host cmd.Env without exposing it in argv.
		dockerArgs = append(dockerArgs, "--env", k)
	}
	dockerArgs = append(dockerArgs, handle.ID)
	dockerArgs = append(dockerArgs, cmdArgs...)

	cmd := exec.CommandContext(ctx, "docker", dockerArgs...)
	cmd.Env = gitops.MergeEnv(os.Environ(), env)
	return runStreamingCommand(ctx, cmd, sink)
}

func (p *DockerSandboxProvider) Destroy(ctx context.Context, handle SandboxHandle) error {
	if strings.TrimSpace(handle.ID) == "" {
		return nil
	}
	cmd := exec.CommandContext(ctx, "docker", "rm", "-f", handle.ID)
	out, err := cmd.CombinedOutput()
	if err != nil && !strings.Contains(string(out), "No such container") {
		return fmt.Errorf("docker rm -f %s: %s (%w)", handle.ID, strings.TrimSpace(string(out)), err)
	}
	return nil
}
