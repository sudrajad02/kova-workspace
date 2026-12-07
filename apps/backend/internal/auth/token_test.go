package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAccessTokenLifecycle(t *testing.T) {
	tm := NewTokenManager("super-secret-signing-key-at-least-32-bytes", time.Minute, time.Hour)
	uid := uuid.Must(uuid.NewV7())

	tok, err := tm.GenerateAccess(uid)
	if err != nil {
		t.Fatalf("GenerateAccess failed: %v", err)
	}

	got, err := tm.ParseAccess(tok)
	if err != nil {
		t.Fatalf("ParseAccess failed: %v", err)
	}
	if got != uid {
		t.Fatalf("got %s, want %s", got, uid)
	}

	// Run token must NOT be accepted as user access token
	runTok, err := tm.GenerateRunToken(uid, uid, uid, time.Minute)
	if err != nil {
		t.Fatalf("GenerateRunToken failed: %v", err)
	}
	if !strings.HasPrefix(runTok, RunTokenPrefix) {
		t.Fatalf("expected run token prefix")
	}
	if _, err := tm.ParseAccess(strings.TrimPrefix(runTok, RunTokenPrefix)); err == nil {
		t.Fatal("expected run token to be rejected by ParseAccess")
	}

	scope, err := tm.ParseRunToken(runTok)
	if err != nil {
		t.Fatalf("ParseRunToken failed: %v", err)
	}
	if scope.IssueID != uid || scope.WorkspaceID != uid || scope.RunID != uid {
		t.Fatal("unexpected run token scope")
	}
}
