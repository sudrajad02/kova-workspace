package project

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"todoflow/backend/internal/gitops"
	"todoflow/backend/internal/platform/crypto"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/platform/db/sqlcgen"
	"todoflow/backend/internal/platform/errs"
	"todoflow/backend/internal/platform/validate"
)

var validProjectKey = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,15}$`)

type Service struct {
	store            *db.Store
	allowedRepoRoots []string
}

func NewService(store *db.Store) *Service {
	return &Service{store: store}
}

func (s *Service) SetAllowedRepoRoots(roots []string) {
	s.allowedRepoRoots = roots
}

func (s *Service) List(ctx context.Context, workspaceID uuid.UUID) ([]ProjectDTO, error) {
	rows, err := s.store.Queries.ListProjectsByWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]ProjectDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, ToDTO(r))
	}
	return out, nil
}

func (s *Service) Create(ctx context.Context, workspaceID uuid.UUID, req CreateProjectRequest) (ProjectDTO, error) {
	key := strings.ToUpper(strings.TrimSpace(req.Key))
	if !validProjectKey.MatchString(key) {
		return ProjectDTO{}, errs.New(errs.ErrBadInput, "project key must be 2-16 uppercase alphanumeric characters starting with a letter")
	}

	defaultBranch := strings.TrimSpace(req.DefaultBranch)
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	defaultRunner := strings.TrimSpace(req.DefaultRunner)
	if defaultRunner == "" {
		defaultRunner = "opencode"
	}
	defaultModel, err := validate.AgentModel(req.DefaultModel)
	if err != nil {
		return ProjectDTO{}, err
	}
	defaultEffort, err := validate.ReasoningEffort(req.DefaultEffort)
	if err != nil {
		return ProjectDTO{}, err
	}
	if defaultRunner == "mock" {
		defaultModel = ""
		defaultEffort = ""
	}
	localRepoPath := strings.TrimSpace(req.LocalRepoPath)
	localBranchMode := strings.TrimSpace(req.LocalBranchMode)
	if localBranchMode == "" {
		localBranchMode = "new_branch"
	}
	executionMode := strings.TrimSpace(req.ExecutionMode)
	if executionMode == "" {
		switch {
		case localRepoPath != "" && strings.TrimSpace(req.RepoOwner) != "" && strings.TrimSpace(req.RepoName) != "":
			executionMode = "hybrid"
		case localRepoPath != "":
			executionMode = "local_worktree"
		default:
			executionMode = "github_docker"
		}
	}
	autoDispatch := false
	if req.AutoDispatchOnTodo != nil {
		autoDispatch = *req.AutoDispatchOnTodo
	}

	p, err := s.store.Queries.CreateProject(ctx, sqlcgen.CreateProjectParams{
		ID:                   crypto.NewID(),
		WorkspaceID:          workspaceID,
		Key:                  key,
		Name:                 strings.TrimSpace(req.Name),
		Description:          strings.TrimSpace(req.Description),
		GithubInstallationID: nil,
		RepoOwner:            strings.TrimSpace(req.RepoOwner),
		RepoName:             strings.TrimSpace(req.RepoName),
		DefaultBranch:        defaultBranch,
		DefaultRunner:        defaultRunner,
		DefaultModel:         defaultModel,
		DefaultEffort:        defaultEffort,
		AgentInstructions:    strings.TrimSpace(req.AgentInstructions),
		ExecutionMode:        executionMode,
		LocalRepoPath:        localRepoPath,
		LocalBranchMode:      localBranchMode,
		AutoDispatchOnTodo:   autoDispatch,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ProjectDTO{}, errs.New(errs.ErrConflict, "project key already exists in this workspace")
		}
		return ProjectDTO{}, err
	}
	return ToDTO(p), nil
}

func (s *Service) Get(ctx context.Context, workspaceID, projectID uuid.UUID) (ProjectDTO, error) {
	p, err := s.store.Queries.GetProjectByID(ctx, sqlcgen.GetProjectByIDParams{
		ID:          projectID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ProjectDTO{}, errs.New(errs.ErrNotFound, "project not found")
		}
		return ProjectDTO{}, err
	}
	return ToDTO(p), nil
}

func (s *Service) Update(ctx context.Context, workspaceID, projectID uuid.UUID, req UpdateProjectRequest) (ProjectDTO, error) {
	var defaultModelText pgtype.Text
	if req.DefaultModel != nil {
		cleaned, err := validate.AgentModel(*req.DefaultModel)
		if err != nil {
			return ProjectDTO{}, err
		}
		if req.DefaultRunner != nil && strings.TrimSpace(*req.DefaultRunner) == "mock" {
			cleaned = ""
		}
		defaultModelText = pgtype.Text{String: cleaned, Valid: true}
	} else if req.DefaultRunner != nil && strings.TrimSpace(*req.DefaultRunner) == "mock" {
		defaultModelText = pgtype.Text{String: "", Valid: true}
	}

	var defaultEffortText pgtype.Text
	if req.DefaultEffort != nil {
		cleanedEffort, err := validate.ReasoningEffort(*req.DefaultEffort)
		if err != nil {
			return ProjectDTO{}, err
		}
		if req.DefaultRunner != nil && strings.TrimSpace(*req.DefaultRunner) == "mock" {
			cleanedEffort = ""
		}
		defaultEffortText = pgtype.Text{String: cleanedEffort, Valid: true}
	} else if req.DefaultRunner != nil && strings.TrimSpace(*req.DefaultRunner) == "mock" {
		defaultEffortText = pgtype.Text{String: "", Valid: true}
	}

	var localBranchModeText pgtype.Text
	if req.LocalBranchMode != nil {
		mode := strings.TrimSpace(*req.LocalBranchMode)
		if mode == "" {
			mode = "new_branch"
		}
		localBranchModeText = pgtype.Text{String: mode, Valid: true}
	}

	p, err := s.store.Queries.UpdateProject(ctx, sqlcgen.UpdateProjectParams{
		ID:                 projectID,
		WorkspaceID:        workspaceID,
		Name:               pgText(req.Name),
		Description:        pgText(req.Description),
		RepoOwner:          pgText(req.RepoOwner),
		RepoName:           pgText(req.RepoName),
		DefaultBranch:      pgText(req.DefaultBranch),
		DefaultRunner:      pgText(req.DefaultRunner),
		DefaultModel:       defaultModelText,
		DefaultEffort:      defaultEffortText,
		AgentInstructions:  pgText(req.AgentInstructions),
		ExecutionMode:      pgText(req.ExecutionMode),
		LocalRepoPath:      pgText(req.LocalRepoPath),
		LocalBranchMode:    localBranchModeText,
		AutoDispatchOnTodo: pgBool(req.AutoDispatchOnTodo),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ProjectDTO{}, errs.New(errs.ErrNotFound, "project not found")
		}
		return ProjectDTO{}, err
	}
	return ToDTO(p), nil
}

func (s *Service) Delete(ctx context.Context, workspaceID, projectID uuid.UUID) error {
	affected, err := s.store.Queries.DeleteProject(ctx, sqlcgen.DeleteProjectParams{
		ID:          projectID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return err
	}
	if affected == 0 {
		return errs.New(errs.ErrNotFound, "project not found")
	}
	return nil
}

func (s *Service) InspectLocalRepoPath(ctx context.Context, rawPath string) gitops.LocalRepoStatus {
	return gitops.InspectLocalRepo(ctx, s.allowedRepoRoots, rawPath)
}

func (s *Service) GetLocalGitStatus(ctx context.Context, workspaceID, projectID uuid.UUID) (gitops.LocalRepoStatus, error) {
	p, err := s.store.Queries.GetProjectByID(ctx, sqlcgen.GetProjectByIDParams{
		ID:          projectID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return gitops.LocalRepoStatus{}, errs.New(errs.ErrNotFound, "project not found")
		}
		return gitops.LocalRepoStatus{}, err
	}
	if p.ExecutionMode == "github_docker" {
		return gitops.LocalRepoStatus{
			Valid: false,
			Error: "local git inspection is only available for local_worktree and hybrid projects",
		}, nil
	}
	if strings.TrimSpace(p.LocalRepoPath) == "" {
		return gitops.LocalRepoStatus{
			Valid: false,
			Error: "local_repo_path is not configured on this project",
		}, nil
	}
	return gitops.InspectLocalRepo(ctx, s.allowedRepoRoots, p.LocalRepoPath), nil
}

func pgText(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*v), Valid: true}
}

func pgBool(v *bool) pgtype.Bool {
	if v == nil {
		return pgtype.Bool{}
	}
	return pgtype.Bool{Bool: *v, Valid: true}
}
