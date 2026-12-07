import type {
  ExecutionMode,
  LocalBranchMode,
  RunExecutionMode,
  RunnerType,
} from "../api/types";

const RUNNER_LABELS: Record<string, string> = {
  opencode: "OpenCode",
  claude_code: "Claude Code",
  codex: "Codex",
  agy: "Antigravity",
  mock: "Mock",
};

const MODE_LABELS: Record<string, string> = {
  hybrid: "Hybrid",
  local_worktree: "Local Worktree",
  github_docker: "GitHub + Docker",
};

const BRANCH_MODE_LABELS: Record<string, string> = {
  new_branch: "New Branch (Worktree)",
  active_branch: "Active Branch (In-Place)",
};

export function formatRunnerLabel(runner: RunnerType | string): string {
  return RUNNER_LABELS[runner] ?? runner;
}

export function formatExecutionModeLabel(
  mode: ExecutionMode | RunExecutionMode | string,
): string {
  return MODE_LABELS[mode] ?? mode;
}

export function formatBranchModeLabel(mode: LocalBranchMode | string): string {
  return BRANCH_MODE_LABELS[mode] ?? mode;
}

export function formatDuration(
  startIso?: string | null,
  endIso?: string | null,
): string | null {
  if (!startIso) return null;
  const start = new Date(startIso).getTime();
  if (Number.isNaN(start)) return null;
  const end = endIso ? new Date(endIso).getTime() : Date.now();
  if (Number.isNaN(end) || end < start) return null;

  const totalSec = Math.floor((end - start) / 1000);
  if (totalSec < 60) return `${totalSec}s`;
  const mins = Math.floor(totalSec / 60);
  const secs = totalSec % 60;
  if (mins < 60) return `${mins}m ${secs}s`;
  const hrs = Math.floor(mins / 60);
  const remMins = mins % 60;
  return `${hrs}h ${remMins}m`;
}

const LABEL_PALETTES = [
  { bg: "#eff6ff", text: "#1d4ed8", border: "#bfdbfe" },
  { bg: "#f5f3ff", text: "#6d28d9", border: "#ddd6fe" },
  { bg: "#ecfdf5", text: "#047857", border: "#a7f3d0" },
  { bg: "#fff7ed", text: "#c2410c", border: "#fed7aa" },
  { bg: "#fdf2f8", text: "#be185d", border: "#fbcfe8" },
  { bg: "#ecfeff", text: "#0e7490", border: "#a5f3fc" },
  { bg: "#fefce8", text: "#a16207", border: "#fde68a" },
];

export function getLabelTone(label: string) {
  const lower = label.toLowerCase();
  if (lower.includes("bug") || lower.includes("urgent") || lower.includes("security")) {
    return { bg: "#fef2f2", text: "#b91c1c", border: "#fecaca" };
  }
  if (lower.includes("mcp") || lower.includes("agent") || lower.includes("ai")) {
    return { bg: "#eef2ff", text: "#4338ca", border: "#c7d2fe" };
  }
  let hash = 0;
  for (let i = 0; i < lower.length; i++) {
    hash = (hash * 31 + lower.charCodeAt(i)) >>> 0;
  }
  return LABEL_PALETTES[hash % LABEL_PALETTES.length];
}
