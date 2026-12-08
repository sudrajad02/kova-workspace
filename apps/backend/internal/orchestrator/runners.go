package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"todoflow/backend/internal/agentrun"
)

// GetRunner returns the AgentRunner adapter matching runnerType.
func GetRunner(runnerType string) (AgentRunner, error) {
	switch strings.TrimSpace(runnerType) {
	case "mock":
		return &MockRunner{}, nil
	case "opencode":
		return &OpenCodeRunner{}, nil
	case "claude_code":
		return &ClaudeCodeRunner{}, nil
	case "codex":
		return &CodexRunner{}, nil
	case "agy":
		return &AgyRunner{}, nil
	default:
		return nil, fmt.Errorf("unsupported runner type %q", runnerType)
	}
}

func injectLLMEnv(env map[string]string, provider, apiKey string) {
	if strings.TrimSpace(apiKey) == "" {
		return
	}
	switch strings.TrimSpace(provider) {
	case "anthropic":
		env["ANTHROPIC_API_KEY"] = apiKey
	case "openai":
		env["OPENAI_API_KEY"] = apiKey
	case "google":
		env["GEMINI_API_KEY"] = apiKey
		env["GOOGLE_API_KEY"] = apiKey
	}
}

func baseRunnerEnv(in RunnerInput) map[string]string {
	env := map[string]string{}
	if in.MCPEndpoint != "" {
		env["TODOFLOW_MCP_URL"] = in.MCPEndpoint
	}
	if in.MCPRunToken != "" {
		env["TODOFLOW_MCP_TOKEN"] = in.MCPRunToken
	}
	injectLLMEnv(env, in.LLMProvider, in.LLMAPIKey)
	return env
}

// MockRunner simulates an AI coding agent deterministically for tests and local smoke runs.
type MockRunner struct{}

func (r *MockRunner) Name() string { return "mock" }

func (r *MockRunner) BuildEnv(in RunnerInput) map[string]string {
	return baseRunnerEnv(in)
}

func (r *MockRunner) BuildCommand(in RunnerInput) []string {
	key := strings.TrimSpace(in.IssueKey)
	if key == "" {
		key = "ISSUE"
	}
	script := fmt.Sprintf(
		"set -e; echo '[mock-agent] Analyzing %s'; mkdir -p .todoflow-mock; printf '# %s\\n\\nImplemented by TodoFlow MockRunner.\\n' > .todoflow-mock/%s.md; echo '[mock-agent] Verification complete'",
		key, key, key,
	)
	return []string{"sh", "-c", script}
}

// OpenCodeRunner executes the OpenCode CLI non-interactively with inline MCP config.
type OpenCodeRunner struct{}

func (r *OpenCodeRunner) Name() string { return "opencode" }

func (r *OpenCodeRunner) BuildEnv(in RunnerInput) map[string]string {
	env := baseRunnerEnv(in)
	if in.MCPEndpoint != "" {
		cfg := map[string]any{
			"mcp": map[string]any{
				"todoflow": map[string]any{
					"type": "remote",
					"url":  in.MCPEndpoint,
					"headers": map[string]string{
						"Authorization": "Bearer " + in.MCPRunToken,
					},
				},
			},
		}
		if raw, err := json.Marshal(cfg); err == nil {
			env["OPENCODE_CONFIG_CONTENT"] = string(raw)
		}
	}
	return env
}

func (r *OpenCodeRunner) BuildCommand(in RunnerInput) []string {
	cmd := []string{"opencode", "run"}
	if in.Model != "" {
		cmd = append(cmd, "--model", in.Model)
	}
	cmd = append(cmd, in.Prompt)
	return cmd
}

// ClaudeCodeRunner executes Claude Code CLI non-interactively with inline MCP config.
type ClaudeCodeRunner struct{}

func (r *ClaudeCodeRunner) Name() string { return "claude_code" }

func (r *ClaudeCodeRunner) BuildEnv(in RunnerInput) map[string]string {
	return baseRunnerEnv(in)
}

