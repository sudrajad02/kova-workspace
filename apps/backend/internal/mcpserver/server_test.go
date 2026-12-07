package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/joho/godotenv"

	"todoflow/backend/internal/agentrun"
	"todoflow/backend/internal/apikey"
	"todoflow/backend/internal/auth"
	"todoflow/backend/internal/issue"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/project"
)

func setupTestDB(t *testing.T) (*db.Store, func()) {
	t.Helper()
	_ = godotenv.Load("../../../../.env")
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not configured; skipping MCP integration test")
	}

	ctx := context.Background()
	store, err := db.Connect(ctx, dbURL)
	if err != nil {
		t.Skipf("postgres unavailable (%v); skipping MCP integration test", err)
	}
	if err := db.RunMigrations(dbURL); err != nil {
		store.Close()
		t.Fatalf("migrations failed: %v", err)
	}
	return store, store.Close
}

func doMCPCall(t *testing.T, handler http.Handler, bearer string, payload any) (int, map[string]any) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestMCPStreamableHTTPEndToEnd(t *testing.T) {
	store, cleanup := setupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	tokenMgr := auth.NewTokenManager("test-secret-key-at-least-32-bytes-long!!", 15*time.Minute, 24*time.Hour)
	authSvc := auth.NewService(store, tokenMgr)
	apiKeySvc := apikey.NewService(store, tokenMgr)
	projSvc := project.NewService(store)
	issueSvc := issue.NewService(store)
	runSvc := agentrun.NewService(store, nil)

	mcpHandler := NewHandler(store, apiKeySvc, projSvc, issueSvc, runSvc)

	// 1. Unauthenticated request must return 401
	code, _ := doMCPCall(t, mcpHandler, "", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/list",
	})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", code)
	}

	// 2. Register test user, create project, and generate API Key
	email := "mcptest-" + time.Now().UTC().Format("20060102150405.000000") + "@example.com"
	reg, err := authSvc.Register(ctx, auth.RegisterRequest{
		FullName: "MCP Tester",
		Email:    email,
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	wsID := reg.DefaultWorkspace.ID

	proj, err := projSvc.Create(ctx, wsID, project.CreateProjectRequest{
		Key:               "MCP",
		Name:              "MCP Test Repo",
		RepoOwner:         "todoflow",
		RepoName:          "demo",
		AgentInstructions: "Always write unit tests.",
	})
	if err != nil {
		t.Fatalf("create project failed: %v", err)
	}

	keyRes, err := apiKeySvc.Create(ctx, wsID, reg.User.ID, apikey.CreateAPIKeyRequest{
		Name: "Cursor Test",
	})
	if err != nil {
		t.Fatalf("create api key failed: %v", err)
	}

	// 3. MCP initialize & tools/list
	code, initResp := doMCPCall(t, mcpHandler, keyRes.PlaintextKey, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "test-client", "version": "1.0.0"},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("initialize failed: status=%d body=%v", code, initResp)
	}

	code, listToolsResp := doMCPCall(t, mcpHandler, keyRes.PlaintextKey, map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
	})
	if code != http.StatusOK {
		t.Fatalf("tools/list failed: status=%d body=%v", code, listToolsResp)
	}
	resultMap, _ := listToolsResp["result"].(map[string]any)
	toolsSlice, _ := resultMap["tools"].([]any)
	if len(toolsSlice) < 9 {
		t.Fatalf("expected at least 9 MCP tools, got %d", len(toolsSlice))
	}

	// 4. Create an issue via MCP tool call
	code, createResp := doMCPCall(t, mcpHandler, keyRes.PlaintextKey, map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "create_issue",
			"arguments": map[string]any{
				"project_key": "MCP",
				"title":       "Implement OAuth callback",
				"description": "Handle GitHub App installation callback",
				"priority":    "high",
			},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("create_issue failed: status=%d body=%v", code, createResp)
	}
	createResult, _ := createResp["result"].(map[string]any)
	structured, _ := createResult["structuredContent"].(map[string]any)
	if structured["issue_key"] != "MCP-1" {
		t.Fatalf("expected MCP-1, got %v (full=%v)", structured["issue_key"], createResp)
	}

	// 5. Attach PR via MCP tool call -> must move status to in_review
	code, attachResp := doMCPCall(t, mcpHandler, keyRes.PlaintextKey, map[string]any{
		"jsonrpc": "2.0",
		"id":      4,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "attach_pr",
			"arguments": map[string]any{
				"issue_key":   "MCP-1",
				"branch_name": "todoflow/mcp-1-oauth",
				"pr_url":      "https://github.com/todoflow/demo/pull/42",
				"pr_number":   42,
			},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("attach_pr failed: status=%d body=%v", code, attachResp)
	}
	attachResult, _ := attachResp["result"].(map[string]any)
	attachStructured, _ := attachResult["structuredContent"].(map[string]any)
	if attachStructured["status"] != "in_review" {
		t.Fatalf("expected status in_review after attach_pr, got %v", attachStructured["status"])
	}

	// 6. Read MCP resource todoflow://projects/{id}/context
	code, resResp := doMCPCall(t, mcpHandler, keyRes.PlaintextKey, map[string]any{
		"jsonrpc": "2.0",
		"id":      5,
		"method":  "resources/read",
		"params": map[string]any{
			"uri": "todoflow://projects/" + proj.ID.String() + "/context",
		},
	})
	if code != http.StatusOK {
		t.Fatalf("resources/read failed: status=%d body=%v", code, resResp)
	}
	if _, ok := resResp["error"]; ok {
		t.Fatalf("unexpected error reading resource: %v", resResp["error"])
	}
}
