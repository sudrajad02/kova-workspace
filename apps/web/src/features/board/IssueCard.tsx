import { Draggable } from "@hello-pangea/dnd";
import {
  AccountTreeRounded,
  CheckBoxOutlined,
  NotesRounded,
} from "@mui/icons-material";
import type { Issue } from "../../shared/api/types";
import { PriorityBadge } from "../../shared/components/PriorityBadge";
import { getLabelTone } from "../../shared/utils/format";

type Props = {
  issue: Issue;
  index: number;
  onClick: () => void;
};

export default function IssueCard({ issue, index, onClick }: Props) {
  const totalAC = issue.acceptance_criteria?.length ?? 0;
  const doneAC =
    issue.acceptance_criteria?.filter((ac) => ac.completed).length ?? 0;
  const acPct = totalAC > 0 ? Math.round((doneAC / totalAC) * 100) : 0;

  return (
    <Draggable draggableId={issue.id} index={index}>
      {(provided, snapshot) => (
        <div
          ref={provided.innerRef}
          {...provided.draggableProps}
          {...provided.dragHandleProps}
          onClick={onClick}
          style={{
            ...provided.draggableProps.style,
            cursor: snapshot.isDragging ? "grabbing" : "pointer",
          }}
          className={`bg-white border rounded-xl p-3.5 mb-2.5 select-none transition-all ${
            snapshot.isDragging
              ? "border-blue-400 shadow-xl ring-2 ring-blue-100 rotate-[0.5deg]"
              : "border-slate-200/90 shadow-2xs hover:border-blue-300 hover:shadow-md hover:-translate-y-0.5"
          }`}
        >
          <div className="flex items-center justify-between gap-2 mb-2">
            <span className="text-[11px] font-mono font-bold text-slate-500 bg-slate-100/80 px-1.5 py-0.5 rounded">
              {issue.issue_key}
            </span>
            <PriorityBadge priority={issue.priority} />
          </div>

          <p className="text-[13.5px] font-semibold text-slate-900 leading-snug mb-2 line-clamp-2">
            {issue.title}
          </p>

          {(issue.labels ?? []).length > 0 && (
            <div className="flex flex-wrap gap-1 mb-2.5">
              {(issue.labels ?? []).slice(0, 3).map((label) => {
                const tone = getLabelTone(label);
                return (
                  <span
                    key={label}
                    className="px-1.5 py-0.5 rounded-md text-[10px] font-semibold border"
                    style={{
                      backgroundColor: tone.bg,
                      color: tone.text,
                      borderColor: tone.border,
                    }}
                  >
                    {label}
                  </span>
                );
              })}
              {(issue.labels ?? []).length > 3 && (
                <span className="px-1.5 py-0.5 rounded-md text-[10px] font-medium bg-slate-100 text-slate-500">
                  +{(issue.labels ?? []).length - 3}
                </span>
              )}
            </div>
          )}

          {totalAC > 0 && (
            <div className="mb-2.5">
              <div className="flex items-center justify-between text-[10.5px] text-slate-500 mb-1">
                <span className="inline-flex items-center gap-1 font-medium">
                  <CheckBoxOutlined sx={{ fontSize: 13 }} />
                  Criteria
                </span>
                <span className="font-mono font-semibold">
                  {doneAC}/{totalAC}
                </span>
              </div>
              <div className="w-full h-1 rounded-full bg-slate-100 overflow-hidden">
                <div
                  className={`h-full rounded-full transition-all ${
                    acPct === 100 ? "bg-emerald-500" : "bg-blue-500"
                  }`}
                  style={{ width: `${acPct}%` }}
                />
              </div>
            </div>
          )}

          <div className="flex items-center justify-between gap-2 text-[11px] text-slate-400 pt-1 border-t border-slate-100">
            <div className="flex items-center gap-2">
              {issue.description.trim() && (
                <span
                  title="Has specification"
                  className="inline-flex items-center gap-0.5 text-slate-400"
                >
                  <NotesRounded sx={{ fontSize: 13 }} />
                </span>
              )}
            </div>

            {issue.pr_url ? (
              <span className="inline-flex items-center gap-1 text-amber-800 bg-amber-50 border border-amber-200/80 px-1.5 py-0.5 rounded-md font-semibold text-[10.5px]">
                <AccountTreeRounded sx={{ fontSize: 12 }} />
                PR #{issue.pr_number ?? "open"}
              </span>
            ) : issue.branch_name ? (
              <span
                title={issue.branch_name}
                className="inline-flex items-center gap-1 text-emerald-700 bg-emerald-50 border border-emerald-200/80 px-1.5 py-0.5 rounded-md font-mono font-medium max-w-40 truncate text-[10.5px]"
              >
                <AccountTreeRounded sx={{ fontSize: 12 }} />
                <span className="truncate">{issue.branch_name}</span>
              </span>
            ) : (
              <span className="text-[10.5px] text-slate-300 font-medium">
                Click to inspect
              </span>
            )}
          </div>
        </div>
      )}
    </Draggable>
  );
}