func (r *ClaudeCodeRunner) BuildCommand(in RunnerInput) []string {
	cmd := []string{"claude", "-p", in.Prompt, "--output-format", "stream-json", "--verbose"}
	if in.IsSandboxed {
		cmd = append(cmd, "--dangerously-skip-permissions")
	} else {
		cmd = append(cmd, "--permission-mode", "acceptEdits")
	}
	if in.MCPEndpoint != "" {
		mcpCfg := map[string]any{
			"mcpServers": map[string]any{
				"todoflow": map[string]any{
					"type": "http",
					"url":  in.MCPEndpoint,
					"headers": map[string]string{
						"Authorization": "Bearer " + in.MCPRunToken,
					},
				},
			},
		}
		if raw, err := json.Marshal(mcpCfg); err == nil {
			cmd = append(cmd, "--mcp-config", string(raw))
		}
	}
	if in.Model != "" {
		cmd = append(cmd, "--model", in.Model)
	}
	return cmd
}

// CodexRunner executes Codex CLI non-interactively using bearer_token_env_var for MCP auth.
type CodexRunner struct{}

func (r *CodexRunner) Name() string { return "codex" }

func (r *CodexRunner) BuildEnv(in RunnerInput) map[string]string {
	return baseRunnerEnv(in)
}

func (r *CodexRunner) BuildCommand(in RunnerInput) []string {
	cmd := []string{"codex", "exec", "--ephemeral", "--skip-git-repo-check", "--json"}
	if in.RepoDir != "" {
		cmd = append(cmd, "-C", in.RepoDir)
	}
	if in.IsSandboxed {
		cmd = append(cmd, "--dangerously-bypass-approvals-and-sandbox")
	} else {
		cmd = append(cmd, "--approve-for-me")
	}
	if in.MCPEndpoint != "" {
		cmd = append(cmd,
			"-c", fmt.Sprintf(`mcp_servers.todoflow.url=%q`, in.MCPEndpoint),
			"-c", `mcp_servers.todoflow.bearer_token_env_var="TODOFLOW_MCP_TOKEN"`,
		)
	}
	if in.Model != "" {
		cmd = append(cmd, "-m", in.Model)
	}
	if in.ReasoningEffort != "" {
		cmd = append(cmd, "-c", fmt.Sprintf("model_reasoning_effort=%q", in.ReasoningEffort))
	}
	cmd = append(cmd, in.Prompt)
	return cmd
}

// AgyRunner executes Antigravity CLI (agy) non-interactively in print mode.
type AgyRunner struct{}

func (r *AgyRunner) Name() string { return "agy" }

func (r *AgyRunner) BuildEnv(in RunnerInput) map[string]string {
	return baseRunnerEnv(in)
}

func (r *AgyRunner) BuildCommand(in RunnerInput) []string {
	// Headless print mode cannot interactively prompt for MCP, file edit, or shell
	// permissions, and --mode auto is account-gated. Auto-approve tools like CodexRunner.
	cmd := []string{"agy", "-p", in.Prompt, "--output-format", "stream-json", "--dangerously-skip-permissions"}
	if in.RepoDir != "" {
		cmd = append(cmd, "--add-dir", in.RepoDir)
	}
	resolvedModel, resolvedEffort := agentrun.ResolveAgyModelInvocation(in.Model, in.ReasoningEffort)
	if resolvedModel != "" {
		cmd = append(cmd, "--model", resolvedModel)
	}
	if resolvedEffort != "" {
		cmd = append(cmd, "--effort", resolvedEffort)
	}
	return cmd
}

type agyMCPConfigFile struct {
	MCPServers map[string]agyMCPServerEntry `json:"mcpServers"`
}

type agyMCPServerEntry struct {
	URL       string            `json:"url"`
	ServerURL string            `json:"serverUrl"`
	Headers   map[string]string `json:"headers"`
	Disabled  bool              `json:"disabled"`
}

