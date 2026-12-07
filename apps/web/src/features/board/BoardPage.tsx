import { DragDropContext, type DropResult } from "@hello-pangea/dnd";
import {
  AddRounded,
  BoltRounded,
  ClearRounded,
  SearchRounded,
} from "@mui/icons-material";
import {
  Alert,
  Button,
  CircularProgress,
  FormControl,
  IconButton,
  InputAdornment,
  InputLabel,
  MenuItem,
  Select,
  TextField,
} from "@mui/material";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { apiClient, extractErrorMessage } from "../../shared/api/client";
import type {
  AcceptanceCriterion,
  APIEnvelope,
  Issue,
  IssuePriority,
  IssueStatus,
} from "../../shared/api/types";
import { formatExecutionModeLabel, formatRunnerLabel } from "../../shared/utils/format";
import IssueDetailDrawer from "../issues/IssueDetailDrawer";
import { useWorkspace } from "../workspaces/WorkspaceContext";
import BoardColumn from "./BoardColumn";
import NewIssueDialog from "./NewIssueDialog";

const BOARD_COLUMNS: {
  status: IssueStatus;
  label: string;
  dotColor: string;
  accentBg: string;
}[] = [
  { status: "backlog", label: "Backlog", dotColor: "#64748b", accentBg: "bg-slate-200/70" },
  { status: "todo", label: "Todo", dotColor: "#3b82f6", accentBg: "bg-blue-100/80" },
  { status: "in_progress", label: "In Progress", dotColor: "#8b5cf6", accentBg: "bg-violet-100/80" },
  { status: "in_review", label: "In Review", dotColor: "#f59e0b", accentBg: "bg-amber-100/80" },
  { status: "done", label: "Done", dotColor: "#10b981", accentBg: "bg-emerald-100/80" },
];

