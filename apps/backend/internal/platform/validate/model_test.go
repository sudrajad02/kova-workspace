package validate

import "testing"

func TestAgentModelValidation(t *testing.T) {
	validCases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"gpt-5.3-codex", "gpt-5.3-codex"},
		{" claude-sonnet-4-6 ", "claude-sonnet-4-6"},
		{"anthropic/claude-sonnet-4-6", "anthropic/claude-sonnet-4-6"},
		{"meta-llama/llama-3.3-70b:free", "meta-llama/llama-3.3-70b:free"},
		{"org@custom-model_v2", "org@custom-model_v2"},
	}

	for _, tc := range validCases {
		got, err := AgentModel(tc.in)
		if err != nil {
			t.Fatalf("AgentModel(%q) returned unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("AgentModel(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalidCases := []string{
		"--dangerously-bypass-approvals-and-sandbox",
		"-m",
		"gpt-5.4 --extra-flag",
		"model;rm -rf /",
		"model\nnewline",
	}

	for _, in := range invalidCases {
		if _, err := AgentModel(in); err == nil {
			t.Fatalf("AgentModel(%q) expected error, got nil", in)
		}
	}
}

func TestReasoningEffortValidation(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"", ""},
		{"  ", ""},
		{"low", "low"},
		{"HIGH", "high"},
		{"xhigh", "xhigh"},
		{"max", "max"},
		{"ultra", "ultra"},
	} {
		got, err := ReasoningEffort(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("ReasoningEffort(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"extreme", "--effort", "high;ls"} {
		if _, err := ReasoningEffort(bad); err == nil {
			t.Fatalf("ReasoningEffort(%q) expected error", bad)
		}
	}
}
