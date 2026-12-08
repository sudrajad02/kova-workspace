package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"todoflow/backend/internal/issue"
	"todoflow/backend/internal/platform/db/sqlcgen"
)

func TestAgyRunnerPreflight(t *testing.T) {
	ctx := context.Background()
	runner := &AgyRunner{}

	t.Run("fails when config file is missing", func(t *testing.T) {
		missingPath := filepath.Join(t.TempDir(), "mcp_config.json")
		t.Setenv("AGY_MCP_CONFIG_PATH", missingPath)

		err := runner.Preflight(ctx, RunnerInput{
			MCPEndpoint: "http://localhost:8080/mcp",
		})
		if err == nil || !strings.Contains(err.Error(), "agy mcp add") {
			t.Fatalf("expected missing MCP config error with agy mcp add hint, got: %v", err)
		}
	})

	t.Run("fails when todoflow server is disabled", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "mcp_config.json")
		content := `{
			"mcpServers": {
				"todoflow": {
					"url": "http://localhost:8080/mcp",
					"headers": { "Authorization": "Bearer tf_live_abc123" },
					"disabled": true
				}
			}
		}`
		if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("AGY_MCP_CONFIG_PATH", cfgPath)

		err := runner.Preflight(ctx, RunnerInput{
			MCPEndpoint: "http://localhost:8080/mcp",
		})
		if err == nil || !strings.Contains(err.Error(), "agy mcp enable todoflow") {
			t.Fatalf("expected disabled MCP server error, got: %v", err)
		}
	})

	t.Run("fails when authorization header is missing or placeholder", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "mcp_config.json")
		content := `{
			"mcpServers": {
				"todoflow": {
					"url": "http://localhost:8080/mcp",
					"headers": { "Authorization": "Bearer <YOUR_TODOFLOW_API_KEY>" }
				}
			}
		}`
		if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("AGY_MCP_CONFIG_PATH", cfgPath)

		err := runner.Preflight(ctx, RunnerInput{
			MCPEndpoint: "http://localhost:8080/mcp",
		})
		if err == nil || !strings.Contains(err.Error(), "Authorization Bearer token") {
			t.Fatalf("expected missing auth token error, got: %v", err)
		}
	})

	t.Run("fails in docker sandbox mode", func(t *testing.T) {
		err := runner.Preflight(ctx, RunnerInput{
			MCPEndpoint: "http://host.docker.internal:8080/mcp",
			IsSandboxed: true,
		})
		if err == nil || !strings.Contains(err.Error(), "Docker sandbox mode") {
			t.Fatalf("expected sandbox mode error, got: %v", err)
		}
	})

	t.Run("passes when enabled todoflow server with bearer token exists", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "mcp_config.json")
		content := `{
			"mcpServers": {
				"todoflow": {
					"url": "http://localhost:8080/mcp",
					"headers": { "Authorization": "Bearer tf_live_valid_token" }
				}
			}
		}`
		if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("AGY_MCP_CONFIG_PATH", cfgPath)

		if err := runner.Preflight(ctx, RunnerInput{
			MCPEndpoint: "http://localhost:8080/mcp",
		}); err != nil {
			t.Fatalf("expected preflight to pass, got: %v", err)
		}
	})

	t.Run("passes when custom server name matches MCP endpoint URL", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "mcp_config.json")
		content := `{
			"mcpServers": {
				"my-local-tf": {
					"serverUrl": "http://localhost:8080/mcp/",
					"headers": { "authorization": "Bearer tf_live_custom_token" }
				}
			}
		}`
		if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("AGY_MCP_CONFIG_PATH", cfgPath)

		if err := runner.Preflight(ctx, RunnerInput{
			MCPEndpoint: "http://localhost:8080/mcp",
		}); err != nil {
			t.Fatalf("expected preflight to pass on endpoint match, got: %v", err)
		}
	})
}

func TestBuildAgentPromptEnforcesMCPWorkflow(t *testing.T) {
	proj := sqlcgen.Project{
		Key:           "TF",
		Name:          "TodoFlow",
		DefaultBranch: "main",
	}
	detail := issue.IssueDetailDTO{
		Issue: issue.IssueDTO{
			IssueKey: "TF-42",
			Title:    "Centralize MCP workflow",
			Priority: "high",
		},
	}

	for _, mode := range []string{"new_branch", "active_branch"} {
		prompt := BuildAgentPrompt(proj, detail, "todoflow/tf-42", "main", mode)
		if !strings.Contains(prompt, "ALWAYS post a concise implementation & verification summary with `add_issue_comment`") {
			t.Fatalf("mode %s: expected mandatory add_issue_comment rule in prompt:\n%s", mode, prompt)
		}
		if !strings.Contains(prompt, "`get_issue`") || !strings.Contains(prompt, "`update_issue`") {
			t.Fatalf("mode %s: expected get_issue and update_issue references in prompt:\n%s", mode, prompt)
		}
	}
}

func TestAgyRunnerBuildCommandUsesSkipPermissions(t *testing.T) {
	runner := &AgyRunner{}
	cmd := runner.BuildCommand(RunnerInput{
		Prompt:      "solve TF-1",
		RepoDir:     "/tmp/repo",
		IsSandboxed: false,
	})
	joined := strings.Join(cmd, " ")
	if !strings.Contains(joined, "--dangerously-skip-permissions") {
		t.Fatalf("expected --dangerously-skip-permissions in agy command, got: %v", cmd)
	}
	if strings.Contains(joined, "--mode auto") {
		t.Fatalf("did not expect --mode auto in agy command, got: %v", cmd)
	}
}
