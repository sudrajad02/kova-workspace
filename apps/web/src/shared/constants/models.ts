import type { RunnerModelOption, RunnerType } from "../api/types";

const CODEX_FULL_EFFORTS = ["low", "medium", "high", "xhigh", "max", "ultra"];
const CODEX_FAST_EFFORTS = ["low", "medium", "high", "xhigh", "max"];
const AGY_EFFORTS = ["low", "medium", "high", "xhigh", "max"];
const AGY_SUFFIX_ORDER = ["xhigh", "medium", "high", "low", "max"] as const;

export const EFFORT_LABELS: Record<string, string> = {
  "": "Default",
  low: "Low",
  medium: "Medium",
  high: "High",
  xhigh: "XHigh",
  max: "Max",
  ultra: "Ultra",
};

export const RUNNER_MODEL_PRESETS: Record<RunnerType, RunnerModelOption[]> = {
  codex: [
    { id: "gpt-6.2-sol", label: "GPT-6.2-Sol", hint: "Coding", efforts: CODEX_FULL_EFFORTS },
    { id: "gpt-6.2-astra", label: "GPT-6.2-Astra", hint: "Complex", efforts: CODEX_FULL_EFFORTS },
    { id: "gpt-6.1-terra", label: "GPT-6.1 Terra", hint: "Balanced", efforts: CODEX_FULL_EFFORTS },
    { id: "gpt-6.1-sol", label: "GPT-6.1-Sol", hint: "Coding", efforts: CODEX_FULL_EFFORTS },
    { id: "gpt-6-astra", label: "GPT-6-Astra", hint: "Complex", efforts: CODEX_FULL_EFFORTS },
    { id: "gpt-6-sol", label: "GPT-6-Sol", hint: "Coding", efforts: CODEX_FULL_EFFORTS },
    { id: "gpt-6-luna", label: "GPT-6-Luna", hint: "Fast", efforts: CODEX_FAST_EFFORTS },
  ],
  agy: [
    { id: "gemini-4-hydrogen", label: "Gemini 4 Hydrogen", hint: "Hydrogen", efforts: ["medium", "high", "xhigh"] },
    { id: "gemini-4-neon", label: "Gemini 4 Neon", hint: "Neon", efforts: ["medium", "high", "xhigh"] },
    { id: "gemini-4-carbon", label: "Gemini 4 Carbon", hint: "Carbon", efforts: ["medium", "high"] },
    { id: "claude-opus-5-5", label: "Claude Opus 5.5", hint: "Anthropic", efforts: ["high"] },
    { id: "claude-sonnet-5-5", label: "Claude Sonnet 5.5", hint: "Anthropic", efforts: ["high"] },
  ],
  claude_code: [
    { id: "sonnet", label: "Sonnet (Latest)", hint: "Balanced" },
    { id: "opus", label: "Opus (Latest)", hint: "Flagship" },
    { id: "haiku", label: "Haiku (Latest)", hint: "Fast" },
    { id: "claude-opus-5-5-high", label: "Claude Opus 5.5 (High)", hint: "Flagship" },
    { id: "claude-sonnet-5-5-high", label: "Claude Sonnet 5.5 (High)", hint: "Balanced" },
    { id: "claude-sonnet-4-6", label: "Claude Sonnet 4.6", hint: "Legacy" },
  ],
  opencode: [
    {
      id: "anthropic/claude-sonnet-5-5",
      label: "anthropic/claude-sonnet-5-5",
      hint: "Anthropic",
    },
    {
      id: "anthropic/claude-opus-5-5",
      label: "anthropic/claude-opus-5-5",
      hint: "Anthropic",
    },
    { id: "openai/gpt-6.2-sol", label: "openai/gpt-6.2-sol", hint: "OpenAI" },
    { id: "openai/gpt-6.2-astra", label: "openai/gpt-6.2-astra", hint: "OpenAI" },
    {
      id: "google/gemini-4-hydrogen-high",
      label: "google/gemini-4-hydrogen-high",
      hint: "Google",
    },
    {
      id: "google/gemini-4-neon-high",
      label: "google/gemini-4-neon-high",
      hint: "Google",
    },
  ],
  mock: [],
};

export function supportsReasoningEffort(runner: RunnerType): boolean {
  return runner === "codex" || runner === "agy";
}

export function getSupportedEfforts(
  runner: RunnerType,
  modelId: string,
  liveCatalog?: Record<string, RunnerModelOption[]>,
): string[] {
  if (!supportsReasoningEffort(runner)) return [];
  const list = liveCatalog?.[runner]?.length
    ? liveCatalog[runner]
    : RUNNER_MODEL_PRESETS[runner];
  const matched =
    list.find((m) => m.id === modelId) ??
    (runner === "agy"
      ? list.find((m) => m.id === splitAgyModelEffort(modelId).baseModel)
      : undefined);
  if (matched?.efforts && matched.efforts.length > 0) {
    return matched.efforts;
  }
  return runner === "codex" ? CODEX_FULL_EFFORTS : AGY_EFFORTS;
}

export function splitAgyModelEffort(modelId: string): {
  baseModel: string;
  effort: string;
} {
  const trimmed = modelId.trim();
  const lower = trimmed.toLowerCase();
  for (const suffix of AGY_SUFFIX_ORDER) {
    const dashSuffix = `-${suffix}`;
    if (lower.endsWith(dashSuffix) && trimmed.length > dashSuffix.length) {
      return {
        baseModel: trimmed.slice(0, trimmed.length - dashSuffix.length),
        effort: suffix,
      };
    }
  }
  return { baseModel: trimmed, effort: "" };
}

export function normalizeRunnerModelAndEffort(
  runner: RunnerType,
  modelId: string,
  effort: string,
  liveCatalog?: Record<string, RunnerModelOption[]>,
): { model: string; effort: string } {
  if (runner === "mock") {
    return { model: "", effort: "" };
  }
  let nextModel = modelId.trim();
  let nextEffort = effort.trim().toLowerCase();

  if (runner === "agy" && nextModel) {
    const list = liveCatalog?.agy?.length ? liveCatalog.agy : RUNNER_MODEL_PRESETS.agy;
    const exactBase = list.find((m) => m.id === nextModel);
    if (!exactBase) {
      const split = splitAgyModelEffort(nextModel);
      if (split.effort) {
        const groupedMatch = list.find((m) => m.id === split.baseModel);
        if (groupedMatch) {
          nextModel = groupedMatch.id;
          if (!nextEffort) {
            nextEffort = split.effort;
          }
        }
      }
    }
  }

  const supported = getSupportedEfforts(runner, nextModel, liveCatalog);
  if (!supportsReasoningEffort(runner) || !supported.includes(nextEffort)) {
    nextEffort = "";
  }
  return { model: nextModel, effort: nextEffort };
}
