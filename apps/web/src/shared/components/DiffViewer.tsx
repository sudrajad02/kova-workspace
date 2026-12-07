import { CheckRounded, ContentCopyRounded, InsertDriveFileOutlined } from "@mui/icons-material";
import { useMemo, useState } from "react";

export function DiffStatStrip({ diffStat }: { diffStat: string }) {
  const lines = diffStat
    .split("\n")
    .map((l) => l.trimEnd())
    .filter(Boolean);

  return (
    <div className="rounded-xl bg-slate-950 border border-slate-800/90 overflow-hidden">
      <div className="px-3 py-1.5 bg-slate-900/85 border-b border-slate-800 flex items-center justify-between">
        <span className="text-[10px] font-mono font-semibold uppercase tracking-wider text-slate-400">
          Changed Files Summary
        </span>
      </div>
      <div className="p-3 font-mono text-[11.5px] overflow-x-auto flex flex-col gap-1">
        {lines.map((line, idx) => {
          const statMatch = line.match(/^(\s*.+?)\s*\|\s*(\d+\s*)([+-]*)\s*$/);
          if (statMatch) {
            const plusCount = (statMatch[3].match(/\+/g) || []).length;
            const minusCount = (statMatch[3].match(/-/g) || []).length;
            return (
              <div key={idx} className="flex items-center justify-between gap-4 whitespace-nowrap">
                <span className="text-slate-200 truncate">{statMatch[1].trim()}</span>
                <div className="flex items-center gap-2 shrink-0">
                  <span className="text-slate-400 text-[11px]">{statMatch[2].trim()}</span>
                  <span className="tracking-tight">
                    {plusCount > 0 && (
                      <span className="text-emerald-400 font-bold">
                        {"+".repeat(plusCount)}
                      </span>
                    )}
                    {minusCount > 0 && (
                      <span className="text-rose-400 font-bold">
                        {"-".repeat(minusCount)}
                      </span>
                    )}
                  </span>
                </div>
              </div>
            );
          }

          return (
            <div key={idx} className="text-slate-400 text-[11px] pt-1 border-t border-slate-800/70 mt-0.5">
              {line}
            </div>
          );
        })}
      </div>
    </div>
  );
}

type DiffFileSection = {
  header: string;
  fileName: string;
  additions: number;
  deletions: number;
  lines: string[];
};

function parseUnifiedDiff(patch: string): DiffFileSection[] {
  const rawLines = patch.split("\n");
  const sections: DiffFileSection[] = [];
  let current: DiffFileSection | null = null;

  for (const line of rawLines) {
    if (line.startsWith("diff --git ")) {
      if (current) sections.push(current);
      const match = line.match(/^diff --git a\/(.+?) b\/(.+)$/);
      current = {
        header: line,
        fileName: match ? match[2] : line.replace("diff --git ", ""),
        additions: 0,
        deletions: 0,
        lines: [],
      };
      continue;
    }

    if (!current) {
      current = {
        header: "Patch",
        fileName: "Patch",
        additions: 0,
        deletions: 0,
        lines: [],
      };
    }

    if (line.startsWith("+") && !line.startsWith("+++")) {
      current.additions++;
    } else if (line.startsWith("-") && !line.startsWith("---")) {
      current.deletions++;
    }
    current.lines.push(line);
  }

  if (current && (current.lines.length > 0 || current.header !== "Patch")) {
    sections.push(current);
  }

  return sections;
}

export default function DiffViewer({ patch }: { patch: string }) {
  const [copied, setCopied] = useState(false);
  const sections = useMemo(() => parseUnifiedDiff(patch), [patch]);

  const handleCopy = async () => {
    await navigator.clipboard.writeText(patch);
    setCopied(true);
    setTimeout(() => setCopied(false), 1600);
  };

  if (!patch.trim()) {
    return (
      <div className="rounded-xl border border-slate-200 bg-slate-50 p-6 text-center text-xs text-slate-500">
        No patch diff changes recorded.
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center justify-between">
        <span className="text-xs font-medium text-slate-500">
          {sections.length} {sections.length === 1 ? "file" : "files"} in patch
        </span>
        <button
          type="button"
          onClick={() => void handleCopy()}
          className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg border border-slate-200 bg-white hover:bg-slate-50 text-xs font-medium text-slate-700 transition-colors cursor-pointer"
        >
          {copied ? (
            <>
              <CheckRounded sx={{ fontSize: 14 }} className="text-emerald-600" />
              <span className="text-emerald-700">Copied patch</span>
            </>
          ) : (
            <>
              <ContentCopyRounded sx={{ fontSize: 13 }} />
              <span>Copy full patch</span>
            </>
          )}
        </button>
      </div>

      <div className="flex flex-col gap-3 max-h-[58vh] overflow-y-auto pr-1">
        {sections.map((sec, sIdx) => (
          <div
            key={`${sec.fileName}-${sIdx}`}
            className="rounded-xl border border-slate-800 bg-slate-950 overflow-hidden"
          >
            <div className="px-3.5 py-2 bg-slate-900 border-b border-slate-800 flex items-center justify-between gap-2 sticky top-0 z-10">
              <div className="flex items-center gap-2 min-w-0">
                <InsertDriveFileOutlined sx={{ fontSize: 15, color: "#94a3b8" }} />
                <span className="font-mono text-xs font-semibold text-slate-100 truncate">
                  {sec.fileName}
                </span>
              </div>
              <div className="flex items-center gap-2 text-[11px] font-mono shrink-0">
                {sec.additions > 0 && (
                  <span className="text-emerald-400 font-semibold">
                    +{sec.additions}
                  </span>
                )}
                {sec.deletions > 0 && (
                  <span className="text-rose-400 font-semibold">
                    -{sec.deletions}
                  </span>
                )}
              </div>
            </div>

            <div className="py-2 font-mono text-[11.5px] leading-5 overflow-x-auto">
              {sec.lines.map((line, lIdx) => {
                let rowClass = "text-slate-300 px-3.5";
                if (line.startsWith("+") && !line.startsWith("+++")) {
                  rowClass = "bg-emerald-500/12 text-emerald-200 px-3.5 border-l-2 border-emerald-400";
                } else if (line.startsWith("-") && !line.startsWith("---")) {
                  rowClass = "bg-rose-500/12 text-rose-200 px-3.5 border-l-2 border-rose-400";
                } else if (line.startsWith("@@")) {
                  rowClass = "bg-sky-500/10 text-sky-300 px-3.5 py-0.5 my-0.5";
                } else if (
                  line.startsWith("index ") ||
                  line.startsWith("--- ") ||
                  line.startsWith("+++ ") ||
                  line.startsWith("new file ") ||
                  line.startsWith("deleted file ")
                ) {
                  rowClass = "text-slate-500 px-3.5";
                }

                return (
                  <div key={lIdx} className={`whitespace-pre ${rowClass}`}>
                    {line || " "}
                  </div>
                );
              })}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
