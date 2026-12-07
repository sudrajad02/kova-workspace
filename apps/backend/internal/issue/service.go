package issue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"todoflow/backend/internal/platform/crypto"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/platform/db/sqlcgen"
	"todoflow/backend/internal/platform/errs"
)

type AutoRunDispatcher interface {
	TriggerAutoIfIdle(ctx context.Context, workspaceID, issueID uuid.UUID, triggeredBy *uuid.UUID) error
}

type ListFilter struct {
	Status   string
	Priority string
	Search   string
}

type Service struct {
	store          *db.Store
	autoDispatcher AutoRunDispatcher
}

func NewService(store *db.Store) *Service {
	return &Service{store: store}
}

func (s *Service) SetAutoDispatcher(dispatcher AutoRunDispatcher) {
	s.autoDispatcher = dispatcher
}

func (s *Service) ListByProject(ctx context.Context, workspaceID, projectID uuid.UUID, filter ListFilter) ([]IssueDTO, error) {
	// Ensure project belongs to workspace
	if _, err := s.store.Queries.GetProjectByID(ctx, sqlcgen.GetProjectByIDParams{
		ID:          projectID,
		WorkspaceID: workspaceID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.New(errs.ErrNotFound, "project not found")
		}
		return nil, err
	}

	rows, err := s.store.Queries.ListIssuesByProject(ctx, sqlcgen.ListIssuesByProjectParams{
		ProjectID:   projectID,
		WorkspaceID: workspaceID,
		Status:      optionalPgText(filter.Status),
		Priority:    optionalPgText(filter.Priority),
		Search:      optionalPgText(filter.Search),
	})
	if err != nil {
		return nil, err
	}
	out := make([]IssueDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, ToDTO(r))
	}
	return out, nil
}

func (s *Service) Create(ctx context.Context, workspaceID, projectID uuid.UUID, createdBy *uuid.UUID, req CreateIssueRequest) (IssueDTO, error) {
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "todo"
	}
	priority := strings.TrimSpace(req.Priority)
	if priority == "" {
		priority = "medium"
	}
	acBytes, err := marshalAcceptanceCriteria(req.AcceptanceCriteria)
	if err != nil {
		return IssueDTO{}, errs.Wrap(errs.ErrBadInput, "invalid acceptance criteria", err)
	}
	labels := cleanLabels(req.Labels)

	var created sqlcgen.Issue
	err = s.store.WithTx(ctx, func(q *sqlcgen.Queries) error {
		if _, txErr := q.GetProjectByID(ctx, sqlcgen.GetProjectByIDParams{
			ID:          projectID,
			WorkspaceID: workspaceID,
		}); txErr != nil {
			if errors.Is(txErr, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "project not found")
			}
			return txErr
		}

		seqRow, txErr := q.IncrementProjectIssueSeq(ctx, projectID)
		if txErr != nil {
			return txErr
		}
		maxPos, txErr := q.GetMaxIssuePositionInStatus(ctx, sqlcgen.GetMaxIssuePositionInStatusParams{
			ProjectID: projectID,
			Status:    status,
		})
		if txErr != nil {
			return txErr
		}

		issueKey := fmt.Sprintf("%s-%d", seqRow.Key, seqRow.IssueSeq)
		created, txErr = q.CreateIssue(ctx, sqlcgen.CreateIssueParams{
			ID:                 crypto.NewID(),
			WorkspaceID:        workspaceID,
			ProjectID:          projectID,
			ParentIssueID:      req.ParentIssueID,
			IssueKey:           issueKey,
			Title:              strings.TrimSpace(req.Title),
			Description:        req.Description,
			AcceptanceCriteria: acBytes,
			Status:             status,
			Priority:           priority,
			Labels:             labels,
			Position:           maxPos + 1000,
			AssigneeID:         req.AssigneeID,
			CreatedBy:          createdBy,
		})
		return txErr
	})
	if err != nil {
		return IssueDTO{}, err
	}
	dto := ToDTO(created)
	if status == "todo" {
		s.maybeAutoDispatch(ctx, workspaceID, projectID, created.ID, createdBy)
	}
	return dto, nil
}

func (s *Service) GetDetail(ctx context.Context, workspaceID, issueID uuid.UUID) (IssueDetailDTO, error) {
	item, err := s.store.Queries.GetIssueByID(ctx, sqlcgen.GetIssueByIDParams{
		ID:          issueID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return IssueDetailDTO{}, errs.New(errs.ErrNotFound, "issue not found")
		}
		return IssueDetailDTO{}, err
	}
	return s.hydrateDetail(ctx, workspaceID, item)
}

