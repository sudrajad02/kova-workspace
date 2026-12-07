import type { AgentRunStatus, IssueStatus } from "../api/types";

const issueStatusConfig: Record<
  IssueStatus,
  { label: string; color: string; bg: string; border: string; dot: string }
> = {
  backlog: {
    label: "Backlog",
    color: "#475569",
    bg: "#f8fafc",
    border: "#e2e8f0",
    dot: "#64748b",
  },
  todo: {
    label: "Todo",
    color: "#1d4ed8",
    bg: "#eff6ff",
    border: "#bfdbfe",
    dot: "#3b82f6",
  },
  in_progress: {
    label: "In Progress",
    color: "#6d28d9",
    bg: "#f5f3ff",
    border: "#ddd6fe",
    dot: "#8b5cf6",
  },
  in_review: {
    label: "In Review",
    color: "#b45309",
    bg: "#fffbeb",
    border: "#fde68a",
    dot: "#f59e0b",
  },
  done: {
    label: "Done",
    color: "#047857",
    bg: "#ecfdf5",
    border: "#a7f3d0",
    dot: "#10b981",
  },
};

const runStatusConfig: Record<
  AgentRunStatus,
  {
    label: string;
    color: string;
    bg: string;
    border: string;
    dot: string;
    pulse?: boolean;
  }
> = {
  queued: {
    label: "Queued",
    color: "#475569",
    bg: "#f8fafc",
    border: "#e2e8f0",
    dot: "#64748b",
    pulse: true,
  },
  provisioning: {
    label: "Provisioning",
    color: "#1d4ed8",
    bg: "#eff6ff",
    border: "#bfdbfe",
    dot: "#3b82f6",
    pulse: true,
  },
  running: {
    label: "Running",
    color: "#6d28d9",
    bg: "#f5f3ff",
    border: "#ddd6fe",
    dot: "#8b5cf6",
    pulse: true,
  },
  succeeded: {
    label: "Succeeded",
    color: "#047857",
    bg: "#ecfdf5",
    border: "#a7f3d0",
    dot: "#10b981",
  },
  failed: {
    label: "Failed",
    color: "#b91c1c",
    bg: "#fef2f2",
    border: "#fecaca",
    dot: "#ef4444",
  },
  cancelled: {
    label: "Cancelled",
    color: "#475569",
    bg: "#f1f5f9",
    border: "#cbd5e1",
    dot: "#94a3b8",
  },
};

export function IssueStatusBadge({ status }: { status: IssueStatus }) {
  const cfg = issueStatusConfig[status] ?? issueStatusConfig.backlog;
  return (
    <span
      className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[11px] font-semibold border"
      style={{
        backgroundColor: cfg.bg,
        color: cfg.color,
        borderColor: cfg.border,
      }}
    >
      <span
        className="w-1.5 h-1.5 rounded-full shrink-0"
        style={{ backgroundColor: cfg.dot }}
      />
      {cfg.label}
    </span>
  );
}

export function AgentRunStatusBadge({ status }: { status: AgentRunStatus }) {
  const cfg = runStatusConfig[status] ?? runStatusConfig.queued;
  return (
    <span
      className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[11px] font-semibold border shrink-0"
      style={{
        backgroundColor: cfg.bg,
        color: cfg.color,
        borderColor: cfg.border,
      }}
    >
      <span className="relative flex h-2 w-2 shrink-0">
        {cfg.pulse && (
          <span
            className="animate-ping absolute inline-flex h-full w-full rounded-full opacity-75"
            style={{ backgroundColor: cfg.dot }}
          />
        )}
        <span
          className="relative inline-flex rounded-full h-2 w-2"
          style={{ backgroundColor: cfg.dot }}
        />
      </span>
      {cfg.label}
    </span>
  );
}