// Preflight enforces that Antigravity CLI has TodoFlow MCP configured and enabled
// before launching an agent run, since agy does not accept inline --mcp-config flags.
func (r *AgyRunner) Preflight(_ context.Context, in RunnerInput) error {
	endpoint := strings.TrimSpace(in.MCPEndpoint)
	if endpoint == "" {
		endpoint = "http://localhost:8080/mcp"
	}
	addCmd := fmt.Sprintf(`agy mcp add --header "Authorization: Bearer <YOUR_TODOFLOW_API_KEY>" todoflow %s`, endpoint)

	if in.IsSandboxed {
		return fmt.Errorf("agy runner requires an active TodoFlow MCP connection and does not support inline MCP injection in Docker sandbox mode; use local_worktree mode after running: %s", addCmd)
	}

	paths, err := resolveAgyMCPConfigPaths()
	if err != nil {
		return fmt.Errorf("resolve agy MCP config path: %w", err)
	}

	normalizedEndpoint := normalizeMCPURL(endpoint)
	var lastParseErr error
	var disabledMatchName string
	var missingAuthMatchName string

	for _, cfgPath := range paths {
		raw, readErr := os.ReadFile(cfgPath)
		if readErr != nil {
			if errors.Is(readErr, os.ErrNotExist) {
				continue
			}
			lastParseErr = fmt.Errorf("read %s: %w", cfgPath, readErr)
			continue
		}

		var cfg agyMCPConfigFile
		if err := json.Unmarshal(raw, &cfg); err != nil {
			lastParseErr = fmt.Errorf("parse %s: %w", cfgPath, err)
			continue
		}

		for name, srv := range cfg.MCPServers {
			srvURL := strings.TrimSpace(srv.URL)
			if srvURL == "" {
				srvURL = strings.TrimSpace(srv.ServerURL)
			}
			isTodoFlow := strings.EqualFold(strings.TrimSpace(name), "todoflow") ||
				(normalizedEndpoint != "" && normalizeMCPURL(srvURL) == normalizedEndpoint)
			if !isTodoFlow {
				continue
			}

			if srv.Disabled {
				disabledMatchName = name
				continue
			}
			if srvURL == "" {
				continue
			}
			if !hasValidBearerAuthHeader(srv.Headers) {
				missingAuthMatchName = name
				continue
			}
			return nil
		}
	}

	if disabledMatchName != "" {
		return fmt.Errorf("TodoFlow MCP server %q in agy is currently disabled; enable it with: agy mcp enable %s", disabledMatchName, disabledMatchName)
	}
	if missingAuthMatchName != "" {
		return fmt.Errorf("TodoFlow MCP server %q in agy is missing a valid Authorization Bearer token; re-add it with: %s", missingAuthMatchName, addCmd)
	}
	if lastParseErr != nil {
		return fmt.Errorf("failed to inspect agy MCP config (%v); ensure TodoFlow MCP is configured with: %s", lastParseErr, addCmd)
	}
	return fmt.Errorf("agy runner requires TodoFlow MCP to be connected first (~/.gemini/config/mcp_config.json). Run: %s", addCmd)
}

func resolveAgyMCPConfigPaths() ([]string, error) {
	if override := strings.TrimSpace(os.Getenv("AGY_MCP_CONFIG_PATH")); override != "" {
		return []string{override}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return []string{
		filepath.Join(home, ".gemini", "config", "mcp_config.json"),
		filepath.Join(home, ".gemini", "antigravity", "mcp_config.json"),
	}, nil
}

func normalizeMCPURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func hasValidBearerAuthHeader(headers map[string]string) bool {
	for k, v := range headers {
		if !strings.EqualFold(strings.TrimSpace(k), "authorization") {
			continue
		}
		val := strings.TrimSpace(v)
		if len(val) <= len("bearer ") || !strings.EqualFold(val[:len("bearer ")], "bearer ") {
			continue
		}
		token := strings.TrimSpace(val[len("bearer "):])
		if token == "" || strings.Contains(token, "<YOUR_TODOFLOW_API_KEY>") {
			continue
		}
		return true
	}
	return false
}