func (s *Service) GetDetailByKey(ctx context.Context, workspaceID uuid.UUID, issueKey string) (IssueDetailDTO, error) {
	item, err := s.store.Queries.GetIssueByKey(ctx, sqlcgen.GetIssueByKeyParams{
		WorkspaceID: workspaceID,
		IssueKey:    strings.ToUpper(strings.TrimSpace(issueKey)),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return IssueDetailDTO{}, errs.New(errs.ErrNotFound, "issue not found")
		}
		return IssueDetailDTO{}, err
	}
	return s.hydrateDetail(ctx, workspaceID, item)
}

func (s *Service) hydrateDetail(ctx context.Context, workspaceID uuid.UUID, item sqlcgen.Issue) (IssueDetailDTO, error) {
	subRows, err := s.store.Queries.ListSubIssues(ctx, sqlcgen.ListSubIssuesParams{
		ParentIssueID: &item.ID,
		WorkspaceID:   workspaceID,
	})
	if err != nil {
		return IssueDetailDTO{}, err
	}
	subIssues := make([]IssueDTO, 0, len(subRows))
	for _, r := range subRows {
		subIssues = append(subIssues, ToDTO(r))
	}

	commentRows, err := s.store.Queries.ListIssueComments(ctx, item.ID)
	if err != nil {
		return IssueDetailDTO{}, err
	}
	comments := make([]CommentDTO, 0, len(commentRows))
	for _, c := range commentRows {
		comments = append(comments, CommentDTO{
			ID:           c.ID,
			IssueID:      c.IssueID,
			AuthorType:   c.AuthorType,
			AuthorID:     c.AuthorID,
			AgentRunID:   c.AgentRunID,
			AuthorName:   c.AuthorName,
			AuthorAvatar: c.AuthorAvatar,
			Body:         c.Body,
			CreatedAt:    c.CreatedAt,
		})
	}

	runRows, err := s.store.Queries.ListAgentRunsByWorkspace(ctx, sqlcgen.ListAgentRunsByWorkspaceParams{
		WorkspaceID: workspaceID,
		Limit:       20,
		Offset:      0,
		IssueID:     &item.ID,
	})
	if err != nil {
		return IssueDetailDTO{}, err
	}
	runs := make([]AgentRunSummaryDTO, 0, len(runRows))
	for _, r := range runRows {
		runs = append(runs, AgentRunSummaryDTO{
			ID:              r.ID,
			WorkspaceID:     r.WorkspaceID,
			ProjectID:       r.ProjectID,
			IssueID:         r.IssueID,
			IssueKey:        r.IssueKey,
			IssueTitle:      r.IssueTitle,
			ProjectKey:      r.ProjectKey,
			ProjectName:     r.ProjectName,
			TriggeredBy:     r.TriggeredBy,
			RunnerType:      r.RunnerType,
			Model:           r.Model,
			ReasoningEffort: r.ReasoningEffort,
			SandboxProvider: r.SandboxProvider,
			SandboxID:       r.SandboxID,
			Status:          r.Status,
			BranchName:      r.BranchName,
			PrURL:           r.PrUrl,
			Summary:         r.Summary,
			ErrorMessage:    r.ErrorMessage,
			WorktreePath:    r.WorktreePath,
			DiffSummary:     r.DiffSummary,
			BaseCommitSHA:   r.BaseCommitSha,
			HeadCommitSHA:   r.HeadCommitSha,
			StartedAt:       r.StartedAt,
			FinishedAt:      r.FinishedAt,
			CreatedAt:       r.CreatedAt,
		})
	}

	return IssueDetailDTO{
		Issue:     ToDTO(item),
		SubIssues: subIssues,
		Comments:  comments,
		AgentRuns: runs,
	}, nil
}