export default function BoardPage() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { activeWorkspace, activeProject, loadingProjects } = useWorkspace();

  const [search, setSearch] = useState("");
  const [priorityFilter, setPriorityFilter] = useState<string>("");
  const [newIssueOpen, setNewIssueOpen] = useState(false);
  const [newIssueStatus, setNewIssueStatus] = useState<IssueStatus>("todo");
  const [selectedIssueId, setSelectedIssueId] = useState<string | null>(null);
  const [createError, setCreateError] = useState<string | null>(null);

  const issuesQueryKey = useMemo(
    () => ["issues", activeWorkspace?.id, activeProject?.id, priorityFilter, search],
    [activeWorkspace?.id, activeProject?.id, priorityFilter, search],
  );

  const issuesQuery = useQuery({
    queryKey: issuesQueryKey,
    enabled: Boolean(activeWorkspace?.id && activeProject?.id),
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<Issue[]>>(
        `/workspaces/${activeWorkspace!.id}/projects/${activeProject!.id}/issues`,
        {
          params: {
            priority: priorityFilter || undefined,
            search: search.trim() || undefined,
          },
        },
      );
      return res.data.data;
    },
  });

  const issues = useMemo(() => issuesQuery.data ?? [], [issuesQuery.data]);

  const groupedByStatus = useMemo(() => {
    const map: Record<IssueStatus, Issue[]> = {
      backlog: [],
      todo: [],
      in_progress: [],
      in_review: [],
      done: [],
    };
    for (const item of issues) {
      map[item.status]?.push(item);
    }
    return map;
  }, [issues]);

  const createIssueMutation = useMutation({
    mutationFn: async (payload: {
      title: string;
      description: string;
      status: IssueStatus;
      priority: IssuePriority;
      labels: string[];
      acceptance_criteria: AcceptanceCriterion[];
    }) => {
      const res = await apiClient.post<APIEnvelope<Issue>>(
        `/workspaces/${activeWorkspace!.id}/projects/${activeProject!.id}/issues`,
        payload,
      );
      return res.data.data;
    },
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["issues", activeWorkspace?.id] }),
        queryClient.invalidateQueries({ queryKey: ["agent-runs", activeWorkspace?.id] }),
      ]);
      setNewIssueOpen(false);
      setCreateError(null);
    },
    onError: (err) => setCreateError(extractErrorMessage(err, "Failed to create issue")),
  });

  const moveIssueMutation = useMutation({
    mutationFn: async (args: {
      issueId: string;
      status: IssueStatus;
      position: number;
    }) => {
      const res = await apiClient.patch<APIEnvelope<Issue>>(
        `/workspaces/${activeWorkspace!.id}/issues/${args.issueId}`,
        { status: args.status, position: args.position },
      );
      return res.data.data;
    },
    onMutate: async (args) => {
      await queryClient.cancelQueries({ queryKey: issuesQueryKey });
      const previous = queryClient.getQueryData<Issue[]>(issuesQueryKey);
      if (previous) {
        queryClient.setQueryData<Issue[]>(
          issuesQueryKey,
          previous
            .map((it) =>
              it.id === args.issueId
                ? { ...it, status: args.status, position: args.position }
                : it,
            )
            .sort((a, b) => a.position - b.position),
        );
      }
      return { previous };
    },
    onError: (_err, _args, ctx) => {
      if (ctx?.previous) {
        queryClient.setQueryData(issuesQueryKey, ctx.previous);
      }
    },
    onSettled: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["issues", activeWorkspace?.id] }),
        queryClient.invalidateQueries({ queryKey: ["agent-runs", activeWorkspace?.id] }),
      ]);
    },
  });

  const handleDragEnd = (result: DropResult) => {
    const { destination, source, draggableId } = result;
    if (!destination) return;
    if (
      destination.droppableId === source.droppableId &&
      destination.index === source.index
    ) {
      return;
    }

    const targetStatus = destination.droppableId as IssueStatus;
    const destItems = groupedByStatus[targetStatus].filter(
      (i) => i.id !== draggableId,
    );

    let nextPosition: number;
    if (destItems.length === 0) {
      nextPosition = 1000;
    } else if (destination.index === 0) {
      nextPosition = destItems[0].position / 2;
    } else if (destination.index >= destItems.length) {
      nextPosition = destItems[destItems.length - 1].position + 1000;
    } else {
      const prevPos = destItems[destination.index - 1].position;
      const nextPos = destItems[destination.index].position;
      nextPosition = (prevPos + nextPos) / 2;
    }

    moveIssueMutation.mutate({
      issueId: draggableId,
      status: targetStatus,
      position: nextPosition,
    });
  };

  if (loadingProjects) {
    return (
      <div className="h-full flex items-center justify-center">
        <CircularProgress />
      </div>
    );
  }

  if (!activeProject) {
    return (
      <div className="h-full flex items-center justify-center p-6">
        <div className="bg-white border border-slate-200 rounded-3xl p-10 max-w-lg w-full text-center flex flex-col items-center gap-3 shadow-xs">
          <img src="/assets/empty-state.svg" alt="No active project" className="w-36" />
          <h2 className="text-xl font-bold text-slate-900">
            Select or create a project
          </h2>
          <p className="text-sm text-slate-500">
            Issues live inside Projects linked to your GitHub repositories, local worktrees, and MCP workspace.
          </p>
          <Button
            variant="contained"
            onClick={() => navigate("/app/projects")}
            sx={{ mt: 1 }}
          >
            Go to Projects
          </Button>
        </div>
      </div>
    );
  }

  const hasFilters = Boolean(search.trim() || priorityFilter);

  return (
    <div className="h-full flex flex-col min-h-0">
      {/* Board Header Toolbar */}
      <div className="px-6 py-4 bg-white border-b border-slate-200/80 flex flex-wrap items-center justify-between gap-4 shrink-0">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-lg font-bold text-slate-900 tracking-tight">
              {activeProject.name}
            </h1>
            <span className="px-2 py-0.5 rounded-md bg-slate-100 border border-slate-200/70 text-[11px] font-medium text-slate-600">
              {formatExecutionModeLabel(activeProject.execution_mode)} ·{" "}
              {formatRunnerLabel(activeProject.default_runner)}
              {activeProject.default_model
                ? ` (${activeProject.default_model}${activeProject.default_effort ? ` · ${activeProject.default_effort}` : ""})`
                : activeProject.default_effort
                  ? ` (${activeProject.default_effort})`
                  : ""}
            </span>
            {activeProject.auto_dispatch_on_todo && (
              <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-emerald-50 border border-emerald-200 text-emerald-700 text-[11px] font-semibold">
                <BoltRounded sx={{ fontSize: 13 }} />
                Auto-dispatch on Todo
              </span>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-3 mt-1 text-xs text-slate-500">
            <span>{issues.length} issues</span>
            <span className="text-slate-300">•</span>
            <span>{groupedByStatus.in_review.length} awaiting review</span>
            <span className="text-slate-300">•</span>
            <span>{groupedByStatus.done.length} completed</span>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <TextField
            size="small"
            placeholder="Search key or title..."
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            sx={{ minWidth: { xs: 190, sm: 230 } }}
            slotProps={{
              input: {
                startAdornment: (
                  <InputAdornment position="start">
                    <SearchRounded sx={{ fontSize: 18, color: "#94a3b8" }} />
                  </InputAdornment>
                ),
                endAdornment: search ? (
                  <InputAdornment position="end">
                    <IconButton size="small" onClick={() => setSearch("")}>
                      <ClearRounded sx={{ fontSize: 16 }} />
                    </IconButton>
                  </InputAdornment>
                ) : undefined,
              },
            }}
          />

          <FormControl size="small" sx={{ minWidth: 136 }}>
            <InputLabel>Priority</InputLabel>
            <Select
              label="Priority"
              value={priorityFilter}
              onChange={(e) => setPriorityFilter(e.target.value)}
            >
              <MenuItem value="">All Priorities</MenuItem>
              <MenuItem value="urgent">Urgent</MenuItem>
              <MenuItem value="high">High</MenuItem>
              <MenuItem value="medium">Medium</MenuItem>
              <MenuItem value="low">Low</MenuItem>
            </Select>
          </FormControl>

          {hasFilters && (
            <Button
              size="small"
              variant="text"
              onClick={() => {
                setSearch("");
                setPriorityFilter("");
              }}
            >
              Clear
            </Button>
          )}

          <Button
            variant="contained"
            startIcon={<AddRounded />}
            onClick={() => {
              setNewIssueStatus("todo");
              setCreateError(null);
              setNewIssueOpen(true);
            }}
          >
            New Issue
          </Button>
        </div>
      </div>

      {issuesQuery.isError && (
        <div className="px-6 pt-4">
          <Alert severity="error">
            {extractErrorMessage(issuesQuery.error, "Failed to load issues")}
          </Alert>
        </div>
      )}

      {/* Kanban Columns */}
      <div className="flex-1 min-h-0 overflow-x-auto p-5 tf-dot-grid">
        <DragDropContext onDragEnd={handleDragEnd}>
          <div className="flex gap-4 h-full min-h-0 items-stretch">
            {BOARD_COLUMNS.map((col) => (
              <BoardColumn
                key={col.status}
                status={col.status}
                label={col.label}
                dotColor={col.dotColor}
                accentBg={col.accentBg}
                issues={groupedByStatus[col.status]}
                onIssueClick={(item) => setSelectedIssueId(item.id)}
                onAddClick={(status) => {
                  setNewIssueStatus(status);
                  setCreateError(null);
                  setNewIssueOpen(true);
                }}
              />
            ))}
          </div>
        </DragDropContext>
      </div>

      <NewIssueDialog
        key={`${newIssueStatus}-${newIssueOpen}`}
        open={newIssueOpen}
        projectKey={activeProject.key}
        autoDispatchOnTodo={activeProject.auto_dispatch_on_todo}
        defaultStatus={newIssueStatus}
        submitting={createIssueMutation.isPending}
        error={createError}
        onClose={() => setNewIssueOpen(false)}
        onSubmit={async (payload) => {
          await createIssueMutation.mutateAsync(payload);
        }}
      />

      {activeWorkspace && (
        <IssueDetailDrawer
          workspaceId={activeWorkspace.id}
          issueId={selectedIssueId}
          project={activeProject}
          onClose={() => setSelectedIssueId(null)}
        />
      )}
    </div>
  );
}
