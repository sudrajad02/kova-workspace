package orchestrator

import (
	"net/url"
	"sort"
	"strings"
)

// Redactor masks sensitive secrets from log streams, summaries, and error messages.
type Redactor struct {
	replacer *strings.Replacer
}

// NewRedactor constructs a Redactor that masks all non-empty secrets and their URL-escaped variants.
func NewRedactor(secrets ...string) *Redactor {
	seen := make(map[string]struct{})
	var tokens []string
	for _, s := range secrets {
		trimmed := strings.TrimSpace(s)
		if len(trimmed) < 6 {
			continue
		}
		for _, candidate := range []string{trimmed, url.QueryEscape(trimmed)} {
			if len(candidate) < 6 {
				continue
			}
			if _, ok := seen[candidate]; !ok {
				seen[candidate] = struct{}{}
				tokens = append(tokens, candidate)
			}
		}
	}

	if len(tokens) == 0 {
		return &Redactor{}
	}

	// Replace longer tokens first so partial substrings do not leak remaining characters.
	sort.Slice(tokens, func(i, j int) bool {
		return len(tokens[i]) > len(tokens[j])
	})

	pairs := make([]string, 0, len(tokens)*2)
	for _, t := range tokens {
		pairs = append(pairs, t, "[REDACTED]")
	}
	return &Redactor{replacer: strings.NewReplacer(pairs...)}
}

// Redact replaces every known secret occurrence with [REDACTED].
func (r *Redactor) Redact(input string) string {
	if r == nil || r.replacer == nil || input == "" {
		return input
	}
	return r.replacer.Replace(input)
}
