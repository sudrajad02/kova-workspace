package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"todoflow/backend/internal/agentrun"
	"todoflow/backend/internal/apikey"
	"todoflow/backend/internal/issue"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/platform/db/sqlcgen"
	"todoflow/backend/internal/project"
)

type ctxKeyPrincipal struct{}

type Handler struct {
	store       *db.Store
	apiKeys     *apikey.Service
	projects    *project.Service
	issues      *issue.Service
	agentRuns   *agentrun.Service
	schemaCache *mcp.SchemaCache
	httpHandler http.Handler
}

func NewHandler(
	store *db.Store,
	apiKeys *apikey.Service,
	projects *project.Service,
	issues *issue.Service,
	agentRuns *agentrun.Service,
) *Handler {
	h := &Handler{
		store:       store,
		apiKeys:     apiKeys,
		projects:    projects,
		issues:      issues,
		agentRuns:   agentRuns,
		schemaCache: mcp.NewSchemaCache(),
	}

	h.httpHandler = mcp.NewStreamableHTTPHandler(
		func(req *http.Request) *mcp.Server {
			principal, ok := req.Context().Value(ctxKeyPrincipal{}).(*apikey.AuthPrincipal)
			if !ok || principal == nil {
				return nil
			}
			return h.newScopedServer(principal)
		},
		&mcp.StreamableHTTPOptions{
			Stateless:    true,
			JSONResponse: true,
			Logger:       slog.Default(),
		},
	)

	return h
}

// ServeHTTP authenticates the Bearer token (tf_live_... or tfr_...) and delegates to the Streamable HTTP MCP handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rawAuth := strings.TrimSpace(r.Header.Get("Authorization"))
	if rawAuth == "" || !strings.HasPrefix(strings.ToLower(rawAuth), "bearer ") {
		writeUnauthorized(w, "missing Bearer token (expected tf_live_... API key or tfr_... run token)")
		return
	}
	rawToken := strings.TrimSpace(rawAuth[len("bearer "):])

	principal, err := h.apiKeys.AuthenticateMCPToken(r.Context(), rawToken)
	if err != nil {
		writeUnauthorized(w, err.Error())
		return
	}

	ctx := context.WithValue(r.Context(), ctxKeyPrincipal{}, principal)
	h.httpHandler.ServeHTTP(w, r.WithContext(ctx))
}

func writeUnauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("WWW-Authenticate", `Bearer realm="todoflow-mcp"`)
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": false,
		"message": msg,
	})
}

func (h *Handler) newScopedServer(p *apikey.AuthPrincipal) *mcp.Server {
	s := mcp.NewServer(
		&mcp.Implementation{
			Name:    "todoflow-mcp",
			Version: "2.0.0",
		},
		&mcp.ServerOptions{
			Instructions: "TodoFlow AI-Native Issue & Agent Workspace MCP Server. Use tools to inspect projects, read/update issues, write agent comments, attach PRs, or dispatch sandbox agent runs.",
			SchemaCache:  h.schemaCache,
		},
	)

	h.registerTools(s, p)
	h.registerResources(s, p)
	return s
}

var mcpSchemaOpts = &jsonschema.ForOptions{
	TypeSchemas: map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[uuid.UUID]():  {Type: "string", Format: "uuid"},
		reflect.TypeFor[*uuid.UUID](): {Types: []string{"string", "null"}, Format: "uuid"},
	},
}

func addTypedTool[In, Out any](s *mcp.Server, tool *mcp.Tool, handler mcp.ToolHandlerFor[In, Out]) {
	if tool.InputSchema == nil {
		if inSchema, err := jsonschema.For[In](mcpSchemaOpts); err == nil {
			tool.InputSchema = inSchema
		}
	}
	if tool.OutputSchema == nil {
		if outSchema, err := jsonschema.For[Out](mcpSchemaOpts); err == nil {
			tool.OutputSchema = outSchema
		}
	}
	mcp.AddTool(s, tool, handler)
}

