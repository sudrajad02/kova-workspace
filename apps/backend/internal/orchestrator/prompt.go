package orchestrator

import (
	"fmt"
	"strings"

	"todoflow/backend/internal/issue"
	"todoflow/backend/internal/platform/db/sqlcgen"
)

// BuildAgentPrompt renders a complete, self-contained task prompt for a coding agent runner.
func BuildAgentPrompt(proj sqlcgen.Project, detail issue.IssueDetailDTO, branchName, baseBranch, branchMode string) string {
	var b strings.Builder

	effectiveBase := fallbackBranch(baseBranch)
	if strings.TrimSpace(baseBranch) == "" {
		effectiveBase = fallbackBranch(proj.DefaultBranch)
	}

	fmt.Fprintf(&b, "You are working on TodoFlow issue %s: %s\n\n", detail.Issue.IssueKey, detail.Issue.Title)
	fmt.Fprintf(&b, "Project: %s (%s)\n", proj.Name, proj.Key)
	if proj.RepoOwner != "" && proj.RepoName != "" {
		fmt.Fprintf(&b, "Repository: %s/%s\n", proj.RepoOwner, proj.RepoName)
	}
	if branchMode == "active_branch" {
		fmt.Fprintf(&b, "Active Working Branch (in-place): %s\n", branchName)
	} else {
		fmt.Fprintf(&b, "Active Working Branch: %s (base: %s)\n", branchName, effectiveBase)
	}
	fmt.Fprintf(&b, "Priority: %s\n\n", detail.Issue.Priority)

	if strings.TrimSpace(proj.AgentInstructions) != "" {
		fmt.Fprintf(&b, "## Project Agent Instructions\n%s\n\n", strings.TrimSpace(proj.AgentInstructions))
	}

	fmt.Fprintf(&b, "## Issue Specification\n")
	if strings.TrimSpace(detail.Issue.Description) != "" {
		fmt.Fprintf(&b, "%s\n\n", strings.TrimSpace(detail.Issue.Description))
	} else {
		b.WriteString("No additional description provided.\n\n")
	}

	if len(detail.Issue.AcceptanceCriteria) > 0 {
		b.WriteString("## Acceptance Criteria\n")
		for _, ac := range detail.Issue.AcceptanceCriteria {
			mark := "[ ]"
			if ac.Completed {
				mark = "[x]"
			}
			fmt.Fprintf(&b, "- %s %s\n", mark, ac.Text)
		}
		b.WriteString("\n")
	}

	if len(detail.Comments) > 0 {
		b.WriteString("## Recent Comments\n")
		start := 0
		if len(detail.Comments) > 10 {
			start = len(detail.Comments) - 10
		}
		for _, c := range detail.Comments[start:] {
			fmt.Fprintf(&b, "- **%s (%s)**: %s\n", c.AuthorName, c.AuthorType, strings.TrimSpace(c.Body))
		}
		b.WriteString("\n")
	}

	b.WriteString("## Execution Rules\n")
	if branchMode == "active_branch" {
		fmt.Fprintf(&b, "1. Work directly in the current local working tree on active branch `%s`; do NOT switch or create branches and do NOT run `git push`.\n", branchName)
		b.WriteString("2. Implement the requested change cleanly and run the relevant tests/builds to verify.\n")
		fmt.Fprintf(&b, "3. Use the connected TodoFlow MCP tools as the centralized source of truth for issue `%s`: call `get_issue` if you need to re-check latest details/comments, update verified acceptance criteria via `update_issue` when applicable, and ALWAYS post a concise implementation & verification summary with `add_issue_comment` before finishing.\n", detail.Issue.IssueKey)
		b.WriteString("4. Leave your modified files uncommitted in the working tree; the developer will review and commit manually.\n")
	} else {
		fmt.Fprintf(&b, "1. Work exclusively on branch `%s`; never push directly to `%s`.\n", branchName, effectiveBase)
		b.WriteString("2. Implement the requested change cleanly and run the relevant tests/builds to verify.\n")
		fmt.Fprintf(&b, "3. Use the connected TodoFlow MCP tools as the centralized source of truth for issue `%s`: call `get_issue` if you need to re-check latest details/comments, update verified acceptance criteria via `update_issue` when applicable, and ALWAYS post a concise implementation & verification summary with `add_issue_comment` before finishing.\n", detail.Issue.IssueKey)
		b.WriteString("4. Leave your modified files in the working tree; the orchestrator handles final git commit and review transition.\n")
	}

	return b.String()
}

func fallbackBranch(b string) string {
	if strings.TrimSpace(b) == "" {
		return "main"
	}
	return strings.TrimSpace(b)
}
