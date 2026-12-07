import {
  AccountTreeRounded,
  AddRounded,
  AutoAwesomeRounded,
  CheckCircleOutlineRounded,
  CheckRounded,
  CloseRounded,
  ContentCopyRounded,
  DeleteOutlineRounded,
  EditRounded,
  OpenInNewRounded,
  PlayArrowRounded,
  SaveRounded,
  ScheduleRounded,
  SendRounded,
  SmartToyRounded,
  TerminalRounded,
  VisibilityRounded,
} from "@mui/icons-material";
import {
  Alert,
  Avatar,
  Button,
  Checkbox,
  CircularProgress,
  Drawer,
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
  Select,
  TextField,
  Tooltip,
} from "@mui/material";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { format, formatDistanceToNow } from "date-fns";
import { useMemo, useState } from "react";
import { apiClient, extractErrorMessage } from "../../shared/api/client";
import type {
  AcceptanceCriterion,
  AgentRun,
  APIEnvelope,
  Issue,
  IssueDetail,
  IssuePriority,
  IssueStatus,
  LocalBranchMode,
  LocalRepoGitStatus,
  Project,
  RunExecutionMode,
  RunnerType,
} from "../../shared/api/types";
import ConfirmDialog from "../../shared/components/ConfirmDialog";
import EffortSelector from "../../shared/components/EffortSelector";
import LocalGitBranchControl from "../../shared/components/LocalGitBranchControl";
import MarkdownRenderer from "../../shared/components/MarkdownRenderer";
import ModelSelector from "../../shared/components/ModelSelector";
import {
  getSupportedEfforts,
  normalizeRunnerModelAndEffort,
} from "../../shared/constants/models";
import { useRunnerModels } from "../../shared/hooks/useRunnerModels";
import { PriorityBadge } from "../../shared/components/PriorityBadge";
import {
  AgentRunStatusBadge,
  IssueStatusBadge,
} from "../../shared/components/StatusBadge";
import {
  formatDuration,
  formatExecutionModeLabel,
  formatRunnerLabel,
  getLabelTone,
} from "../../shared/utils/format";
import LiveLogConsole from "../agent-runs/LiveLogConsole";
import LocalRunReviewPanel from "../agent-runs/LocalRunReviewPanel";

type Props = {
  workspaceId: string;
  issueId: string | null;
  project: Project;
  onClose: () => void;
};

type DrawerTab = "overview" | "runs";

export default function IssueDetailDrawer({
  workspaceId,
  issueId,
  project,
  onClose,
}: Props) {
  const detailQuery = useQuery({
    queryKey: ["issue", workspaceId, issueId],
    enabled: Boolean(workspaceId && issueId),
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<IssueDetail>>(
        `/workspaces/${workspaceId}/issues/${issueId}`,
      );
      return res.data.data;
    },
  });

  return (
    <Drawer
      anchor="right"
      open={Boolean(issueId)}
      onClose={onClose}
      slotProps={{
        paper: {
          sx: { width: { xs: "100%", sm: 760, md: 840 }, p: 0 },
        },
      }}
    >
      {detailQuery.isLoading ? (
        <div className="h-full flex items-center justify-center bg-slate-50">
          <div className="flex flex-col items-center gap-3">
            <CircularProgress size={28} />
            <span className="text-xs font-medium text-slate-500">
              Loading issue workspace...
            </span>
          </div>
        </div>
      ) : detailQuery.isError ? (
        <div className="p-6">
          <Alert severity="error">
            {extractErrorMessage(detailQuery.error, "Failed to load issue")}
          </Alert>
        </div>
      ) : detailQuery.data ? (
        <IssueDetailBody
          key={detailQuery.data.issue.id}
          workspaceId={workspaceId}
          detail={detailQuery.data}
          project={project}
          onClose={onClose}
        />
      ) : null}
    </Drawer>
  );
}