func (h *Handler) registerTools(s *mcp.Server, p *apikey.AuthPrincipal) {
	type emptyIn struct{}
	type projectsOut struct {
		Projects []project.ProjectDTO `json:"projects"`
	}
	addTypedTool(s, &mcp.Tool{
		Name:        "list_projects",
		Description: "List all projects and linked GitHub repositories in the authenticated workspace.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, projectsOut, error) {
		if err := requireScope(p, "issues:read"); err != nil {
			return nil, projectsOut{}, err
		}
		items, err := h.projects.List(ctx, p.WorkspaceID)
		if err != nil {
			return nil, projectsOut{}, err
		}
		return nil, projectsOut{Projects: items}, nil
	})

	type listIssuesIn struct {
		ProjectID  string `json:"project_id,omitempty" jsonschema:"UUID of the project"`
		ProjectKey string `json:"project_key,omitempty" jsonschema:"Short project key such as TF"`
		Status     string `json:"status,omitempty" jsonschema:"Filter by status: backlog, todo, in_progress, in_review, done"`
		Priority   string `json:"priority,omitempty" jsonschema:"Filter by priority: low, medium, high, urgent"`
		Search     string `json:"search,omitempty" jsonschema:"Text query matching issue key or title"`
	}
	type issuesOut struct {
		Issues []issue.IssueDTO `json:"issues"`
	}
	addTypedTool(s, &mcp.Tool{
		Name:        "list_issues",
		Description: "List issues for a project with optional status, priority, and text search filters.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listIssuesIn) (*mcp.CallToolResult, issuesOut, error) {
		if err := requireScope(p, "issues:read"); err != nil {
			return nil, issuesOut{}, err
		}
		projID, err := h.resolveProjectID(ctx, p.WorkspaceID, in.ProjectID, in.ProjectKey)
		if err != nil {
			return nil, issuesOut{}, err
		}
		items, err := h.issues.ListByProject(ctx, p.WorkspaceID, projID, issue.ListFilter{
			Status:   in.Status,
			Priority: in.Priority,
			Search:   in.Search,
		})
		if err != nil {
			return nil, issuesOut{}, err
		}
		return nil, issuesOut{Issues: items}, nil
	})

	type getIssueIn struct {
		IssueID  string `json:"issue_id,omitempty" jsonschema:"Issue UUID"`
		IssueKey string `json:"issue_key,omitempty" jsonschema:"Human-readable issue key such as TF-1"`
	}
	addTypedTool(s, &mcp.Tool{
		Name:        "get_issue",
		Description: "Get full details of an issue including Markdown description, acceptance criteria, sub-issues, comments, and agent runs.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getIssueIn) (*mcp.CallToolResult, issue.IssueDetailDTO, error) {
		if err := requireScope(p, "issues:read"); err != nil {
			return nil, issue.IssueDetailDTO{}, err
		}
		detail, err := h.resolveIssueDetail(ctx, p, in.IssueID, in.IssueKey)
		if err != nil {
			return nil, issue.IssueDetailDTO{}, err
		}
		return nil, detail, nil
	})

	type createIssueIn struct {
		ProjectID          string                      `json:"project_id,omitempty" jsonschema:"Project UUID"`
		ProjectKey         string                      `json:"project_key,omitempty" jsonschema:"Project key such as TF"`
		Title              string                      `json:"title" jsonschema:"Issue title"`
		Description        string                      `json:"description,omitempty" jsonschema:"Markdown specification for the issue"`
		AcceptanceCriteria []issue.AcceptanceCriterion `json:"acceptance_criteria,omitempty" jsonschema:"Checklist items defining done"`
		Status             string                      `json:"status,omitempty" jsonschema:"backlog, todo, in_progress, in_review, or done"`
		Priority           string                      `json:"priority,omitempty" jsonschema:"low, medium, high, or urgent"`
		Labels             []string                    `json:"labels,omitempty" jsonschema:"Issue labels"`
		ParentIssueID      string                      `json:"parent_issue_id,omitempty" jsonschema:"Optional parent issue UUID for creating sub-issues"`
	}
	addTypedTool(s, &mcp.Tool{
		Name:        "create_issue",
		Description: "Create a new issue or sub-issue in a project.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createIssueIn) (*mcp.CallToolResult, issue.IssueDTO, error) {
		if err := requireScope(p, "issues:write"); err != nil {
			return nil, issue.IssueDTO{}, err
		}
		if p.Kind == "run_token" {
			return nil, issue.IssueDTO{}, errors.New("sandbox run tokens cannot create top-level issues outside their assigned run")
		}
		projID, err := h.resolveProjectID(ctx, p.WorkspaceID, in.ProjectID, in.ProjectKey)
		if err != nil {
			return nil, issue.IssueDTO{}, err
		}
		var parentID *uuid.UUID
		if strings.TrimSpace(in.ParentIssueID) != "" {
			parsed, err := uuid.Parse(strings.TrimSpace(in.ParentIssueID))
			if err != nil {
				return nil, issue.IssueDTO{}, fmt.Errorf("invalid parent_issue_id: %w", err)
			}
			parentID = &parsed
		}
		var createdBy *uuid.UUID
		if p.UserID != uuid.Nil {
			createdBy = &p.UserID
		}
		created, err := h.issues.Create(ctx, p.WorkspaceID, projID, createdBy, issue.CreateIssueRequest{
			Title:              in.Title,
			Description:        in.Description,
			AcceptanceCriteria: in.AcceptanceCriteria,
			Status:             in.Status,
			Priority:           in.Priority,
			Labels:             in.Labels,
			ParentIssueID:      parentID,
		})
		if err != nil {
			return nil, issue.IssueDTO{}, err
		}
		return nil, created, nil
	})

	type updateIssueIn struct {
		IssueID            string                       `json:"issue_id,omitempty" jsonschema:"Issue UUID"`
		IssueKey           string                       `json:"issue_key,omitempty" jsonschema:"Issue key such as TF-1"`
		Title              *string                      `json:"title,omitempty" jsonschema:"Updated title"`
		Description        *string                      `json:"description,omitempty" jsonschema:"Updated Markdown description"`
		AcceptanceCriteria *[]issue.AcceptanceCriterion `json:"acceptance_criteria,omitempty" jsonschema:"Updated acceptance criteria"`
		Status             *string                      `json:"status,omitempty" jsonschema:"backlog, todo, in_progress, in_review, done"`
		Priority           *string                      `json:"priority,omitempty" jsonschema:"low, medium, high, urgent"`
		Labels             *[]string                    `json:"labels,omitempty" jsonschema:"Updated labels"`
	}
	addTypedTool(s, &mcp.Tool{
		Name:        "update_issue",
		Description: "Update an issue's status, priority, specification, acceptance criteria, or labels.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateIssueIn) (*mcp.CallToolResult, issue.IssueDTO, error) {
		if err := requireScope(p, "issues:write"); err != nil {
			return nil, issue.IssueDTO{}, err
		}
		issID, err := h.resolveAuthorizedIssueID(ctx, p, in.IssueID, in.IssueKey)
		if err != nil {
			return nil, issue.IssueDTO{}, err
		}
		updated, err := h.issues.Update(ctx, p.WorkspaceID, issID, issue.UpdateIssueRequest{
			Title:              in.Title,
			Description:        in.Description,
			AcceptanceCriteria: in.AcceptanceCriteria,
			Status:             in.Status,
			Priority:           in.Priority,
			Labels:             in.Labels,
		})
		if err != nil {
			return nil, issue.IssueDTO{}, err
		}
		return nil, updated, nil
	})

	type addCommentIn struct {
		IssueID  string `json:"issue_id,omitempty" jsonschema:"Issue UUID"`
		IssueKey string `json:"issue_key,omitempty" jsonschema:"Issue key such as TF-1"`
		Body     string `json:"body" jsonschema:"Markdown comment body"`
	}
	addTypedTool(s, &mcp.Tool{
		Name:        "add_issue_comment",
		Description: "Post an AI agent progress update, summary, or clarification request as a comment on an issue.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in addCommentIn) (*mcp.CallToolResult, issue.CommentDTO, error) {
		if err := requireScope(p, "issues:write"); err != nil {
			return nil, issue.CommentDTO{}, err
		}
		issID, err := h.resolveAuthorizedIssueID(ctx, p, in.IssueID, in.IssueKey)
		if err != nil {
			return nil, issue.CommentDTO{}, err
		}
		var runID *uuid.UUID
		if p.RunID != uuid.Nil {
			runID = &p.RunID
		}
		comment, err := h.issues.AddComment(ctx, p.WorkspaceID, issID, "agent", nil, runID, in.Body)
		if err != nil {
			return nil, issue.CommentDTO{}, err
		}
		return nil, comment, nil
	})

	type attachPRIn struct {
		IssueID    string `json:"issue_id,omitempty" jsonschema:"Issue UUID"`
		IssueKey   string `json:"issue_key,omitempty" jsonschema:"Issue key such as TF-1"`
		BranchName string `json:"branch_name" jsonschema:"Git branch name created for the fix"`
		PrURL      string `json:"pr_url" jsonschema:"GitHub Pull Request URL"`
		PrNumber   *int32 `json:"pr_number,omitempty" jsonschema:"GitHub Pull Request number"`
	}
	addTypedTool(s, &mcp.Tool{
		Name:        "attach_pr",
		Description: "Attach a Git branch and Pull Request URL to an issue and transition its status to in_review.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in attachPRIn) (*mcp.CallToolResult, issue.IssueDTO, error) {
		if err := requireScope(p, "issues:write"); err != nil {
			return nil, issue.IssueDTO{}, err
		}
		issID, err := h.resolveAuthorizedIssueID(ctx, p, in.IssueID, in.IssueKey)
		if err != nil {
			return nil, issue.IssueDTO{}, err
		}
		inReview := "in_review"
		updated, err := h.issues.Update(ctx, p.WorkspaceID, issID, issue.UpdateIssueRequest{
			Status:     &inReview,
			BranchName: &in.BranchName,
			PrURL:      &in.PrURL,
			PrNumber:   in.PrNumber,
		})
		if err != nil {
			return nil, issue.IssueDTO{}, err
		}
		return nil, updated, nil
	})

	type triggerRunIn struct {
		IssueID         string  `json:"issue_id,omitempty" jsonschema:"Issue UUID"`
		IssueKey        string  `json:"issue_key,omitempty" jsonschema:"Issue key such as TF-1"`
		RunnerType      string  `json:"runner_type,omitempty" jsonschema:"Optional override: opencode, claude_code, codex, agy, or mock"`
		ExecutionMode   string  `json:"execution_mode,omitempty" jsonschema:"Optional override: local_worktree or github_docker"`
		BranchMode      string  `json:"branch_mode,omitempty" jsonschema:"Optional override for local runs: new_branch or active_branch"`
		Model           *string `json:"model,omitempty" jsonschema:"Optional LLM model ID override (e.g. gpt-6.2-sol, gemini-4-hydrogen)"`
		ReasoningEffort *string `json:"reasoning_effort,omitempty" jsonschema:"Optional reasoning effort: low, medium, high, xhigh, max, or ultra"`
	}
	addTypedTool(s, &mcp.Tool{
		Name:        "trigger_agent_run",
		Description: "Dispatch an agent run (local_worktree or github_docker sandbox) to solve an issue.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in triggerRunIn) (*mcp.CallToolResult, agentrun.AgentRunDTO, error) {
		if p.Kind == "run_token" {
			return nil, agentrun.AgentRunDTO{}, errors.New("nested agent runs cannot be triggered from inside a sandbox run")
		}
		if err := requireScope(p, "agents:run"); err != nil {
			return nil, agentrun.AgentRunDTO{}, err
		}
		issID, err := h.resolveAuthorizedIssueID(ctx, p, in.IssueID, in.IssueKey)
		if err != nil {
			return nil, agentrun.AgentRunDTO{}, err
		}
		var triggeredBy *uuid.UUID
		if p.UserID != uuid.Nil {
			triggeredBy = &p.UserID
		}
		run, err := h.agentRuns.TriggerWithOptions(ctx, p.WorkspaceID, issID, triggeredBy, in.RunnerType, in.ExecutionMode, in.BranchMode, in.Model, in.ReasoningEffort)
		if err != nil {
			return nil, agentrun.AgentRunDTO{}, err
		}
		return nil, run, nil
	})

	type getRunIn struct {
		RunID string `json:"run_id" jsonschema:"Agent Run UUID"`
	}
	addTypedTool(s, &mcp.Tool{
		Name:        "get_agent_run",
		Description: "Get current status, PR URL, summary, and event logs of an agent run.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getRunIn) (*mcp.CallToolResult, agentrun.AgentRunDetailDTO, error) {
		if err := requireScope(p, "issues:read"); err != nil {
			return nil, agentrun.AgentRunDetailDTO{}, err
		}
		runID, err := uuid.Parse(strings.TrimSpace(in.RunID))
		if err != nil {
			return nil, agentrun.AgentRunDetailDTO{}, fmt.Errorf("invalid run_id: %w", err)
		}
		detail, err := h.agentRuns.GetDetail(ctx, p.WorkspaceID, runID)
		if err != nil {
			return nil, agentrun.AgentRunDetailDTO{}, err
		}
		return nil, detail, nil
	})
}

