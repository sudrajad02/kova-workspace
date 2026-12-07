import { Droppable } from "@hello-pangea/dnd";
import { AddRounded } from "@mui/icons-material";
import { IconButton, Tooltip } from "@mui/material";
import type { Issue, IssueStatus } from "../../shared/api/types";
import IssueCard from "./IssueCard";

type Props = {
  status: IssueStatus;
  label: string;
  dotColor: string;
  accentBg?: string;
  issues: Issue[];
  onIssueClick: (issue: Issue) => void;
  onAddClick: (status: IssueStatus) => void;
};

export default function BoardColumn({
  status,
  label,
  dotColor,
  issues,
  onIssueClick,
  onAddClick,
}: Props) {
  return (
    <div className="bg-slate-100/85 border border-slate-200/90 rounded-2xl p-3 w-72 sm:w-[290px] xl:flex-1 xl:min-w-[270px] xl:max-w-[350px] shrink-0 flex flex-col min-h-0 h-full">
      <div className="flex items-center justify-between mb-2.5 px-1">
        <div className="flex items-center gap-2">
          <span
            className="w-2.5 h-2.5 rounded-full ring-4 ring-white/70"
            style={{ backgroundColor: dotColor }}
          />
          <h3 className="text-xs font-bold uppercase tracking-wider text-slate-700">
            {label}
          </h3>
          <span className="px-2 py-0.2 rounded-full bg-white border border-slate-200/80 text-[11px] font-bold text-slate-600 tabular-nums">
            {issues.length}
          </span>
        </div>
        <Tooltip title={`Add issue to ${label}`}>
          <IconButton
            size="small"
            onClick={() => onAddClick(status)}
            sx={{ color: "text.secondary" }}
          >
            <AddRounded sx={{ fontSize: 18 }} />
          </IconButton>
        </Tooltip>
      </div>

      <Droppable droppableId={status}>
        {(provided, snapshot) => (
          <div
            ref={provided.innerRef}
            {...provided.droppableProps}
            className={`flex-1 min-h-0 overflow-y-auto px-0.5 py-1 rounded-xl transition-colors ${
              snapshot.isDraggingOver
                ? "bg-blue-50/80 ring-2 ring-blue-300/60"
                : ""
            }`}
          >
            {issues.length === 0 && !snapshot.isDraggingOver ? (
              <button
                type="button"
                onClick={() => onAddClick(status)}
                className="w-full rounded-xl border border-dashed border-slate-300/90 bg-white/50 hover:bg-white hover:border-blue-300 p-5 text-center transition-all cursor-pointer group"
              >
                <p className="text-xs font-medium text-slate-400 group-hover:text-slate-600">
                  No issues in {label}
                </p>
                <p className="text-[11px] text-slate-400 group-hover:text-blue-600 mt-1 font-medium">
                  + Add issue
                </p>
              </button>
            ) : (
              issues.map((item, idx) => (
                <IssueCard
                  key={item.id}
                  issue={item}
                  index={idx}
                  onClick={() => onIssueClick(item)}
                />
              ))
            )}
            {provided.placeholder}
          </div>
        )}
      </Droppable>
    </div>
  );
}
