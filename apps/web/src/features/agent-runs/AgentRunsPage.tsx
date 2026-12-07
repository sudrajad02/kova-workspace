import {
  AccountTreeRounded,
  CheckCircleOutlineRounded,
  CheckRounded,
  CloseRounded,
  ContentCopyRounded,
  ErrorOutlineRounded,
  OpenInNewRounded,
  PlayCircleOutlineRounded,
  RefreshRounded,
  ScheduleRounded,
  SearchRounded,
  SmartToyRounded,
  TerminalRounded,
} from "@mui/icons-material";
import {
  Alert,
  Button,
  CircularProgress,
  Drawer,
  FormControl,
  IconButton,
  InputAdornment,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TextField,
} from "@mui/material";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { formatDistanceToNow } from "date-fns";
import { useMemo, useState } from "react";
import { apiClient } from "../../shared/api/client";
import type {
  AgentRun,
  AgentRunDetail,
  APIEnvelope,
} from "../../shared/api/types";
import { AgentRunStatusBadge } from "../../shared/components/StatusBadge";
import {
  formatDuration,
  formatExecutionModeLabel,
  formatRunnerLabel,
} from "../../shared/utils/format";
import { useWorkspace } from "../workspaces/WorkspaceContext";
import LiveLogConsole from "./LiveLogConsole";
import LocalRunReviewPanel from "./LocalRunReviewPanel";