func (h *Handler) registerResources(s *mcp.Server, p *apikey.AuthPrincipal) {
	s.AddResourceTemplate(&mcp.ResourceTemplate{
		Name:        "project_context",
		Title:       "TodoFlow Project Context",
		Description: "GitHub repository metadata and agent_instructions for a TodoFlow project.",
		MIMEType:    "text/markdown",
		URITemplate: "todoflow://projects/{id}/context",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		if err := requireScope(p, "issues:read"); err != nil {
			return nil, err
		}
		uri := req.Params.URI
		trimmed := strings.TrimPrefix(uri, "todoflow://projects/")
		idPart := strings.TrimSuffix(trimmed, "/context")
		projID, err := uuid.Parse(idPart)
		if err != nil {
			return nil, mcp.ResourceNotFoundError(uri)
		}
		proj, err := h.projects.Get(ctx, p.WorkspaceID, projID)
		if err != nil {
			return nil, mcp.ResourceNotFoundError(uri)
		}
		md := fmt.Sprintf(
			"# Project: %s (%s)\n\n- **Repository:** `%s/%s`\n- **Default Branch:** `%s`\n- **Default Runner:** `%s`\n\n## Description\n%s\n\n## Agent Instructions\n%s\n",
			proj.Name, proj.Key, proj.RepoOwner, proj.RepoName, proj.DefaultBranch, proj.DefaultRunner,
			fallbackText(proj.Description, "_No description provided._"),
			fallbackText(proj.AgentInstructions, "_No extra instructions._"),
		)
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      uri,
				MIMEType: "text/markdown",
				Text:     md,
			}},
		}, nil
	})

	s.AddResourceTemplate(&mcp.ResourceTemplate{
		Name:        "issue_context",
		Title:       "TodoFlow Issue Specification",
		Description: "Full Markdown specification, acceptance criteria, and comments for a TodoFlow issue.",
		MIMEType:    "text/markdown",
		URITemplate: "todoflow://issues/{issue_key}",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		if err := requireScope(p, "issues:read"); err != nil {
			return nil, err
		}
		uri := req.Params.URI
		issueKey := strings.TrimPrefix(uri, "todoflow://issues/")
		detail, err := h.issues.GetDetailByKey(ctx, p.WorkspaceID, issueKey)
		if err != nil {
			return nil, mcp.ResourceNotFoundError(uri)
		}
		if p.Kind == "run_token" && detail.Issue.ID != p.RunIssueID {
			return nil, errors.New("run token cannot read issues outside its assigned issue")
		}

		var b strings.Builder
		fmt.Fprintf(&b, "# %s: %s\n\n", detail.Issue.IssueKey, detail.Issue.Title)
		fmt.Fprintf(&b, "- **Status:** `%s`\n- **Priority:** `%s`\n", detail.Issue.Status, detail.Issue.Priority)
		if detail.Issue.BranchName != "" {
			fmt.Fprintf(&b, "- **Branch:** `%s`\n", detail.Issue.BranchName)
		}
		if detail.Issue.PrURL != "" {
			fmt.Fprintf(&b, "- **Pull Request:** %s\n", detail.Issue.PrURL)
		}
		fmt.Fprintf(&b, "\n## Description\n%s\n", fallbackText(detail.Issue.Description, "_No description._"))
		if len(detail.Issue.AcceptanceCriteria) > 0 {
			b.WriteString("\n## Acceptance Criteria\n")
			for _, ac := range detail.Issue.AcceptanceCriteria {
				box := "[ ]"
				if ac.Completed {
					box = "[x]"
				}
				fmt.Fprintf(&b, "- %s %s\n", box, ac.Text)
			}
		}
		if len(detail.Comments) > 0 {
			b.WriteString("\n## Comments\n")
			for _, c := range detail.Comments {
				fmt.Fprintf(&b, "- **%s (%s)**: %s\n", c.AuthorName, c.AuthorType, c.Body)
			}
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      uri,
				MIMEType: "text/markdown",
				Text:     b.String(),
			}},
		}, nil
	})
}

