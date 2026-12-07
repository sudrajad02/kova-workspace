package validate

import (
	"regexp"
	"strings"

	"todoflow/backend/internal/platform/errs"
)

var validModelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,119}$`)

// AgentModel trims and validates an optional LLM model identifier before persisting or passing it to CLI runners.
func AgentModel(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > 120 || !validModelPattern.MatchString(trimmed) {
		return "", errs.New(
			errs.ErrBadInput,
			"invalid model identifier: must start with alphanumeric and contain only letters, numbers, or . _ : / @ - (max 120 chars)",
		)
	}
	return trimmed, nil
}

// ReasoningEffort trims and validates an optional reasoning effort level.
func ReasoningEffort(raw string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	switch trimmed {
	case "", "low", "medium", "high", "xhigh", "max", "ultra":
		return trimmed, nil
	default:
		return "", errs.New(
			errs.ErrBadInput,
			"invalid reasoning_effort: must be one of low, medium, high, xhigh, max, ultra",
		)
	}
}