function IssueDetailBody({
  workspaceId,
  detail,
  project,
  onClose,
}: {
  workspaceId: string;
  detail: IssueDetail;
  project: Project;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const { issue, comments, agent_runs: agentRuns } = detail;

  const defaultRunMode: RunExecutionMode =
    project.execution_mode === "github_docker"
      ? "github_docker"
      : project.local_repo_path
        ? "local_worktree"
        : "github_docker";

  const hasLiveRun = agentRuns.some(
    (r) =>
      r.status === "queued" ||
      r.status === "provisioning" ||
      r.status === "running",
  );

  const [syncedIssue, setSyncedIssue] = useState(issue);
  const [activeTab, setActiveTab] = useState<DrawerTab>(() =>
    hasLiveRun ? "runs" : "overview",
  );
  const [editingSpec, setEditingSpec] = useState(!issue.description.trim());
  const [title, setTitle] = useState(issue.title);
  const [description, setDescription] = useState(issue.description);
  const [status, setStatus] = useState<IssueStatus>(issue.status);
  const [priority, setPriority] = useState<IssuePriority>(issue.priority);
  const [criteria, setCriteria] = useState<AcceptanceCriterion[]>(
    issue.acceptance_criteria ?? [],
  );

  if (issue.updated_at !== syncedIssue.updated_at) {
    if (title === syncedIssue.title) setTitle(issue.title);
    if (description === syncedIssue.description) setDescription(issue.description);
    if (status === syncedIssue.status) setStatus(issue.status);
    if (priority === syncedIssue.priority) setPriority(issue.priority);
    if (
      JSON.stringify(criteria) ===
      JSON.stringify(syncedIssue.acceptance_criteria ?? [])
    ) {
      setCriteria(issue.acceptance_criteria ?? []);
    }
    setSyncedIssue(issue);
  }
  const [newCriterion, setNewCriterion] = useState("");
  const [commentBody, setCommentBody] = useState("");
  const modelsQuery = useRunnerModels();
  const initialModelEffort = normalizeRunnerModelAndEffort(
    project.default_runner,
    project.default_model || "",
    project.default_effort || "",
    modelsQuery.data,
  );
  const [runner, setRunner] = useState<RunnerType>(project.default_runner);
  const [model, setModel] = useState<string>(initialModelEffort.model);
  const [effort, setEffort] = useState<string>(initialModelEffort.effort);
  const [executionMode, setExecutionMode] =
    useState<RunExecutionMode>(defaultRunMode);
  const [branchMode, setBranchMode] = useState<LocalBranchMode>(
    project.local_branch_mode ?? "new_branch",
  );
  const [selectedRunId, setSelectedRunId] = useState<string | null>(
    agentRuns[0]?.id ?? null,
  );
  const [feedback, setFeedback] = useState<string | null>(null);
  const [copiedKey, setCopiedKey] = useState(false);
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false);

  const isLocalExecution =
    project.execution_mode !== "github_docker" &&
    executionMode === "local_worktree";

  const localGitQuery = useQuery({
    queryKey: ["project-local-git-status", workspaceId, project.id],
    enabled: Boolean(workspaceId && project.id && isLocalExecution),
    staleTime: 10_000,
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<LocalRepoGitStatus>>(
        `/workspaces/${workspaceId}/projects/${project.id}/local-git-status`,
      );
      return res.data.data;
    },
  });

  const isDirty = useMemo(() => {
    return (
      title !== issue.title ||
      description !== issue.description ||
      status !== issue.status ||
      priority !== issue.priority ||
      JSON.stringify(criteria) !== JSON.stringify(issue.acceptance_criteria ?? [])
    );
  }, [title, description, status, priority, criteria, issue]);

  const invalidateAll = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["issues", workspaceId] }),
      queryClient.invalidateQueries({ queryKey: ["issue", workspaceId, issue.id] }),
      queryClient.invalidateQueries({ queryKey: ["agent-runs", workspaceId] }),
      queryClient.invalidateQueries({
        queryKey: ["project-local-git-status", workspaceId, project.id],
      }),
    ]);
  };

  const updateMutation = useMutation({
    mutationFn: async () => {
      const res = await apiClient.patch<APIEnvelope<Issue>>(
        `/workspaces/${workspaceId}/issues/${issue.id}`,
        {
          title,
          description,
          status,
          priority,
          acceptance_criteria: criteria,
        },
      );
      return res.data.data;
    },
    onSuccess: async () => {
      await invalidateAll();
      setFeedback("Issue changes saved.");
      setEditingSpec(false);
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async () => {
      await apiClient.delete(`/workspaces/${workspaceId}/issues/${issue.id}`);
    },
    onSuccess: async () => {
      setDeleteConfirmOpen(false);
      await invalidateAll();
      onClose();
    },
  });

  const commentMutation = useMutation({
    mutationFn: async () => {
      await apiClient.post(
        `/workspaces/${workspaceId}/issues/${issue.id}/comments`,
        { body: commentBody },
      );
    },
    onSuccess: async () => {
      setCommentBody("");
      await invalidateAll();
    },
  });

  const runAgentMutation = useMutation({
    mutationFn: async () => {
      const normalized = normalizeRunnerModelAndEffort(
        runner,
        model,
        effort,
        modelsQuery.data,
      );
      const res = await apiClient.post<APIEnvelope<AgentRun>>(
        `/workspaces/${workspaceId}/issues/${issue.id}/agent-runs`,
        {
          runner_type: runner,
          execution_mode: executionMode,
          branch_mode: isLocalExecution ? branchMode : "new_branch",
          model: normalized.model,
          reasoning_effort: normalized.effort,
        },
      );
      return res.data.data;
    },
    onSuccess: async (run) => {
      setSelectedRunId(run.id);
      setActiveTab("runs");
      await invalidateAll();
      const modelLabel = run.model ? ` · ${run.model}` : "";
      const effortLabel = run.reasoning_effort ? ` [${run.reasoning_effort}]` : "";
      const branchModeLabel =
        run.branch_mode === "active_branch" ? " · Active Branch" : "";
      setFeedback(
        `Agent run queued (${formatRunnerLabel(run.runner_type)}${modelLabel}${effortLabel} via ${formatExecutionModeLabel(run.sandbox_provider)}${branchModeLabel}).`,
      );
    },
  });

  const cancelRunMutation = useMutation({
    mutationFn: async (runId: string) => {
      await apiClient.post(
        `/workspaces/${workspaceId}/agent-runs/${runId}/cancel`,
      );
    },
    onSuccess: async () => {
      await invalidateAll();
    },
  });

  const activeRun =
    agentRuns.find((r) => r.id === selectedRunId) ?? agentRuns[0] ?? null;
  const hasGitHubRepo = Boolean(project.repo_owner && project.repo_name);
  const completedCriteria = criteria.filter((c) => c.completed).length;
  const criteriaPct =
    criteria.length > 0
      ? Math.round((completedCriteria / criteria.length) * 100)
      : 0;

  const readyWorktreeRun = agentRuns.find(
    (r) =>
      r.sandbox_provider === "local_worktree" &&
      r.status === "succeeded" &&
      (Boolean(r.worktree_path) || r.branch_mode === "active_branch"),
  );
  const localGitStatus = localGitQuery.data;
  const activeBranchDisabled =
    isLocalExecution &&
    branchMode === "active_branch" &&
    Boolean(localGitStatus?.detached_head);

  const addCriterion = () => {
    const text = newCriterion.trim();
    if (!text) return;
    setCriteria((prev) => [
      ...prev,
      { id: crypto.randomUUID(), text, completed: false },
    ]);
    setNewCriterion("");
  };

  const copyIssueKey = async () => {
    await navigator.clipboard.writeText(issue.issue_key);
    setCopiedKey(true);
    setTimeout(() => setCopiedKey(false), 1500);
  };

  return (
    <div className="h-full flex flex-col bg-slate-50/50">
      {/* Sticky Drawer Header */}
      <div className="px-6 py-3.5 bg-white border-b border-slate-200 flex items-center justify-between gap-3 shrink-0">
        <div className="flex flex-wrap items-center gap-2 min-w-0">
          <button
            type="button"
            onClick={() => void copyIssueKey()}
            title="Copy issue key"
            className="inline-flex items-center gap-1.5 text-xs font-mono font-bold px-2.5 py-1 rounded-lg bg-slate-100 hover:bg-slate-200/80 text-slate-800 border border-slate-200/70 transition-colors cursor-pointer"
          >
            <span>{issue.issue_key}</span>
            {copiedKey ? (
              <CheckRounded sx={{ fontSize: 12, color: "#059669" }} />
            ) : (
              <ContentCopyRounded sx={{ fontSize: 11, color: "#64748b" }} />
            )}
          </button>

          <IssueStatusBadge status={status} />
          <PriorityBadge priority={priority} />

          {(issue.labels ?? []).map((label) => {
            const tone = getLabelTone(label);
            return (
              <span
                key={label}
                className="px-2 py-0.5 rounded-md text-[11px] font-semibold border"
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
        </div>

        <div className="flex items-center gap-1.5 shrink-0">
          <Button
            size="small"
            variant={isDirty ? "contained" : "outlined"}
            startIcon={<SaveRounded sx={{ fontSize: 15 }} />}
            onClick={() => updateMutation.mutate()}
            disabled={updateMutation.isPending || !isDirty}
          >
            {updateMutation.isPending
              ? "Saving..."
              : isDirty
                ? "Save Changes"
                : "Saved"}
          </Button>
          <Tooltip title="Delete issue">
            <IconButton
              size="small"
              color="error"
              onClick={() => setDeleteConfirmOpen(true)}
              disabled={deleteMutation.isPending}
            >
              <DeleteOutlineRounded fontSize="small" />
            </IconButton>
          </Tooltip>
          <IconButton size="small" onClick={onClose}>
            <CloseRounded fontSize="small" />
          </IconButton>
        </div>
      </div>

      {/* Control & Agent Dispatch Strip */}
      <div className="px-6 py-3 bg-white border-b border-slate-200/80 flex flex-wrap items-center justify-between gap-3 shrink-0">
        <div className="flex flex-wrap items-center gap-2">
          <FormControl size="small" sx={{ minWidth: 132 }}>
            <InputLabel>Status</InputLabel>
            <Select
              label="Status"
              value={status}
              onChange={(e) => setStatus(e.target.value as IssueStatus)}
            >
              <MenuItem value="backlog">Backlog</MenuItem>
              <MenuItem value="todo">Todo</MenuItem>
              <MenuItem value="in_progress">In Progress</MenuItem>
              <MenuItem value="in_review">In Review</MenuItem>
              <MenuItem value="done">Done</MenuItem>
            </Select>
          </FormControl>

          <FormControl size="small" sx={{ minWidth: 118 }}>
            <InputLabel>Priority</InputLabel>
            <Select
              label="Priority"
              value={priority}
              onChange={(e) => setPriority(e.target.value as IssuePriority)}
            >
              <MenuItem value="low">Low</MenuItem>
              <MenuItem value="medium">Medium</MenuItem>
              <MenuItem value="high">High</MenuItem>
              <MenuItem value="urgent">Urgent</MenuItem>
            </Select>
          </FormControl>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {project.execution_mode === "hybrid" ? (
            <Select
              size="small"
              value={executionMode}
              onChange={(e) =>
                setExecutionMode(e.target.value as RunExecutionMode)
              }
            >
              <MenuItem value="local_worktree">Local Worktree</MenuItem>
              <MenuItem value="github_docker">GitHub + Docker</MenuItem>
            </Select>
          ) : (
            <span className="px-2.5 py-1.5 rounded-lg bg-slate-100 border border-slate-200 text-xs font-medium text-slate-700">
              {formatExecutionModeLabel(project.execution_mode)}
            </span>
          )}

          <Select
            size="small"
            value={runner}
            onChange={(e) => {
              const nextRunner = e.target.value as RunnerType;
              setRunner(nextRunner);
              if (nextRunner === project.default_runner && nextRunner !== "mock") {
                const norm = normalizeRunnerModelAndEffort(
                  nextRunner,
                  project.default_model || "",
                  project.default_effort || "",
                  modelsQuery.data,
                );
                setModel(norm.model);
                setEffort(norm.effort);
              } else {
                setModel("");
                setEffort("");
              }
            }}
          >
            <MenuItem value="opencode">OpenCode</MenuItem>
            <MenuItem value="claude_code">Claude Code</MenuItem>
            <MenuItem value="codex">Codex</MenuItem>
            <MenuItem value="agy">Antigravity (agy)</MenuItem>
            <MenuItem value="mock">Mock</MenuItem>
          </Select>

          <ModelSelector
            runner={runner}
            value={model}
            onChange={(nextModel) => {
              setModel(nextModel);
              const supported = getSupportedEfforts(
                runner,
                nextModel,
                modelsQuery.data,
              );
              if (effort && !supported.includes(effort)) {
                setEffort("");
              }
            }}
            minWidth={220}
          />

          <EffortSelector
            runner={runner}
            model={model}
            value={effort}
            onChange={setEffort}
            minWidth={112}
          />

          <Button
            size="small"
            variant="contained"
            color="secondary"
            startIcon={<PlayArrowRounded />}
            onClick={() => runAgentMutation.mutate()}
            disabled={runAgentMutation.isPending || activeBranchDisabled}
            sx={{ px: 2, py: 0.9 }}
          >
            {runAgentMutation.isPending ? "Dispatching..." : "Run Agent"}
          </Button>
        </div>
      </div>

      {/* Local Git Active Branch & Strategy Strip */}
      {isLocalExecution && (
        <LocalGitBranchControl
          compact
          status={localGitStatus}
          loading={localGitQuery.isLoading || localGitQuery.isFetching}
          error={
            localGitQuery.isError
              ? extractErrorMessage(
                  localGitQuery.error,
                  "Failed to check active local branch",
                )
              : null
          }
          branchMode={branchMode}
          onBranchModeChange={setBranchMode}
          onCheck={() => {
            void localGitQuery.refetch();
          }}
          checkLabel="Refresh"
          disabled={runAgentMutation.isPending}
        />
      )}

      {/* Segmented Navigation Tabs */}
      <div className="px-6 pt-2.5 bg-white border-b border-slate-200 flex items-center justify-between gap-3 shrink-0">
        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={() => setActiveTab("overview")}
            className={`px-3.5 py-2 text-xs font-semibold border-b-2 transition-colors cursor-pointer flex items-center gap-2 ${
              activeTab === "overview"
                ? "border-blue-600 text-blue-600"
                : "border-transparent text-slate-500 hover:text-slate-800"
            }`}
          >
            <span>Specification &amp; Discussion</span>
            <span className="px-1.5 py-0.2 rounded-full bg-slate-100 text-slate-600 text-[10px]">
              {comments.length}
            </span>
          </button>

          <button
            type="button"
            onClick={() => setActiveTab("runs")}
            className={`px-3.5 py-2 text-xs font-semibold border-b-2 transition-colors cursor-pointer flex items-center gap-2 ${
              activeTab === "runs"
                ? "border-indigo-600 text-indigo-600"
                : "border-transparent text-slate-500 hover:text-slate-800"
            }`}
          >
            <TerminalRounded sx={{ fontSize: 15 }} />
            <span>Agent Runs &amp; Console</span>
            <span
              className={`px-1.5 py-0.2 rounded-full text-[10px] inline-flex items-center gap-1 ${
                hasLiveRun
                  ? "bg-indigo-100 text-indigo-700"
                  : "bg-slate-100 text-slate-600"
              }`}
            >
              {hasLiveRun && (
                <span className="w-1.5 h-1.5 rounded-full bg-indigo-600 animate-pulse" />
              )}
              {agentRuns.length}
            </span>
          </button>
        </div>

        <span className="text-[11px] text-slate-400 hidden sm:inline">
          Updated {formatDistanceToNow(new Date(issue.updated_at), { addSuffix: true })}
        </span>
      </div>

      {/* Scrollable Body */}
      <div className="flex-1 overflow-y-auto px-6 py-5 flex flex-col gap-5">
        {feedback && (
          <Alert severity="success" onClose={() => setFeedback(null)}>
            {feedback}
          </Alert>
        )}
        {(updateMutation.isError || runAgentMutation.isError) && (
          <Alert severity="error">
            {extractErrorMessage(
              updateMutation.error || runAgentMutation.error,
              "Action failed",
            )}
          </Alert>
        )}

        {/* Contextual Quick Banner on Overview tab if a run is active or ready for review */}
        {activeTab === "overview" && (hasLiveRun || readyWorktreeRun) && (
          <div
            className={`rounded-xl border px-4 py-3 flex flex-wrap items-center justify-between gap-3 ${
              hasLiveRun
                ? "bg-indigo-50/80 border-indigo-200 text-indigo-950"
                : "bg-emerald-50/80 border-emerald-200 text-emerald-950"
            }`}
          >
            <div className="flex items-center gap-2.5 min-w-0">
              {hasLiveRun ? (
                <SmartToyRounded sx={{ fontSize: 18, color: "#4f46e5" }} />
              ) : (
                <CheckCircleOutlineRounded sx={{ fontSize: 18, color: "#059669" }} />
              )}
              <div className="min-w-0">
                <p className="text-xs font-bold">
                  {hasLiveRun
                    ? "AI Agent execution in progress"
                    : readyWorktreeRun?.branch_mode === "active_branch"
                      ? "In-place local working tree changes ready"
                      : "Local worktree changes ready for review"}
                </p>
                <p className="text-[11px] opacity-80 font-mono truncate">
                  {hasLiveRun
                    ? `${formatRunnerLabel(activeRun?.runner_type ?? "")} • Live console streaming`
                    : readyWorktreeRun?.branch_name}
                </p>
              </div>
            </div>
            <Button
              size="small"
              variant="contained"
              color={hasLiveRun ? "secondary" : "success"}
              onClick={() => {
                if (readyWorktreeRun) setSelectedRunId(readyWorktreeRun.id);
                setActiveTab("runs");
              }}
            >
              {hasLiveRun
                ? "Watch Live Console"
                : readyWorktreeRun?.branch_mode === "active_branch"
                  ? "Inspect Diff"
                  : "Review & Merge"}
            </Button>
          </div>
        )}

        <div className={activeTab === "overview" ? "flex flex-col gap-5" : "hidden"}>
            {/* Editorial Title Input */}
            <div className="bg-white rounded-2xl border border-slate-200/90 p-5 shadow-xs flex flex-col gap-4">
              <input
                type="text"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                placeholder="Issue title..."
                className="w-full text-lg font-bold text-slate-900 bg-transparent border-b border-transparent hover:border-slate-200 focus:border-blue-500 focus:outline-none pb-1 transition-colors"
              />

              {issue.pr_url && (
                <div className="p-3.5 rounded-xl border border-amber-200 bg-amber-50/80 flex items-center justify-between gap-3">
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5 text-xs font-bold text-amber-900">
                      <AccountTreeRounded sx={{ fontSize: 15 }} />
                      Pull Request Linked
                    </div>
                    <p className="text-xs font-mono text-amber-800 truncate mt-0.5">
                      {issue.branch_name || "feature branch"}
                    </p>
                  </div>
                  <Button
                    size="small"
                    variant="outlined"
                    color="warning"
                    href={issue.pr_url}
                    target="_blank"
                    rel="noreferrer"
                    endIcon={<OpenInNewRounded sx={{ fontSize: 14 }} />}
                    sx={{ bgcolor: "white" }}
                  >
                    View PR
                  </Button>
                </div>
              )}

              {/* Specification with Edit / Preview Toggle */}
              <div>
                <div className="flex items-center justify-between mb-2">
                  <span className="text-xs font-bold uppercase tracking-wider text-slate-500">
                    Specification (Markdown)
                  </span>
                  <div className="inline-flex rounded-lg bg-slate-100 p-0.5 border border-slate-200/70">
                    <button
                      type="button"
                      onClick={() => setEditingSpec(false)}
                      className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-[11px] font-semibold transition-all cursor-pointer ${
                        !editingSpec
                          ? "bg-white text-slate-900 shadow-xs"
                          : "text-slate-500 hover:text-slate-700"
                      }`}
                    >
                      <VisibilityRounded sx={{ fontSize: 13 }} />
                      Preview
                    </button>
                    <button
                      type="button"
                      onClick={() => setEditingSpec(true)}
                      className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-[11px] font-semibold transition-all cursor-pointer ${
                        editingSpec
                          ? "bg-white text-slate-900 shadow-xs"
                          : "text-slate-500 hover:text-slate-700"
                      }`}
                    >
                      <EditRounded sx={{ fontSize: 13 }} />
                      Edit
                    </button>
                  </div>
                </div>

                {editingSpec ? (
                  <TextField
                    multiline
                    minRows={5}
                    fullWidth
                    placeholder="Write technical context, constraints, and expected behavior in Markdown..."
                    value={description}
                    onChange={(e) => setDescription(e.target.value)}
                  />
                ) : description.trim() ? (
                  <div
                    onDoubleClick={() => setEditingSpec(true)}
                    className="rounded-xl border border-slate-200/80 bg-slate-50/50 p-4"
                    title="Double-click to edit"
                  >
                    <MarkdownRenderer content={description} />
                  </div>
                ) : (
                  <button
                    type="button"
                    onClick={() => setEditingSpec(true)}
                    className="w-full rounded-xl border border-dashed border-slate-300 bg-slate-50/50 p-4 text-left text-xs text-slate-400 hover:border-blue-300 hover:text-slate-600 transition-colors cursor-pointer"
                  >
                    No specification written yet. Click to add technical details for the AI agent...
                  </button>
                )}
              </div>
            </div>

            {/* Acceptance Criteria Card */}
            <div className="bg-white rounded-2xl border border-slate-200/90 p-5 shadow-xs">
              <div className="flex items-center justify-between gap-2 mb-3">
                <div className="flex items-center gap-2">
                  <p className="text-xs font-bold uppercase tracking-wider text-slate-500">
                    Acceptance Criteria
                  </p>
                  {criteria.length > 0 && (
                    <span className="text-[11px] font-semibold text-slate-600 bg-slate-100 px-2 py-0.5 rounded-full">
                      {completedCriteria}/{criteria.length}
                    </span>
                  )}
                </div>
                {criteria.length > 0 && (
                  <span className="text-[11px] font-mono font-semibold text-emerald-600">
                    {criteriaPct}%
                  </span>
                )}
              </div>

              {criteria.length > 0 && (
                <div className="w-full h-1.5 rounded-full bg-slate-100 overflow-hidden mb-3">
                  <div
                    className="h-full rounded-full bg-emerald-500 transition-all duration-300"
                    style={{ width: `${criteriaPct}%` }}
                  />
                </div>
              )}

              <div className="flex flex-col gap-1.5 mb-3">
                {criteria.map((item) => (
                  <div
                    key={item.id}
                    className="group flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-xl bg-slate-50/80 hover:bg-slate-100/70 border border-slate-200/60 transition-colors"
                  >
                    <label className="flex items-center gap-2 text-sm text-slate-800 flex-1 cursor-pointer">
                      <Checkbox
                        size="small"
                        checked={item.completed}
                        onChange={(e) =>
                          setCriteria((prev) =>
                            prev.map((c) =>
                              c.id === item.id
                                ? { ...c, completed: e.target.checked }
                                : c,
                            ),
                          )
                        }
                        sx={{ p: 0.5 }}
                      />
                      <span
                        className={
                          item.completed ? "line-through text-slate-400" : ""
                        }
                      >
                        {item.text}
                      </span>
                    </label>
                    <IconButton
                      size="small"
                      className="opacity-60 group-hover:opacity-100"
                      onClick={() =>
                        setCriteria((prev) =>
                          prev.filter((c) => c.id !== item.id),
                        )
                      }
                    >
                      <CloseRounded sx={{ fontSize: 15 }} />
                    </IconButton>
                  </div>
                ))}
              </div>

              <div className="flex gap-2">
                <TextField
                  size="small"
                  fullWidth
                  placeholder="Add acceptance criterion..."
                  value={newCriterion}
                  onChange={(e) => setNewCriterion(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") {
                      e.preventDefault();
                      addCriterion();
                    }
                  }}
                />
                <Button
                  size="small"
                  variant="outlined"
                  startIcon={<AddRounded />}
                  onClick={addCriterion}
                >
                  Add
                </Button>
              </div>
            </div>

            {/* Discussion & Agent Notes */}
            <div className="bg-white rounded-2xl border border-slate-200/90 p-5 shadow-xs">
              <div className="flex items-center justify-between mb-3.5">
                <p className="text-xs font-bold uppercase tracking-wider text-slate-500">
                  Discussion &amp; Agent Notes ({comments.length})
                </p>
              </div>

              {comments.length === 0 ? (
                <div className="rounded-xl border border-dashed border-slate-200 bg-slate-50/60 p-5 text-center text-xs text-slate-400 mb-4">
                  No notes yet. Leave implementation guidance or run an AI agent to populate status notes.
                </div>
              ) : (
                <div className="flex flex-col gap-3 mb-4">
                  {comments.map((c) => {
                    const isAgent = c.author_type === "agent";
                    const displayAuthor =
                      isAgent && c.author_name.toLowerCase() === "ai agent"
                        ? "Kova Agent"
                        : c.author_name;
                    const initials = displayAuthor
                      .split(" ")
                      .map((p) => p[0])
                      .join("")
                      .slice(0, 2)
                      .toUpperCase();

                    return (
                      <div
                        key={c.id}
                        className={`rounded-2xl border p-4 transition-colors ${
                          isAgent
                            ? "bg-gradient-to-br from-indigo-50/70 via-white to-slate-50/70 border-indigo-200/80"
                            : "bg-slate-50/70 border-slate-200/80"
                        }`}
                      >
                        <div className="flex items-center justify-between gap-2 mb-2">
                          <div className="flex items-center gap-2.5">
                            {isAgent ? (
                              <div className="w-7 h-7 rounded-full bg-gradient-to-br from-indigo-500 to-blue-600 text-white flex items-center justify-center shadow-xs shrink-0">
                                <AutoAwesomeRounded sx={{ fontSize: 14 }} />
                              </div>
                            ) : (
                              <Avatar
                                sx={{
                                  width: 28,
                                  height: 28,
                                  fontSize: 11,
                                  fontWeight: 700,
                                  bgcolor: "#1e293b",
                                }}
                              >
                                {initials}
                              </Avatar>
                            )}
                            <div className="flex items-center gap-2">
                              <span className="text-xs font-bold text-slate-900">
                                {displayAuthor}
                              </span>
                              {isAgent && (
                                <span className="px-2 py-0.5 rounded-full text-[10px] font-semibold bg-indigo-100 text-indigo-700 border border-indigo-200/70">
                                  Automated
                                </span>
                              )}
                            </div>
                          </div>

                          <Tooltip
                            title={format(new Date(c.created_at), "PPpp")}
                          >
                            <span className="text-[11px] text-slate-400">
                              {formatDistanceToNow(new Date(c.created_at), {
                                addSuffix: true,
                              })}
                            </span>
                          </Tooltip>
                        </div>

                        <div className="pl-9">
                          <MarkdownRenderer content={c.body} compact />
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}

              {/* Unified Comment Composer */}
              <div className="rounded-xl border border-slate-200 bg-slate-50/60 focus-within:border-blue-400 focus-within:bg-white focus-within:ring-2 focus-within:ring-blue-100 transition-all overflow-hidden">
                <textarea
                  rows={3}
                  placeholder="Write a comment or guidance for the AI agent (Markdown supported)..."
                  value={commentBody}
                  onChange={(e) => setCommentBody(e.target.value)}
                  onKeyDown={(e) => {
                    if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
                      e.preventDefault();
                      if (commentBody.trim() && !commentMutation.isPending) {
                        commentMutation.mutate();
                      }
                    }
                  }}
                  className="w-full px-3.5 pt-3 pb-2 bg-transparent text-sm text-slate-800 placeholder:text-slate-400 focus:outline-none resize-y"
                />
                <div className="px-3 py-2 border-t border-slate-200/70 flex items-center justify-between gap-2 bg-white/70">
                  <span className="text-[11px] text-slate-400">
                    Markdown supported · <kbd className="font-mono">⌘/Ctrl+Enter</kbd> to post
                  </span>
                  <Button
                    size="small"
                    variant="contained"
                    endIcon={<SendRounded sx={{ fontSize: 14 }} />}
                    disabled={!commentBody.trim() || commentMutation.isPending}
                    onClick={() => commentMutation.mutate()}
                  >
                    {commentMutation.isPending ? "Posting..." : "Post Comment"}
                  </Button>
                </div>
              </div>
            </div>
        </div>

        {/* Agent Runs & Console Tab */}
        <div className={activeTab === "runs" ? "flex flex-col gap-4" : "hidden"}>
            {activeRun ? (
              <>
                <LocalRunReviewPanel
                  workspaceId={workspaceId}
                  run={activeRun}
                  hasGitHubRepo={hasGitHubRepo}
                  defaultBranch={project.default_branch}
                  onUpdated={invalidateAll}
                />

                {activeRun.error_message && (
                  <Alert severity="error">{activeRun.error_message}</Alert>
                )}

                <div className="rounded-2xl border border-slate-200/90 bg-white px-4 py-3 flex flex-wrap items-center justify-between gap-3 shadow-xs">
                  <div className="flex flex-wrap items-center gap-2.5">
                    <div className="w-7 h-7 rounded-lg bg-indigo-50 text-indigo-600 flex items-center justify-center">
                      <SmartToyRounded sx={{ fontSize: 16 }} />
                    </div>
                    <div>
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-xs font-bold text-slate-900">
                          {formatRunnerLabel(activeRun.runner_type)}
                        </span>
                        {activeRun.model && (
                          <span className="px-2 py-0.5 rounded-md bg-indigo-50 text-indigo-700 border border-indigo-200/70 font-mono text-[10.5px] font-semibold">
                            {activeRun.model}
                          </span>
                        )}
                        {activeRun.reasoning_effort && (
                          <span className="px-2 py-0.5 rounded-md bg-amber-50 text-amber-800 border border-amber-200/70 font-mono text-[10px] font-semibold uppercase">
                            {activeRun.reasoning_effort}
                          </span>
                        )}
                        <span className="px-2 py-0.5 rounded-md bg-slate-100 text-slate-600 text-[10.5px] font-medium">
                          {formatExecutionModeLabel(activeRun.sandbox_provider)}
                        </span>
                        {activeRun.branch_mode === "active_branch" && (
                          <span className="px-2 py-0.5 rounded-md bg-teal-50 text-teal-800 border border-teal-200/70 text-[10px] font-semibold">
                            In-Place
                          </span>
                        )}
                        <AgentRunStatusBadge status={activeRun.status} />
                      </div>
                      {activeRun.branch_name && (
                        <p className="text-[11px] font-mono text-slate-500 mt-0.5">
                          {activeRun.branch_name}
                        </p>
                      )}
                    </div>
                  </div>

                  <div className="flex items-center gap-3 text-xs text-slate-500">
                    {formatDuration(
                      activeRun.started_at || activeRun.created_at,
                      activeRun.finished_at,
                    ) && (
                      <span className="inline-flex items-center gap-1 font-mono bg-slate-100 px-2 py-1 rounded-md text-[11px] text-slate-700">
                        <ScheduleRounded sx={{ fontSize: 13 }} />
                        {formatDuration(
                          activeRun.started_at || activeRun.created_at,
                          activeRun.finished_at,
                        )}
                      </span>
                    )}
                    <span>
                      {formatDistanceToNow(new Date(activeRun.created_at), {
                        addSuffix: true,
                      })}
                    </span>
                  </div>
                </div>

                <LiveLogConsole
                  workspaceId={workspaceId}
                  runId={activeRun.id}
                  status={activeRun.status}
                  cancelling={cancelRunMutation.isPending}
                  onCancel={() => cancelRunMutation.mutate(activeRun.id)}
                  onTerminalEvent={() => {
                    void invalidateAll();
                  }}
                  maxHeightClass="max-h-96"
                />
              </>
            ) : (
              <div className="rounded-2xl border border-dashed border-slate-300 bg-white p-10 text-center flex flex-col items-center gap-2.5">
                <div className="w-11 h-11 rounded-2xl bg-indigo-50 text-indigo-600 flex items-center justify-center">
                  <SmartToyRounded />
                </div>
                <p className="text-sm font-bold text-slate-900">
                  No agent runs dispatched yet
                </p>
                <p className="text-xs text-slate-500 max-w-sm">
                  Choose a runner and execution mode in the bar above, then click{" "}
                  <strong>Run Agent</strong> to launch an isolated session.
                </p>
              </div>
            )}

            {/* Recent Agent Runs List */}
            <div className="bg-white rounded-2xl border border-slate-200/90 p-4 shadow-xs">
              <p className="text-xs font-bold uppercase tracking-wider text-slate-500 mb-3">
                Recent Agent Runs ({agentRuns.length})
              </p>
              {agentRuns.length === 0 ? (
                <p className="text-xs text-slate-400">
                  Run history for {issue.issue_key} will appear here.
                </p>
              ) : (
                <div className="flex flex-col gap-2">
                  {agentRuns.map((r) => {
                    const selected = activeRun?.id === r.id;
                    const duration = formatDuration(
                      r.started_at || r.created_at,
                      r.finished_at,
                    );
                    return (
                      <button
                        type="button"
                        key={r.id}
                        onClick={() => setSelectedRunId(r.id)}
                        className={`w-full text-left p-3 rounded-xl border flex flex-wrap items-center justify-between gap-2.5 transition-all cursor-pointer relative overflow-hidden ${
                          selected
                            ? "border-indigo-300 bg-indigo-50/50 shadow-xs"
                            : "border-slate-200 bg-white hover:border-slate-300 hover:bg-slate-50/60"
                        }`}
                      >
                        {selected && (
                          <span className="absolute left-0 top-0 bottom-0 w-1 bg-indigo-600" />
                        )}
                        <div className="flex items-center gap-2.5 min-w-0 pl-1">
                          <div
                            className={`w-7 h-7 rounded-lg flex items-center justify-center shrink-0 ${
                              selected
                                ? "bg-indigo-100 text-indigo-700"
                                : "bg-slate-100 text-slate-500"
                            }`}
                          >
                            <SmartToyRounded sx={{ fontSize: 15 }} />
                          </div>
                          <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <span className="text-xs font-bold text-slate-900">
                                {formatRunnerLabel(r.runner_type)}
                              </span>
                              {r.model && (
                                <span className="px-1.5 py-0.5 rounded bg-indigo-50 border border-indigo-200/70 font-mono text-[10px] font-semibold text-indigo-700">
                                  {r.model}
                                </span>
                              )}
                              {r.reasoning_effort && (
                                <span className="px-1.5 py-0.5 rounded bg-amber-50 border border-amber-200/70 font-mono text-[9.5px] font-semibold uppercase text-amber-800">
                                  {r.reasoning_effort}
                                </span>
                              )}
                              <span className="px-1.5 py-0.5 rounded bg-slate-100 border border-slate-200/70 text-[10px] font-medium text-slate-600">
                                {formatExecutionModeLabel(r.sandbox_provider)}
                              </span>
                              {r.branch_mode === "active_branch" && (
                                <span className="px-1.5 py-0.5 rounded bg-teal-50 border border-teal-200/70 text-[9.5px] font-semibold text-teal-800">
                                  In-Place
                                </span>
                              )}
                              {selected && (
                                <span className="px-1.5 py-0.5 rounded bg-indigo-600 text-white text-[9.5px] font-bold uppercase tracking-wide">
                                  Viewing
                                </span>
                              )}
                            </div>
                            <div className="flex flex-wrap items-center gap-2 text-[11px] text-slate-400 mt-0.5">
                              <span>
                                {formatDistanceToNow(new Date(r.created_at), {
                                  addSuffix: true,
                                })}
                              </span>
                              {duration && (
                                <span className="font-mono text-slate-500">
                                  · {duration}
                                </span>
                              )}
                              {r.branch_name && (
                                <span className="font-mono truncate max-w-[210px] text-slate-500">
                                  · {r.branch_name}
                                </span>
                              )}
                            </div>
                          </div>
                        </div>

                        <AgentRunStatusBadge status={r.status} />
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
        </div>
      </div>

      <ConfirmDialog
        open={deleteConfirmOpen}
        title={`Delete ${issue.issue_key}?`}
        description="This permanently deletes this issue, its acceptance criteria, comments, and agent run records."
        confirmLabel="Delete Issue"
        loading={deleteMutation.isPending}
        onClose={() => setDeleteConfirmOpen(false)}
        onConfirm={() => deleteMutation.mutate()}
      />
    </div>
  );
}