export default function AgentRunsPage() {
  const queryClient = useQueryClient();
  const { activeWorkspace, projects } = useWorkspace();
  const [statusFilter, setStatusFilter] = useState("");
  const [runnerFilter, setRunnerFilter] = useState("");
  const [search, setSearch] = useState("");
  const [selectedRunId, setSelectedRunId] = useState<string | null>(null);
  const [copiedRunId, setCopiedRunId] = useState<string | null>(null);

  const runsQuery = useQuery({
    queryKey: ["agent-runs", activeWorkspace?.id, statusFilter],
    enabled: Boolean(activeWorkspace?.id),
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<AgentRun[]>>(
        `/workspaces/${activeWorkspace!.id}/agent-runs`,
        { params: { status: statusFilter || undefined } },
      );
      return res.data.data;
    },
  });

  const allRunsQuery = useQuery({
    queryKey: ["agent-runs", activeWorkspace?.id, ""],
    enabled: Boolean(activeWorkspace?.id),
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<AgentRun[]>>(
        `/workspaces/${activeWorkspace!.id}/agent-runs`,
      );
      return res.data.data;
    },
  });

  const runDetailQuery = useQuery({
    queryKey: ["agent-run", activeWorkspace?.id, selectedRunId],
    enabled: Boolean(activeWorkspace?.id && selectedRunId),
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<AgentRunDetail>>(
        `/workspaces/${activeWorkspace!.id}/agent-runs/${selectedRunId}`,
      );
      return res.data.data;
    },
  });

  const cancelMutation = useMutation({
    mutationFn: async (runId: string) => {
      await apiClient.post(
        `/workspaces/${activeWorkspace!.id}/agent-runs/${runId}/cancel`,
      );
    },
    onSuccess: async () => {
      await refreshAll();
    },
  });

  const refreshAll = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["agent-runs", activeWorkspace?.id] }),
      queryClient.invalidateQueries({
        queryKey: ["agent-run", activeWorkspace?.id, selectedRunId],
      }),
      queryClient.invalidateQueries({ queryKey: ["issues", activeWorkspace?.id] }),
    ]);
  };

  const allRuns = useMemo(() => allRunsQuery.data ?? [], [allRunsQuery.data]);
  const stats = useMemo(() => {
    let active = 0;
    let succeeded = 0;
    let failed = 0;
    for (const r of allRuns) {
      if (r.status === "queued" || r.status === "provisioning" || r.status === "running") {
        active++;
      } else if (r.status === "succeeded") {
        succeeded++;
      } else if (r.status === "failed" || r.status === "cancelled") {
        failed++;
      }
    }
    return { total: allRuns.length, active, succeeded, failed };
  }, [allRuns]);

  const filteredRuns = useMemo(() => {
    const base = runsQuery.data ?? [];
    const q = search.trim().toLowerCase();
    return base.filter((run) => {
      if (runnerFilter && run.runner_type !== runnerFilter) return false;
      if (!q) return true;
      return (
        run.issue_key.toLowerCase().includes(q) ||
        run.issue_title.toLowerCase().includes(q) ||
        (run.branch_name || "").toLowerCase().includes(q)
      );
    });
  }, [runsQuery.data, runnerFilter, search]);

  const detailRun =
    runDetailQuery.data?.run ?? filteredRuns.find((r) => r.id === selectedRunId);
  const runProject = projects.find((p) => p.id === detailRun?.project_id);
  const hasGitHubRepo = Boolean(runProject?.repo_owner && runProject?.repo_name);

  const copyBranch = async (
    e: React.MouseEvent,
    runId: string,
    branch: string,
  ) => {
    e.stopPropagation();
    await navigator.clipboard.writeText(branch);
    setCopiedRunId(runId);
    setTimeout(() => setCopiedRunId(null), 1500);
  };

  return (
    <div className="p-6 max-w-6xl mx-auto flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-extrabold text-slate-900 tracking-tight">
            Agent Runs
          </h1>
          <p className="text-sm text-slate-500 mt-1">
            Monitor queued, local worktree, and Docker sandbox agent executions across projects.
          </p>
        </div>

        <Button
          variant="outlined"
          startIcon={<RefreshRounded />}
          onClick={() => void refreshAll()}
          disabled={runsQuery.isFetching}
        >
          {runsQuery.isFetching ? "Refreshing..." : "Refresh"}
        </Button>
      </div>

      {/* KPI Summary Strip */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3.5">
        <button
          type="button"
          onClick={() => setStatusFilter("")}
          className={`text-left p-4 rounded-2xl border transition-all cursor-pointer ${
            statusFilter === ""
              ? "bg-white border-blue-300 ring-2 ring-blue-50 shadow-xs"
              : "bg-white border-slate-200/90 hover:border-slate-300"
          }`}
        >
          <div className="flex items-center justify-between text-xs font-semibold text-slate-500">
            <span>Total Runs</span>
            <SmartToyRounded sx={{ fontSize: 17, color: "#64748b" }} />
          </div>
          <p className="text-2xl font-extrabold text-slate-900 mt-1.5 tabular-nums">
            {stats.total}
          </p>
        </button>

        <button
          type="button"
          onClick={() =>
            setStatusFilter((prev) => (prev === "running" ? "" : "running"))
          }
          className={`text-left p-4 rounded-2xl border transition-all cursor-pointer ${
            statusFilter === "running"
              ? "bg-white border-indigo-300 ring-2 ring-indigo-50 shadow-xs"
              : "bg-white border-slate-200/90 hover:border-slate-300"
          }`}
        >
          <div className="flex items-center justify-between text-xs font-semibold text-slate-500">
            <span>Active / Queued</span>
            <PlayCircleOutlineRounded sx={{ fontSize: 17, color: "#6366f1" }} />
          </div>
          <p className="text-2xl font-extrabold text-indigo-600 mt-1.5 tabular-nums">
            {stats.active}
          </p>
        </button>

        <button
          type="button"
          onClick={() =>
            setStatusFilter((prev) => (prev === "succeeded" ? "" : "succeeded"))
          }
          className={`text-left p-4 rounded-2xl border transition-all cursor-pointer ${
            statusFilter === "succeeded"
              ? "bg-white border-emerald-300 ring-2 ring-emerald-50 shadow-xs"
              : "bg-white border-slate-200/90 hover:border-slate-300"
          }`}
        >
          <div className="flex items-center justify-between text-xs font-semibold text-slate-500">
            <span>Succeeded</span>
            <CheckCircleOutlineRounded sx={{ fontSize: 17, color: "#059669" }} />
          </div>
          <p className="text-2xl font-extrabold text-emerald-600 mt-1.5 tabular-nums">
            {stats.succeeded}
          </p>
        </button>

        <button
          type="button"
          onClick={() =>
            setStatusFilter((prev) => (prev === "failed" ? "" : "failed"))
          }
          className={`text-left p-4 rounded-2xl border transition-all cursor-pointer ${
            statusFilter === "failed"
              ? "bg-white border-rose-300 ring-2 ring-rose-50 shadow-xs"
              : "bg-white border-slate-200/90 hover:border-slate-300"
          }`}
        >
          <div className="flex items-center justify-between text-xs font-semibold text-slate-500">
            <span>Failed / Cancelled</span>
            <ErrorOutlineRounded sx={{ fontSize: 17, color: "#dc2626" }} />
          </div>
          <p className="text-2xl font-extrabold text-rose-600 mt-1.5 tabular-nums">
            {stats.failed}
          </p>
        </button>
      </div>

      {/* Filter Toolbar */}
      <div className="flex flex-wrap items-center gap-2.5">
        <TextField
          size="small"
          placeholder="Search issue key, title, or branch..."
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          className="flex-1 min-w-60"
          slotProps={{
            input: {
              startAdornment: (
                <InputAdornment position="start">
                  <SearchRounded sx={{ fontSize: 18, color: "#94a3b8" }} />
                </InputAdornment>
              ),
            },
          }}
        />

        <FormControl size="small" sx={{ minWidth: 150 }}>
          <InputLabel>Status</InputLabel>
          <Select
            label="Status"
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
          >
            <MenuItem value="">All statuses</MenuItem>
            <MenuItem value="queued">Queued</MenuItem>
            <MenuItem value="provisioning">Provisioning</MenuItem>
            <MenuItem value="running">Running</MenuItem>
            <MenuItem value="succeeded">Succeeded</MenuItem>
            <MenuItem value="failed">Failed</MenuItem>
            <MenuItem value="cancelled">Cancelled</MenuItem>
          </Select>
        </FormControl>

        <FormControl size="small" sx={{ minWidth: 145 }}>
          <InputLabel>Runner</InputLabel>
          <Select
            label="Runner"
            value={runnerFilter}
            onChange={(e) => setRunnerFilter(e.target.value)}
          >
            <MenuItem value="">All runners</MenuItem>
            <MenuItem value="opencode">OpenCode</MenuItem>
            <MenuItem value="claude_code">Claude Code</MenuItem>
            <MenuItem value="codex">Codex</MenuItem>
            <MenuItem value="agy">Antigravity (agy)</MenuItem>
            <MenuItem value="mock">Mock</MenuItem>
          </Select>
        </FormControl>
      </div>

      <TableContainer
        component={Paper}
        variant="outlined"
        sx={{ borderRadius: 3.5, borderColor: "divider", overflow: "hidden" }}
      >
        <Table size="small">
          <TableHead>
            <TableRow sx={{ bgcolor: "#f8fafc" }}>
              <TableCell sx={{ fontWeight: 700, fontSize: 11, color: "#64748b", textTransform: "uppercase" }}>
                Issue
              </TableCell>
              <TableCell sx={{ fontWeight: 700, fontSize: 11, color: "#64748b", textTransform: "uppercase" }}>
                Runner &amp; Mode
              </TableCell>
              <TableCell sx={{ fontWeight: 700, fontSize: 11, color: "#64748b", textTransform: "uppercase" }}>
                Status
              </TableCell>
              <TableCell sx={{ fontWeight: 700, fontSize: 11, color: "#64748b", textTransform: "uppercase" }}>
                Branch / PR
              </TableCell>
              <TableCell sx={{ fontWeight: 700, fontSize: 11, color: "#64748b", textTransform: "uppercase" }}>
                Timing
              </TableCell>
              <TableCell align="right" sx={{ fontWeight: 700, fontSize: 11, color: "#64748b", textTransform: "uppercase" }}>
                Inspect
              </TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {runsQuery.isLoading ? (
              <TableRow>
                <TableCell colSpan={6} align="center" sx={{ py: 6 }}>
                  <CircularProgress size={26} />
                </TableCell>
              </TableRow>
            ) : filteredRuns.length === 0 ? (
              <TableRow>
                <TableCell colSpan={6} align="center" sx={{ py: 7 }}>
                  <div className="flex flex-col items-center gap-2">
                    <TerminalRounded sx={{ fontSize: 28, color: "#cbd5e1" }} />
                    <span className="text-sm font-medium text-slate-600">
                      No matching agent runs found
                    </span>
                    <span className="text-xs text-slate-400">
                      Open an issue on the Kanban Board and click Run Agent to start a run.
                    </span>
                  </div>
                </TableCell>
              </TableRow>
            ) : (
              filteredRuns.map((run) => {
                const duration = formatDuration(
                  run.started_at || run.created_at,
                  run.finished_at,
                );
                return (
                  <TableRow
                    key={run.id}
                    hover
                    className="cursor-pointer"
                    onClick={() => setSelectedRunId(run.id)}
                  >
                    <TableCell sx={{ py: 1.5 }}>
                      <div className="flex flex-col gap-0.5">
                        <span className="text-[11px] font-mono font-bold text-blue-700">
                          {run.issue_key}
                        </span>
                        <span className="text-xs font-medium text-slate-700 truncate max-w-xs">
                          {run.issue_title}
                        </span>
                      </div>
                    </TableCell>

                    <TableCell>
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-indigo-50 text-indigo-700 border border-indigo-200/70 text-[11px] font-semibold">
                          <SmartToyRounded sx={{ fontSize: 13 }} />
                          {formatRunnerLabel(run.runner_type)}
                        </span>
                        {run.model && (
                          <span className="px-2 py-0.5 rounded-md bg-slate-100 border border-slate-200/80 font-mono text-[10.5px] font-medium text-slate-700">
                            {run.model}
                          </span>
                        )}
                        {run.reasoning_effort && (
                          <span className="px-2 py-0.5 rounded-md bg-amber-50 border border-amber-200/80 font-mono text-[10px] font-semibold uppercase text-amber-800">
                            {run.reasoning_effort}
                          </span>
                        )}
                        <span className="px-2 py-0.5 rounded-md bg-slate-100 text-slate-600 text-[10.5px] font-medium">
                          {formatExecutionModeLabel(run.sandbox_provider)}
                        </span>
                        {run.branch_mode === "active_branch" && (
                          <span className="px-2 py-0.5 rounded-md bg-teal-50 text-teal-800 border border-teal-200/70 text-[10px] font-semibold">
                            In-Place
                          </span>
                        )}
                        {run.branch_mode === "active_branch" && (
                          <span className="px-2 py-0.5 rounded-md bg-teal-50 text-teal-700 border border-teal-200/70 text-[10px] font-semibold">
                            In-Place
                          </span>
                        )}
                      </div>
                    </TableCell>

                    <TableCell>
                      <AgentRunStatusBadge status={run.status} />
                    </TableCell>

                    <TableCell>
                      {run.pr_url ? (
                        <a
                          href={run.pr_url}
                          target="_blank"
                          rel="noreferrer"
                          onClick={(e) => e.stopPropagation()}
                          className="inline-flex items-center gap-1 text-xs font-semibold text-blue-600 hover:underline"
                        >
                          Pull Request <OpenInNewRounded sx={{ fontSize: 13 }} />
                        </a>
                      ) : run.branch_name ? (
                        <button
                          type="button"
                          onClick={(e) =>
                            void copyBranch(e, run.id, run.branch_name)
                          }
                          title={run.branch_name}
                          className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md bg-slate-50 hover:bg-slate-100 border border-slate-200 text-[11px] font-mono text-slate-600 max-w-[200px] cursor-pointer"
                        >
                          <AccountTreeRounded sx={{ fontSize: 12, color: "#64748b" }} />
                          <span className="truncate">{run.branch_name}</span>
                          {copiedRunId === run.id ? (
                            <CheckRounded sx={{ fontSize: 12, color: "#059669" }} />
                          ) : (
                            <ContentCopyRounded sx={{ fontSize: 11, color: "#94a3b8" }} />
                          )}
                        </button>
                      ) : (
                        <span className="text-xs text-slate-400">—</span>
                      )}
                    </TableCell>

                    <TableCell>
                      <div className="flex flex-col text-xs">
                        <span className="text-slate-600">
                          {formatDistanceToNow(new Date(run.created_at), {
                            addSuffix: true,
                          })}
                        </span>
                        {duration && (
                          <span className="text-[11px] font-mono text-slate-400">
                            {duration}
                          </span>
                        )}
                      </div>
                    </TableCell>

                    <TableCell align="right">
                      <Button
                        size="small"
                        variant="outlined"
                        startIcon={<TerminalRounded sx={{ fontSize: 14 }} />}
                      >
                        Console
                      </Button>
                    </TableCell>
                  </TableRow>
                );
              })
            )}
          </TableBody>
        </Table>
      </TableContainer>

      <Drawer
        anchor="right"
        open={Boolean(selectedRunId)}
        onClose={() => setSelectedRunId(null)}
        slotProps={{ paper: { sx: { width: { xs: "100%", sm: 740, md: 820 } } } }}
      >
        <div className="h-full flex flex-col bg-slate-50/50">
          <div className="px-6 py-4 bg-white border-b border-slate-200 flex items-center justify-between gap-3 shrink-0">
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <span className="px-2 py-0.5 rounded-md bg-slate-100 font-mono text-xs font-bold text-slate-800">
                  {detailRun?.issue_key ?? "RUN"}
                </span>
                <h2 className="text-base font-bold text-slate-900 truncate">
                  {detailRun?.issue_title || "Agent Run Console"}
                </h2>
              </div>
              {detailRun && (
                <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500 mt-1">
                  <span className="font-semibold text-slate-700">
                    {formatRunnerLabel(detailRun.runner_type)}
                  </span>
                  {detailRun.model && (
                    <>
                      <span>·</span>
                      <span className="px-1.5 py-0.5 rounded bg-indigo-50 border border-indigo-200/70 font-mono text-[11px] font-semibold text-indigo-700">
                        {detailRun.model}
                      </span>
                    </>
                  )}
                  {detailRun.reasoning_effort && (
                    <span className="px-1.5 py-0.5 rounded bg-amber-50 border border-amber-200/70 font-mono text-[10px] font-semibold uppercase text-amber-800">
                      {detailRun.reasoning_effort}
                    </span>
                  )}
                  <span>·</span>
                  <span>{formatExecutionModeLabel(detailRun.sandbox_provider)}</span>
                  {formatDuration(
                    detailRun.started_at || detailRun.created_at,
                    detailRun.finished_at,
                  ) && (
                    <>
                      <span>·</span>
                      <span className="inline-flex items-center gap-1 font-mono">
                        <ScheduleRounded sx={{ fontSize: 13 }} />
                        {formatDuration(
                          detailRun.started_at || detailRun.created_at,
                          detailRun.finished_at,
                        )}
                      </span>
                    </>
                  )}
                </div>
              )}
            </div>
            <div className="flex items-center gap-2 shrink-0">
              {detailRun && <AgentRunStatusBadge status={detailRun.status} />}
              <IconButton size="small" onClick={() => setSelectedRunId(null)}>
                <CloseRounded />
              </IconButton>
            </div>
          </div>

          <div className="flex-1 overflow-y-auto p-6 flex flex-col gap-4">
            {detailRun?.error_message && (
              <Alert severity="error">{detailRun.error_message}</Alert>
            )}

            {activeWorkspace && detailRun && (
              <LocalRunReviewPanel
                workspaceId={activeWorkspace.id}
                run={detailRun}
                hasGitHubRepo={hasGitHubRepo}
                defaultBranch={runProject?.default_branch}
                onUpdated={refreshAll}
              />
            )}

            {activeWorkspace && selectedRunId && detailRun && (
              <LiveLogConsole
                workspaceId={activeWorkspace.id}
                runId={selectedRunId}
                status={detailRun.status}
                workerOnline={runDetailQuery.data?.worker_online}
                cancelling={cancelMutation.isPending}
                onCancel={() => cancelMutation.mutate(selectedRunId)}
                onTerminalEvent={() => {
                  void refreshAll();
                }}
                maxHeightClass="max-h-[62vh]"
              />
            )}
          </div>
        </div>
      </Drawer>
    </div>
  );
}