func (s *Service) Update(ctx context.Context, workspaceID, issueID uuid.UUID, req UpdateIssueRequest) (IssueDTO, error) {
	existing, err := s.store.Queries.GetIssueByID(ctx, sqlcgen.GetIssueByIDParams{
		ID:          issueID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return IssueDTO{}, errs.New(errs.ErrNotFound, "issue not found")
		}
		return IssueDTO{}, err
	}

	var acBytes []byte
	if req.AcceptanceCriteria != nil {
		b, err := marshalAcceptanceCriteria(*req.AcceptanceCriteria)
		if err != nil {
			return IssueDTO{}, err
		}
		acBytes = b
	}

	var labels []string
	if req.Labels != nil {
		labels = cleanLabels(*req.Labels)
	}

	var pos pgtype.Float8
	if req.Position != nil {
		pos = pgtype.Float8{Float64: *req.Position, Valid: true}
	}

	var prNum pgtype.Int4
	if req.PrNumber != nil {
		prNum = pgtype.Int4{Int32: *req.PrNumber, Valid: true}
	}

	updated, err := s.store.Queries.UpdateIssue(ctx, sqlcgen.UpdateIssueParams{
		ID:                 issueID,
		WorkspaceID:        workspaceID,
		Title:              pgTextPtr(req.Title, true),
		Description:        pgTextPtr(req.Description, false),
		AcceptanceCriteria: acBytes,
		Status:             pgTextPtr(req.Status, true),
		Priority:           pgTextPtr(req.Priority, true),
		Labels:             labels,
		Position:           pos,
		AssigneeID:         req.AssigneeID,
		PrUrl:              pgTextPtr(req.PrURL, true),
		PrNumber:           prNum,
		BranchName:         pgTextPtr(req.BranchName, true),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return IssueDTO{}, errs.New(errs.ErrNotFound, "issue not found")
		}
		return IssueDTO{}, err
	}
	dto := ToDTO(updated)
	if existing.Status != "todo" && updated.Status == "todo" {
		s.maybeAutoDispatch(ctx, workspaceID, updated.ProjectID, updated.ID, nil)
	}
	return dto, nil
}

func (s *Service) maybeAutoDispatch(ctx context.Context, workspaceID, projectID, issueID uuid.UUID, triggeredBy *uuid.UUID) {
	if s.autoDispatcher == nil {
		return
	}
	proj, err := s.store.Queries.GetProjectByID(ctx, sqlcgen.GetProjectByIDParams{
		ID:          projectID,
		WorkspaceID: workspaceID,
	})
	if err != nil || !proj.AutoDispatchOnTodo {
		return
	}
	if err := s.autoDispatcher.TriggerAutoIfIdle(ctx, workspaceID, issueID, triggeredBy); err != nil {
		slog.Warn("auto-dispatch agent run skipped", "issue_id", issueID, "err", err)
	}
}

func (s *Service) Delete(ctx context.Context, workspaceID, issueID uuid.UUID) error {
	affected, err := s.store.Queries.DeleteIssue(ctx, sqlcgen.DeleteIssueParams{
		ID:          issueID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return err
	}
	if affected == 0 {
		return errs.New(errs.ErrNotFound, "issue not found")
	}
	return nil
}

func (s *Service) AddComment(
	ctx context.Context,
	workspaceID, issueID uuid.UUID,
	authorType string,
	authorID *uuid.UUID,
	agentRunID *uuid.UUID,
	body string,
) (CommentDTO, error) {
	if _, err := s.store.Queries.GetIssueByID(ctx, sqlcgen.GetIssueByIDParams{
		ID:          issueID,
		WorkspaceID: workspaceID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CommentDTO{}, errs.New(errs.ErrNotFound, "issue not found")
		}
		return CommentDTO{}, err
	}

	c, err := s.store.Queries.CreateIssueComment(ctx, sqlcgen.CreateIssueCommentParams{
		ID:         crypto.NewID(),
		IssueID:    issueID,
		AuthorType: authorType,
		AuthorID:   authorID,
		AgentRunID: agentRunID,
		Body:       strings.TrimSpace(body),
	})
	if err != nil {
		return CommentDTO{}, err
	}

	authorName := "AI Agent"
	authorAvatar := ""
	if authorType == "user" && authorID != nil {
		if u, uErr := s.store.Queries.GetUserByID(ctx, *authorID); uErr == nil {
			authorName = u.FullName
			authorAvatar = u.AvatarUrl
		}
	}

	return CommentDTO{
		ID:           c.ID,
		IssueID:      c.IssueID,
		AuthorType:   c.AuthorType,
		AuthorID:     c.AuthorID,
		AgentRunID:   c.AgentRunID,
		AuthorName:   authorName,
		AuthorAvatar: authorAvatar,
		Body:         c.Body,
		CreatedAt:    c.CreatedAt,
	}, nil
}

func marshalAcceptanceCriteria(items []AcceptanceCriterion) ([]byte, error) {
	if items == nil {
		items = []AcceptanceCriterion{}
	}
	for idx := range items {
		if strings.TrimSpace(items[idx].ID) == "" {
			items[idx].ID = crypto.NewID().String()
		}
	}
	return json.Marshal(items)
}

func cleanLabels(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(in))
	seen := make(map[string]bool)
	for _, l := range in {
		trimmed := strings.TrimSpace(l)
		if trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			out = append(out, trimmed)
		}
	}
	return out
}

func optionalPgText(s string) pgtype.Text {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: trimmed, Valid: true}
}

func pgTextPtr(v *string, trim bool) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	val := *v
	if trim {
		val = strings.TrimSpace(val)
	}
	return pgtype.Text{String: val, Valid: true}
}
