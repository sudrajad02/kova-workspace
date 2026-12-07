package github

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const defaultGitHubAPIBase = "https://api.github.com"

// HybridGitProvider implements GitProvider using GitHub REST API v3 for both PAT fallback and GitHub App installations.
type HybridGitProvider struct {
	httpClient *http.Client
	apiBaseURL string
	appID      int64
	privateKey *rsa.PrivateKey
}

func NewHybridGitProvider(appID int64, privateKeyPEM string) (*HybridGitProvider, error) {
	var parsedKey *rsa.PrivateKey
	if strings.TrimSpace(privateKeyPEM) != "" {
		key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(privateKeyPEM))
		if err != nil {
			return nil, fmt.Errorf("parse github app private key: %w", err)
		}
		parsedKey = key
	}
	return &HybridGitProvider{
		httpClient: &http.Client{Timeout: 20 * time.Second},
		apiBaseURL: defaultGitHubAPIBase,
		appID:      appID,
		privateKey: parsedKey,
	}, nil
}

func (g *HybridGitProvider) GetCloneToken(ctx context.Context, inst Installation) (string, error) {
	if inst.AuthMode == "pat_fallback" || inst.AuthMode == "" {
		if strings.TrimSpace(inst.AccessToken) == "" {
			return "", errors.New("GitHub PAT access token is empty")
		}
		return strings.TrimSpace(inst.AccessToken), nil
	}

	if inst.AuthMode == "github_app" {
		if g.appID <= 0 || g.privateKey == nil {
			return "", errors.New("GITHUB_APP_ID and GITHUB_APP_PRIVATE_KEY_BASE64 must be configured for github_app mode")
		}
		if inst.InstallationID <= 0 {
			return "", errors.New("github installation_id is required")
		}
		appJWT, err := g.mintAppJWT()
		if err != nil {
			return "", err
		}
		url := fmt.Sprintf("%s/app/installations/%d/access_tokens", g.apiBaseURL, inst.InstallationID)
		var resp struct {
			Token string `json:"token"`
		}
		if err := g.doJSON(ctx, http.MethodPost, url, appJWT, nil, &resp); err != nil {
			return "", err
		}
		if resp.Token == "" {
			return "", errors.New("github returned an empty installation access token")
		}
		return resp.Token, nil
	}

	return "", fmt.Errorf("unsupported github auth_mode %q", inst.AuthMode)
}

func (g *HybridGitProvider) ListRepositories(ctx context.Context, inst Installation) ([]Repository, error) {
	token, err := g.GetCloneToken(ctx, inst)
	if err != nil {
		return nil, err
	}

	type apiRepo struct {
		Name          string `json:"name"`
		FullName      string `json:"full_name"`
		DefaultBranch string `json:"default_branch"`
		Private       bool   `json:"private"`
		Owner         struct {
			Login string `json:"login"`
		} `json:"owner"`
	}

	if inst.AuthMode == "github_app" {
		var payload struct {
			Repositories []apiRepo `json:"repositories"`
		}
		url := fmt.Sprintf("%s/installation/repositories?per_page=50", g.apiBaseURL)
		if err := g.doJSON(ctx, http.MethodGet, url, token, nil, &payload); err != nil {
			return nil, err
		}
		out := make([]Repository, 0, len(payload.Repositories))
		for _, r := range payload.Repositories {
			out = append(out, Repository{
				Owner:         r.Owner.Login,
				Name:          r.Name,
				FullName:      r.FullName,
				DefaultBranch: r.DefaultBranch,
				Private:       r.Private,
			})
		}
		return out, nil
	}

	var repos []apiRepo
	url := fmt.Sprintf("%s/user/repos?per_page=50&sort=updated", g.apiBaseURL)
	if err := g.doJSON(ctx, http.MethodGet, url, token, nil, &repos); err != nil {
		return nil, err
	}
	out := make([]Repository, 0, len(repos))
	for _, r := range repos {
		out = append(out, Repository{
			Owner:         r.Owner.Login,
			Name:          r.Name,
			FullName:      r.FullName,
			DefaultBranch: r.DefaultBranch,
			Private:       r.Private,
		})
	}
	return out, nil
}

func (g *HybridGitProvider) CreatePullRequest(ctx context.Context, inst Installation, req CreatePRRequest) (PRResult, error) {
	token, err := g.GetCloneToken(ctx, inst)
	if err != nil {
		return PRResult{}, err
	}
	baseBranch := strings.TrimSpace(req.BaseBranch)
	if baseBranch == "" {
		baseBranch = "main"
	}
	body := map[string]any{
		"title": req.Title,
		"head":  req.HeadBranch,
		"base":  baseBranch,
		"body":  req.Body,
		"draft": req.Draft,
	}
	url := fmt.Sprintf("%s/repos/%s/%s/pulls", g.apiBaseURL, req.Owner, req.Repo)
	var resp struct {
		Number  int32  `json:"number"`
		HTMLURL string `json:"html_url"`
	}
	if err := g.doJSON(ctx, http.MethodPost, url, token, body, &resp); err != nil {
		return PRResult{}, err
	}
	return PRResult{
		Number: resp.Number,
		URL:    resp.HTMLURL,
	}, nil
}

// GetAuthenticatedUser fetches the GitHub login associated with a PAT token.
func (g *HybridGitProvider) GetAuthenticatedUser(ctx context.Context, token string) (string, error) {
	var resp struct {
		Login string `json:"login"`
	}
	if err := g.doJSON(ctx, http.MethodGet, g.apiBaseURL+"/user", strings.TrimSpace(token), nil, &resp); err != nil {
		return "", err
	}
	return resp.Login, nil
}

func (g *HybridGitProvider) mintAppJWT() (string, error) {
	now := time.Now().UTC()
	claims := jwt.RegisteredClaims{
		Issuer:    strconv.FormatInt(g.appID, 10),
		IssuedAt:  jwt.NewNumericDate(now.Add(-60 * time.Second)),
		ExpiresAt: jwt.NewNumericDate(now.Add(9 * time.Minute)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(g.privateKey)
}

func (g *HybridGitProvider) doJSON(ctx context.Context, method, url, token string, reqBody any, out any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rawResp, &apiErr)
		if apiErr.Message != "" {
			return fmt.Errorf("github api %d: %s", resp.StatusCode, apiErr.Message)
		}
		return fmt.Errorf("github api %d: %s", resp.StatusCode, strings.TrimSpace(string(rawResp)))
	}

	if out != nil && len(rawResp) > 0 {
		return json.Unmarshal(rawResp, out)
	}
	return nil
}
