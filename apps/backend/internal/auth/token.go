package auth

import (
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	tokenIssuer      = "todoflow-api"
	RunTokenPrefix   = "tfr_"
	tokenTypeAccess  = "access"
	tokenTypeRun     = "run"
)

var ErrInvalidToken = errors.New("invalid or expired token")

type AccessClaims struct {
	TokenType string `json:"typ"`
	jwt.RegisteredClaims
}

type RunTokenClaims struct {
	TokenType   string `json:"typ"`
	WorkspaceID string `json:"ws_id"`
	IssueID     string `json:"issue_id"`
	RunID       string `json:"run_id"`
	jwt.RegisteredClaims
}

type TokenManager struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
}

func NewTokenManager(secret string, accessTTL, refreshTTL time.Duration) *TokenManager {
	return &TokenManager{
		secret:     []byte(secret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
	}
}

func (m *TokenManager) AccessTTL() time.Duration  { return m.accessTTL }
func (m *TokenManager) RefreshTTL() time.Duration { return m.refreshTTL }

func (m *TokenManager) GenerateAccess(userID uuid.UUID) (string, error) {
	now := time.Now().UTC()
	claims := AccessClaims{
		TokenType: tokenTypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.accessTTL)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

func (m *TokenManager) ParseAccess(tokenString string) (uuid.UUID, error) {
	claims := &AccessClaims{}
	token, err := jwt.ParseWithClaims(
		tokenString,
		claims,
		func(t *jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !token.Valid || claims.TokenType != tokenTypeAccess {
		return uuid.Nil, ErrInvalidToken
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, ErrInvalidToken
	}
	return id, nil
}

// GenerateRunToken creates a short-lived MCP token scoped strictly to one workspace, issue, and run.
func (m *TokenManager) GenerateRunToken(workspaceID, issueID, runID uuid.UUID, ttl time.Duration) (string, error) {
	now := time.Now().UTC()
	claims := RunTokenClaims{
		TokenType:   tokenTypeRun,
		WorkspaceID: workspaceID.String(),
		IssueID:     issueID.String(),
		RunID:       runID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   runID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	if err != nil {
		return "", err
	}
	return RunTokenPrefix + signed, nil
}

type RunScope struct {
	WorkspaceID uuid.UUID
	IssueID     uuid.UUID
	RunID       uuid.UUID
}

func (m *TokenManager) ParseRunToken(raw string) (*RunScope, error) {
	trimmed := strings.TrimPrefix(raw, RunTokenPrefix)
	claims := &RunTokenClaims{}
	token, err := jwt.ParseWithClaims(
		trimmed,
		claims,
		func(t *jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !token.Valid || claims.TokenType != tokenTypeRun {
		return nil, ErrInvalidToken
	}
	wsID, err := uuid.Parse(claims.WorkspaceID)
	if err != nil {
		return nil, ErrInvalidToken
	}
	issueID, err := uuid.Parse(claims.IssueID)
	if err != nil {
		return nil, ErrInvalidToken
	}
	runID, err := uuid.Parse(claims.RunID)
	if err != nil {
		return nil, ErrInvalidToken
	}
	return &RunScope{WorkspaceID: wsID, IssueID: issueID, RunID: runID}, nil
}
