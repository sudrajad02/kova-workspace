import type { IssuePriority } from "../api/types";

const priorityMeta: Record<
  IssuePriority,
  { label: string; color: string; bg: string; border: string; bars: number }
> = {
  low: {
    label: "Low",
    color: "#475569",
    bg: "#f8fafc",
    border: "#e2e8f0",
    bars: 1,
  },
  medium: {
    label: "Medium",
    color: "#0369a1",
    bg: "#f0f9ff",
    border: "#bae6fd",
    bars: 2,
  },
  high: {
    label: "High",
    color: "#c2410c",
    bg: "#fff7ed",
    border: "#fed7aa",
    bars: 3,
  },
  urgent: {
    label: "Urgent",
    color: "#b91c1c",
    bg: "#fef2f2",
    border: "#fecaca",
    bars: 4,
  },
};

export function PriorityBadge({ priority }: { priority: IssuePriority }) {
  const cfg = priorityMeta[priority] ?? priorityMeta.medium;
  return (
    <span
      className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md text-[11px] font-semibold border"
      style={{
        backgroundColor: cfg.bg,
        color: cfg.color,
        borderColor: cfg.border,
      }}
    >
      <span className="inline-flex items-end gap-[1.5px] h-2.5" aria-hidden="true">
        {[1, 2, 3, 4].map((level) => (
          <span
            key={level}
            className="w-[2.5px] rounded-full"
            style={{
              height: `${level * 22 + 12}%`,
              backgroundColor: level <= cfg.bars ? cfg.color : "#cbd5e1",
            }}
          />
        ))}
      </span>
      {cfg.label}
    </span>
  );
}
