package agentrun

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type RunnerModelOption struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Hint    string   `json:"hint"`
	Efforts []string `json:"efforts,omitempty"`
}

type RunnerModelsCatalog map[string][]RunnerModelOption

var (
	ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)
	agyModelLine = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._:/@-]+)\s{2,}(.+)$`)

	agyCanonicalEfforts = []string{"low", "medium", "high", "xhigh", "max"}
	agySuffixOrder      = []string{"xhigh", "medium", "high", "low", "max"}

	modelCacheMu    sync.Mutex
	modelCacheAt    time.Time
	modelCacheData  RunnerModelsCatalog
	agyVariantsData map[string]agyVariantEntry
)

type rawAgyModel struct {
	id    string
	label string
}

type agyVariantEntry struct {
	hasUnsuffixed bool
	variants      map[string]string
}

const modelCatalogTTL = 15 * time.Minute

func DiscoverRunnerModels(ctx context.Context) RunnerModelsCatalog {
	modelCacheMu.Lock()
	if modelCacheData != nil && time.Since(modelCacheAt) < modelCatalogTTL {
		cached := modelCacheData
		modelCacheMu.Unlock()
		return cached
	}
	modelCacheMu.Unlock()

	agyModels, agyVariants := loadAgyModels(ctx)
	catalog := RunnerModelsCatalog{
		"codex":       loadCodexModels(),
		"agy":         agyModels,
		"claude_code": defaultClaudeCodeModels(),
		"opencode":    defaultOpenCodeModels(),
		"mock":        {},
	}

	modelCacheMu.Lock()
	modelCacheData = catalog
	agyVariantsData = agyVariants
	modelCacheAt = time.Now()
	modelCacheMu.Unlock()

	return catalog
}

func loadCodexModels() []RunnerModelOption {
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		raw, readErr := os.ReadFile(filepath.Join(home, ".codex", "models_cache.json"))
		if readErr == nil {
			var parsed struct {
				Models []struct {
					Slug                    string `json:"slug"`
					DisplayName             string `json:"display_name"`
					Description             string `json:"description"`
					Visibility              string `json:"visibility"`
					SupportedReasoningLevels []struct {
						Effort string `json:"effort"`
					} `json:"supported_reasoning_levels"`
				} `json:"models"`
			}
			if jsonErr := json.Unmarshal(raw, &parsed); jsonErr == nil && len(parsed.Models) > 0 {
				var out []RunnerModelOption
				for _, m := range parsed.Models {
					slug := strings.TrimSpace(m.Slug)
					if slug == "" {
						continue
					}
					if m.Visibility != "" && m.Visibility != "list" {
						continue
					}
					label := strings.TrimSpace(m.DisplayName)
					if label == "" {
						label = slug
					}
					var efforts []string
					for _, lvl := range m.SupportedReasoningLevels {
						if eff := strings.TrimSpace(lvl.Effort); eff != "" {
							efforts = append(efforts, eff)
						}
					}
					if len(efforts) == 0 {
						efforts = []string{"low", "medium", "high", "xhigh", "max"}
					}
					hint := inferCodexHint(slug, m.Description)
					out = append(out, RunnerModelOption{
						ID:      slug,
						Label:   label,
						Hint:    hint,
						Efforts: efforts,
					})
				}
				if len(out) > 0 {
					return out
				}
			}
		}
	}
	return defaultCodexModels()
}

func inferCodexHint(slug, desc string) string {
	lowSlug := strings.ToLower(slug)
	lowDesc := strings.ToLower(desc)
	switch {
	case strings.Contains(lowDesc, "most capable") || strings.Contains(lowSlug, "astra"):
		return "Complex"
	case strings.Contains(lowSlug, "terra") || strings.Contains(lowDesc, "visual"):
		return "Balanced"
	case strings.Contains(lowSlug, "luna") || strings.Contains(lowDesc, "affordable"):
		return "Fast"
	case strings.Contains(lowSlug, "sol"):
		return "Coding"
	default:
		return "Codex"
	}
}

func loadAgyModels(ctx context.Context) ([]RunnerModelOption, map[string]agyVariantEntry) {
	if _, err := exec.LookPath("agy"); err != nil {
		return groupAgyModels(rawDefaultAgyModels())
	}

	runCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	out, err := exec.CommandContext(runCtx, "agy", "models").Output()
	if err != nil {
		return groupAgyModels(rawDefaultAgyModels())
	}

	cleaned := ansiEscapeRe.ReplaceAllString(string(out), "")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")

	var rawModels []rawAgyModel
	seen := make(map[string]struct{})
	for _, line := range strings.Split(cleaned, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		m := agyModelLine.FindStringSubmatch(trimmed)
		if len(m) != 3 {
			continue
		}
		id := strings.TrimSpace(m[1])
		label := strings.TrimSpace(m[2])
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		rawModels = append(rawModels, rawAgyModel{id: id, label: label})
	}
	if len(rawModels) > 0 {
		return groupAgyModels(rawModels)
	}
	return groupAgyModels(rawDefaultAgyModels())
}

// SplitAgyModelEffort splits an effort-suffixed agy model ID/label (e.g. "gemini-4-hydrogen-xhigh")
// into its base model ID, base label, and effort tier.
func SplitAgyModelEffort(id, label string) (baseID, baseLabel, effort string) {
	trimmedID := strings.TrimSpace(id)
	trimmedLabel := strings.TrimSpace(label)
	if trimmedID == "" {
		return "", trimmedLabel, ""
	}
	lowerID := strings.ToLower(trimmedID)
	for _, suf := range agySuffixOrder {
		dashSuf := "-" + suf
		if strings.HasSuffix(lowerID, dashSuf) && len(trimmedID) > len(dashSuf) {
			baseID = trimmedID[:len(trimmedID)-len(dashSuf)]
			effort = suf
			break
		}
	}
	if effort == "" {
		return trimmedID, trimmedLabel, ""
	}

	baseLabel = stripTrailingEffortLabel(trimmedLabel, effort)
	if baseLabel == "" || strings.EqualFold(baseLabel, trimmedID) {
		baseLabel = baseID
	}
	return baseID, baseLabel, effort
}

func stripTrailingEffortLabel(label, effort string) string {
	trimmed := strings.TrimSpace(label)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	for _, tag := range []string{"(" + effort + ")", "[" + effort + "]"} {
		if strings.HasSuffix(lower, tag) {
			return strings.TrimSpace(trimmed[:len(trimmed)-len(tag)])
		}
	}
	return trimmed
}

func groupAgyModels(raw []rawAgyModel) ([]RunnerModelOption, map[string]agyVariantEntry) {
	type group struct {
		id            string
		label         string
		hint          string
		hasUnsuffixed bool
		variants      map[string]string
	}

	var order []string
	groups := make(map[string]*group)

	for _, item := range raw {
		baseID, baseLabel, eff := SplitAgyModelEffort(item.id, item.label)
		if baseID == "" {
			continue
		}
		g, exists := groups[baseID]
		if !exists {
			g = &group{
				id:       baseID,
				label:    baseLabel,
				hint:     inferAgyHint(baseID),
				variants: make(map[string]string),
			}
			groups[baseID] = g
			order = append(order, baseID)
		} else if eff == "" && baseLabel != "" {
			g.label = baseLabel
		}
		if eff == "" {
			g.hasUnsuffixed = true
		} else if _, ok := g.variants[eff]; !ok {
			g.variants[eff] = item.id
		}
	}

	options := make([]RunnerModelOption, 0, len(order))
	variantsByBase := make(map[string]agyVariantEntry, len(order))
	for _, id := range order {
		g := groups[id]
		var efforts []string
		if len(g.variants) > 0 {
			for _, eff := range agyCanonicalEfforts {
				if _, ok := g.variants[eff]; ok {
					efforts = append(efforts, eff)
				}
			}
		} else {
			efforts = append([]string(nil), agyCanonicalEfforts...)
		}
		label := g.label
		if label == "" {
			label = g.id
		}
		options = append(options, RunnerModelOption{
			ID:      g.id,
			Label:   label,
			Hint:    g.hint,
			Efforts: efforts,
		})
		variantsByBase[g.id] = agyVariantEntry{
			hasUnsuffixed: g.hasUnsuffixed,
			variants:      g.variants,
		}
	}
	return options, variantsByBase
}

// ResolveAgyModelInvocation maps a grouped (or legacy suffixed) agy model and effort
// into non-conflicting --model and --effort CLI flag values.
func ResolveAgyModelInvocation(model, effort string) (resolvedModel, resolvedEffort string) {
	m := strings.TrimSpace(model)
	e := strings.ToLower(strings.TrimSpace(effort))
	if e == "ultra" {
		e = "max"
	}
	if m == "" {
		return "", e
	}

	variantsMap := currentAgyVariants()
	return resolveAgyModelWithMap(m, e, variantsMap)
}

func currentAgyVariants() map[string]agyVariantEntry {
	modelCacheMu.Lock()
	cached := agyVariantsData
	expired := time.Since(modelCacheAt) >= modelCatalogTTL
	modelCacheMu.Unlock()
	if cached != nil && !expired {
		return cached
	}

	DiscoverRunnerModels(context.Background())

	modelCacheMu.Lock()
	defer modelCacheMu.Unlock()
	if agyVariantsData != nil {
		return agyVariantsData
	}
	_, fallback := groupAgyModels(rawDefaultAgyModels())
	return fallback
}

func resolveAgyModelWithMap(model, effort string, variantsMap map[string]agyVariantEntry) (string, string) {
	baseID, _, suffixEff := SplitAgyModelEffort(model, model)
	entry, hasEntry := variantsMap[baseID]

	if suffixEff != "" {
		if effort == "" || effort == suffixEff {
			return model, ""
		}
		if hasEntry {
			if v, ok := entry.variants[effort]; ok {
				return v, ""
			}
			if entry.hasUnsuffixed {
				return baseID, effort
			}
		}
		return model, effort
	}

	if hasEntry && len(entry.variants) > 0 {
		if effort != "" {
			if v, ok := entry.variants[effort]; ok {
				return v, ""
			}
			if entry.hasUnsuffixed {
				return baseID, effort
			}
			return pickNearestAgyVariant(entry.variants, effort), effort
		}
		if entry.hasUnsuffixed {
			return baseID, ""
		}
		return pickDefaultAgyVariant(entry.variants), ""
	}

	return model, effort
}

func pickDefaultAgyVariant(variants map[string]string) string {
	for _, eff := range []string{"high", "medium", "xhigh", "max", "low"} {
		if v, ok := variants[eff]; ok {
			return v
		}
	}
	return ""
}

func pickNearestAgyVariant(variants map[string]string, targetEffort string) string {
	order := agyCanonicalEfforts
	targetIdx := -1
	for i, eff := range order {
		if eff == targetEffort {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return pickDefaultAgyVariant(variants)
	}
	for dist := 0; dist < len(order); dist++ {
		if targetIdx+dist < len(order) {
			if v, ok := variants[order[targetIdx+dist]]; ok {
				return v
			}
		}
		if targetIdx-dist >= 0 {
			if v, ok := variants[order[targetIdx-dist]]; ok {
				return v
			}
		}
	}
	return pickDefaultAgyVariant(variants)
}

func inferAgyHint(id string) string {
	low := strings.ToLower(id)
	switch {
	case strings.Contains(low, "hydrogen"):
		return "Hydrogen"
	case strings.Contains(low, "neon"):
		return "Neon"
	case strings.Contains(low, "carbon"):
		return "Carbon"
	case strings.Contains(low, "orchestrator"):
		return "Orchestrator"
	case strings.Contains(low, "claude"):
		return "Anthropic"
	default:
		return "Agy"
	}
}

func defaultCodexModels() []RunnerModelOption {
	full := []string{"low", "medium", "high", "xhigh", "max", "ultra"}
	fast := []string{"low", "medium", "high", "xhigh", "max"}
	return []RunnerModelOption{
		{ID: "gpt-6.2-sol", Label: "GPT-6.2-Sol", Hint: "Coding", Efforts: full},
		{ID: "gpt-6.2-astra", Label: "GPT-6.2-Astra", Hint: "Complex", Efforts: full},
		{ID: "gpt-6.1-terra", Label: "GPT-6.1 Terra", Hint: "Balanced", Efforts: full},
		{ID: "gpt-6.1-sol", Label: "GPT-6.1-Sol", Hint: "Coding", Efforts: full},
		{ID: "gpt-6-astra", Label: "GPT-6-Astra", Hint: "Complex", Efforts: full},
		{ID: "gpt-6-sol", Label: "GPT-6-Sol", Hint: "Coding", Efforts: full},
		{ID: "gpt-6-luna", Label: "GPT-6-Luna", Hint: "Fast", Efforts: fast},
	}
}

func rawDefaultAgyModels() []rawAgyModel {
	return []rawAgyModel{
		{id: "gemini-4-hydrogen-xhigh", label: "Gemini 4 Hydrogen (XHigh)"},
		{id: "gemini-4-hydrogen-high", label: "Gemini 4 Hydrogen (High)"},
		{id: "gemini-4-hydrogen-medium", label: "Gemini 4 Hydrogen (Medium)"},
		{id: "gemini-4-neon-xhigh", label: "Gemini 4 Neon (XHigh)"},
		{id: "gemini-4-neon-high", label: "Gemini 4 Neon (High)"},
		{id: "gemini-4-neon-medium", label: "Gemini 4 Neon (Medium)"},
		{id: "gemini-4-carbon-high", label: "Gemini 4 Carbon (High)"},
		{id: "gemini-4-carbon-medium", label: "Gemini 4 Carbon (Medium)"},
		{id: "claude-opus-5-5-high", label: "Claude Opus 5.5 (High)"},
		{id: "claude-sonnet-5-5-high", label: "Claude Sonnet 5.5 (High)"},
	}
}

func defaultAgyModels() []RunnerModelOption {
	options, _ := groupAgyModels(rawDefaultAgyModels())
	return options
}

func defaultClaudeCodeModels() []RunnerModelOption {
	return []RunnerModelOption{
		{ID: "sonnet", Label: "Sonnet (Latest)", Hint: "Balanced"},
		{ID: "opus", Label: "Opus (Latest)", Hint: "Flagship"},
		{ID: "haiku", Label: "Haiku (Latest)", Hint: "Fast"},
		{ID: "claude-opus-5-5-high", Label: "Claude Opus 5.5 (High)", Hint: "Flagship"},
		{ID: "claude-sonnet-5-5-high", Label: "Claude Sonnet 5.5 (High)", Hint: "Balanced"},
		{ID: "claude-sonnet-4-6", Label: "Claude Sonnet 4.6", Hint: "Legacy"},
	}
}

func defaultOpenCodeModels() []RunnerModelOption {
	return []RunnerModelOption{
		{ID: "anthropic/claude-sonnet-5-5", Label: "anthropic/claude-sonnet-5-5", Hint: "Anthropic"},
		{ID: "anthropic/claude-opus-5-5", Label: "anthropic/claude-opus-5-5", Hint: "Anthropic"},
		{ID: "openai/gpt-6.2-sol", Label: "openai/gpt-6.2-sol", Hint: "OpenAI"},
		{ID: "openai/gpt-6.2-astra", Label: "openai/gpt-6.2-astra", Hint: "OpenAI"},
		{ID: "google/gemini-4-hydrogen-high", Label: "google/gemini-4-hydrogen-high", Hint: "Google"},
		{ID: "google/gemini-4-neon-high", Label: "google/gemini-4-neon-high", Hint: "Google"},
	}
}
