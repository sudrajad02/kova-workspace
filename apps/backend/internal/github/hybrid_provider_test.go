package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHybridGitProviderPATWorkflow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ghp_test_token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user":
			_ = json.NewEncoder(w).Encode(map[string]string{"login": "todoflow-dev"})
		case r.Method == http.MethodGet && r.URL.Path == "/user/repos":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"name":           "demo-repo",
					"full_name":      "todoflow-dev/demo-repo",
					"default_branch": "main",
					"private":        true,
					"owner":          map[string]string{"login": "todoflow-dev"},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/todoflow-dev/demo-repo/pulls":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"number":   42,
				"html_url": "https://github.com/todoflow-dev/demo-repo/pull/42",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	provider, err := NewHybridGitProvider(0, "")
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	provider.apiBaseURL = srv.URL

	ctx := context.Background()
	login, err := provider.GetAuthenticatedUser(ctx, "ghp_test_token")
	if err != nil || login != "todoflow-dev" {
		t.Fatalf("unexpected login=%q err=%v", login, err)
	}

	inst := Installation{AuthMode: "pat_fallback", AccessToken: "ghp_test_token"}
	repos, err := provider.ListRepositories(ctx, inst)
	if err != nil || len(repos) != 1 || repos[0].FullName != "todoflow-dev/demo-repo" {
		t.Fatalf("unexpected repos=%+v err=%v", repos, err)
	}

	pr, err := provider.CreatePullRequest(ctx, inst, CreatePRRequest{
		Owner:      "todoflow-dev",
		Repo:       "demo-repo",
		HeadBranch: "todoflow/tf-1-demo",
		BaseBranch: "main",
		Title:      "[TF-1] Demo PR",
		Body:       "Automated test PR",
	})
	if err != nil || pr.Number != 42 || pr.URL != "https://github.com/todoflow-dev/demo-repo/pull/42" {
		t.Fatalf("unexpected PR=%+v err=%v", pr, err)
	}
}