func (h *Handler) resolveProjectID(ctx context.Context, workspaceID uuid.UUID, rawID, rawKey string) (uuid.UUID, error) {
	if strings.TrimSpace(rawID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			return uuid.Nil, fmt.Errorf("invalid project_id: %w", err)
		}
		return id, nil
	}
	if strings.TrimSpace(rawKey) != "" {
		proj, err := h.store.Queries.GetProjectByKey(ctx, sqlcgen.GetProjectByKeyParams{
			WorkspaceID: workspaceID,
			Key:         strings.ToUpper(strings.TrimSpace(rawKey)),
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return uuid.Nil, fmt.Errorf("project with key %q not found", rawKey)
			}
			return uuid.Nil, err
		}
		return proj.ID, nil
	}
	return uuid.Nil, errors.New("either project_id or project_key is required")
}

func (h *Handler) resolveAuthorizedIssueID(ctx context.Context, p *apikey.AuthPrincipal, rawID, rawKey string) (uuid.UUID, error) {
	var id uuid.UUID
	if strings.TrimSpace(rawID) != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			return uuid.Nil, fmt.Errorf("invalid issue_id: %w", err)
		}
		id = parsed
	} else if strings.TrimSpace(rawKey) != "" {
		iss, err := h.store.Queries.GetIssueByKey(ctx, sqlcgen.GetIssueByKeyParams{
			WorkspaceID: p.WorkspaceID,
			IssueKey:    strings.ToUpper(strings.TrimSpace(rawKey)),
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return uuid.Nil, fmt.Errorf("issue with key %q not found", rawKey)
			}
			return uuid.Nil, err
		}
		id = iss.ID
	} else {
		return uuid.Nil, errors.New("either issue_id or issue_key is required")
	}

	if p.Kind == "run_token" && id != p.RunIssueID {
		return uuid.Nil, errors.New("run token is strictly scoped to its assigned issue")
	}
	return id, nil
}

func (h *Handler) resolveIssueDetail(ctx context.Context, p *apikey.AuthPrincipal, rawID, rawKey string) (issue.IssueDetailDTO, error) {
	id, err := h.resolveAuthorizedIssueID(ctx, p, rawID, rawKey)
	if err != nil {
		return issue.IssueDetailDTO{}, err
	}
	return h.issues.GetDetail(ctx, p.WorkspaceID, id)
}

func requireScope(p *apikey.AuthPrincipal, scope string) error {
	if !p.HasScope(scope) {
		return fmt.Errorf("token missing required scope %q", scope)
	}
	return nil
}

func fallbackText(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
