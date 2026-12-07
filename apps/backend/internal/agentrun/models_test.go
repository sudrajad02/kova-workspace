package agentrun

import (
	"context"
	"reflect"
	"testing"
)

func TestDiscoverRunnerModelsHasAllRunners(t *testing.T) {
	catalog := DiscoverRunnerModels(context.Background())
	for _, runner := range []string{"codex", "agy", "claude_code", "opencode"} {
		if len(catalog[runner]) == 0 {
			t.Fatalf("expected non-empty model options for runner %q", runner)
		}
	}
	if len(catalog["mock"]) != 0 {
		t.Fatalf("expected mock runner to have 0 models, got %d", len(catalog["mock"]))
	}
}

func TestSplitAndGroupAgyModels(t *testing.T) {
	raw := []rawAgyModel{
		{id: "gemini-4-hydrogen-xhigh", label: "Gemini 4 Hydrogen (XHigh)"},
		{id: "gemini-4-hydrogen-high", label: "Gemini 4 Hydrogen (High)"},
		{id: "gemini-4-hydrogen-medium", label: "Gemini 4 Hydrogen (Medium)"},
		{id: "claude-opus-5-5-high", label: "Claude Opus 5.5 (High)"},
		{id: "custom-plain-model", label: "Custom Plain Model"},
	}

	opts, variants := groupAgyModels(raw)
	if len(opts) != 3 {
		t.Fatalf("expected 3 grouped models, got %d: %+v", len(opts), opts)
	}

	if opts[0].ID != "gemini-4-hydrogen" || opts[0].Label != "Gemini 4 Hydrogen" {
		t.Fatalf("unexpected grouped option[0]: %+v", opts[0])
	}
	wantEfforts := []string{"medium", "high", "xhigh"}
	if !reflect.DeepEqual(opts[0].Efforts, wantEfforts) {
		t.Fatalf("expected efforts %v, got %v", wantEfforts, opts[0].Efforts)
	}

	if opts[1].ID != "claude-opus-5-5" || !reflect.DeepEqual(opts[1].Efforts, []string{"high"}) {
		t.Fatalf("unexpected grouped option[1]: %+v", opts[1])
	}

	if opts[2].ID != "custom-plain-model" || !reflect.DeepEqual(opts[2].Efforts, agyCanonicalEfforts) {
		t.Fatalf("unexpected grouped option[2]: %+v", opts[2])
	}

	cases := []struct {
		model      string
		effort     string
		wantModel  string
		wantEffort string
	}{
		{"gemini-4-hydrogen", "xhigh", "gemini-4-hydrogen-xhigh", ""},
		{"gemini-4-hydrogen", "", "gemini-4-hydrogen-high", ""},
		{"gemini-4-hydrogen-xhigh", "medium", "gemini-4-hydrogen-medium", ""},
		{"gemini-4-hydrogen-xhigh", "", "gemini-4-hydrogen-xhigh", ""},
		{"claude-opus-5-5", "", "claude-opus-5-5-high", ""},
		{"custom-plain-model", "high", "custom-plain-model", "high"},
		{"", "medium", "", "medium"},
		{"", "ultra", "", "max"},
	}

	for _, tc := range cases {
		eff := tc.effort
		if eff == "ultra" {
			eff = "max"
		}
		gotModel, gotEffort := resolveAgyModelWithMap(tc.model, eff, variants)
		if gotModel != tc.wantModel || gotEffort != tc.wantEffort {
			t.Fatalf("resolveAgyModelWithMap(%q, %q) = (%q, %q), want (%q, %q)",
				tc.model, tc.effort, gotModel, gotEffort, tc.wantModel, tc.wantEffort)
		}
	}
}
