import {
  AccountTreeRounded,
  CallMergeRounded,
  CheckCircleRounded,
  CheckRounded,
  ContentCopyRounded,
  DeleteSweepRounded,
  DifferenceRounded,
  FolderOpenRounded,
  GitHub,
  OpenInNewRounded,
} from "@mui/icons-material";
import {
  Alert,
  Button,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
} from "@mui/material";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { apiClient, extractErrorMessage } from "../../shared/api/client";
import type { AgentRun, AgentRunDiff, APIEnvelope } from "../../shared/api/types";
import ConfirmDialog from "../../shared/components/ConfirmDialog";
import DiffViewer, { DiffStatStrip } from "../../shared/components/DiffViewer";

type Props = {
  workspaceId: string;
  run: AgentRun;
  hasGitHubRepo: boolean;
  defaultBranch?: string;
  onUpdated: () => Promise<void> | void;
};

export default function LocalRunReviewPanel({
  workspaceId,
  run,
  hasGitHubRepo,
  defaultBranch,
  onUpdated,
}: Props) {
  const [diffOpen, setDiffOpen] = useState(false);
  const [discardOpen, setDiscardOpen] = useState(false);
  const [copiedBranch, setCopiedBranch] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const [actionFeedback, setActionFeedback] = useState<string | null>(null);

  const diffQuery = useQuery({
    queryKey: ["agent-run-diff", workspaceId, run.id],
    enabled: diffOpen,
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<AgentRunDiff>>(
        `/workspaces/${workspaceId}/agent-runs/${run.id}/diff`,
      );
      return res.data.data;
    },
  });

  const promoteMutation = useMutation({
    mutationFn: async () => {
      const res = await apiClient.post<APIEnvelope<AgentRun>>(
        `/workspaces/${workspaceId}/agent-runs/${run.id}/promote-pr`,
      );
      return res.data.data;
    },
    onSuccess: async (updated) => {
      setActionError(null);
      setActionFeedback(
        updated.pr_url
          ? `Pull Request opened: ${updated.pr_url}`
          : "Pushed branch and opened PR.",
      );
      await onUpdated();
    },
    onError: (err) =>
      setActionError(extractErrorMessage(err, "Failed to push and create PR")),
  });

  const mergeMutation = useMutation({
    mutationFn: async () => {
      const res = await apiClient.post<APIEnvelope<AgentRun>>(
        `/workspaces/${workspaceId}/agent-runs/${run.id}/merge-local`,
      );
      return res.data.data;
    },
    onSuccess: async () => {
      setActionError(null);
      setActionFeedback("Branch merged locally and issue marked Done.");
      await onUpdated();
    },
    onError: (err) =>
      setActionError(extractErrorMessage(err, "Failed to merge local branch")),
  });

  const cleanupMutation = useMutation({
    mutationFn: async () => {
      await apiClient.post(
        `/workspaces/${workspaceId}/agent-runs/${run.id}/cleanup`,
        { delete_branch: true },
      );
    },
    onSuccess: async () => {
      setDiscardOpen(false);
      setActionError(null);
      setActionFeedback("Local worktree and temporary branch cleaned up.");
      await onUpdated();
    },
    onError: (err) => {
      setDiscardOpen(false);
      setActionError(extractErrorMessage(err, "Failed to clean up worktree"));
    },
  });

  if (run.sandbox_provider !== "local_worktree" || run.status !== "succeeded") {
    return null;
  }

  const isInPlace = run.branch_mode === "active_branch";
  const hasWorktree = !isInPlace && Boolean(run.worktree_path);
  const canPromoteInPlacePR =
    isInPlace &&
    hasGitHubRepo &&
    !run.pr_url &&
    Boolean(run.branch_name) &&
    run.branch_name !== (defaultBranch || "main");
  const busy =
    promoteMutation.isPending ||
    mergeMutation.isPending ||
    cleanupMutation.isPending;

  const copyBranch = async () => {
    if (!run.branch_name) return;
    await navigator.clipboard.writeText(run.branch_name);
    setCopiedBranch(true);
    setTimeout(() => setCopiedBranch(false), 1500);
  };

  return (
    <div
      className={`rounded-2xl border p-4 flex flex-col gap-3 transition-colors ${
        hasWorktree || isInPlace
          ? "border-emerald-200 bg-gradient-to-br from-emerald-50/90 via-white to-emerald-50/40 shadow-xs"
          : "border-slate-200 bg-slate-50/70"
      }`}
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-2.5 min-w-0">
          <div
            className={`w-8 h-8 rounded-xl flex items-center justify-center shrink-0 mt-0.5 ${
              hasWorktree || isInPlace
                ? "bg-emerald-100 text-emerald-700"
                : "bg-slate-200/80 text-slate-600"
            }`}
          >
            <CheckCircleRounded sx={{ fontSize: 18 }} />
          </div>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <p
                className={`text-xs font-bold ${
                  hasWorktree || isInPlace ? "text-emerald-950" : "text-slate-800"
                }`}
              >
                {isInPlace
                  ? run.pr_url
                    ? "Active Branch Promoted to PR"
                    : "Active Branch Run Complete (In-Place)"
                  : hasWorktree
                    ? "Local Worktree Review Ready"
                    : run.pr_url
                      ? "Promoted to Pull Request"
                      : "Worktree Finalized & Cleaned Up"}
              </p>
              <span
                className={`px-2 py-0.5 rounded-full text-[10px] font-semibold ${
                  isInPlace
                    ? "bg-teal-100 text-teal-800"
                    : hasWorktree
                      ? "bg-emerald-100 text-emerald-800"
                      : "bg-slate-200/80 text-slate-600"
                }`}
              >
                {isInPlace
                  ? run.pr_url
                    ? "PR Opened"
                    : "Working Tree (Uncommitted)"
                  : hasWorktree
                    ? "Awaiting Review"
                    : "Closed"}
              </span>
            </div>

            <div className="flex flex-wrap items-center gap-1.5 mt-1">
              {run.branch_name && (
                <button
                  type="button"
                  onClick={() => void copyBranch()}
                  title="Copy branch name"
                  className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md bg-white border border-slate-200/90 hover:border-slate-300 text-[11px] font-mono text-slate-700 transition-colors cursor-pointer max-w-full"
                >
                  <AccountTreeRounded sx={{ fontSize: 12, color: "#059669" }} />
                  <span className="truncate">{run.branch_name}</span>
                  {copiedBranch ? (
                    <CheckRounded sx={{ fontSize: 12, color: "#059669" }} />
                  ) : (
                    <ContentCopyRounded sx={{ fontSize: 11, color: "#94a3b8" }} />
                  )}
                </button>
              )}

              {!isInPlace && run.base_branch && (
                <span className="px-2 py-0.5 rounded-md bg-white/80 border border-slate-200/70 text-[11px] font-mono text-slate-500">
                  base: {run.base_branch}
                </span>
              )}

              {isInPlace && (
                <span className="px-2 py-0.5 rounded-md bg-teal-50 border border-teal-200/80 text-[10.5px] font-semibold text-teal-800">
                  In-Place · Review &amp; commit manually
                </span>
              )}

              {hasWorktree && run.worktree_path && (
                <span
                  title={run.worktree_path}
                  className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-white/80 border border-slate-200/70 text-[11px] font-mono text-slate-500 max-w-xs truncate"
                >
                  <FolderOpenRounded sx={{ fontSize: 12 }} />
                  <span className="truncate">{run.worktree_path}</span>
                </span>
              )}
            </div>
          </div>
        </div>

        {run.pr_url && (
          <Button
            size="small"
            variant="outlined"
            href={run.pr_url}
            target="_blank"
            rel="noreferrer"
            endIcon={<OpenInNewRounded sx={{ fontSize: 13 }} />}
            sx={{ bgcolor: "white" }}
          >
            View PR
          </Button>
        )}
      </div>

      {run.diff_summary && <DiffStatStrip diffStat={run.diff_summary} />}

      {actionError && <Alert severity="error">{actionError}</Alert>}
      {actionFeedback && <Alert severity="success">{actionFeedback}</Alert>}

      <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5">
        <Button
          size="small"
          variant="outlined"
          startIcon={<DifferenceRounded sx={{ fontSize: 15 }} />}
          onClick={() => setDiffOpen(true)}
          sx={{ bgcolor: "white" }}
        >
          View Diff
        </Button>

        {canPromoteInPlacePR && (
          <Button
            size="small"
            variant="contained"
            startIcon={<GitHub sx={{ fontSize: 15 }} />}
            disabled={busy}
            onClick={() => promoteMutation.mutate()}
          >
            {promoteMutation.isPending ? "Pushing..." : "Push & Create PR"}
          </Button>
        )}

        {hasWorktree && (
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="small"
              variant="outlined"
              color="error"
              startIcon={<DeleteSweepRounded sx={{ fontSize: 15 }} />}
              disabled={busy}
              onClick={() => setDiscardOpen(true)}
              sx={{ bgcolor: "white" }}
            >
              Discard
            </Button>

            {hasGitHubRepo && !run.pr_url && (
              <Button
                size="small"
                variant="contained"
                startIcon={<GitHub sx={{ fontSize: 15 }} />}
                disabled={busy}
                onClick={() => promoteMutation.mutate()}
              >
                {promoteMutation.isPending ? "Pushing..." : "Push & Create PR"}
              </Button>
            )}

            <Button
              size="small"
              variant="contained"
              color="success"
              startIcon={<CallMergeRounded sx={{ fontSize: 15 }} />}
              disabled={busy}
              onClick={() => mergeMutation.mutate()}
            >
              {mergeMutation.isPending
                ? "Merging..."
                : run.base_branch
                  ? `Merge into ${run.base_branch}`
                  : "Merge Local"}
            </Button>
          </div>
        )}
      </div>

      <Dialog
        open={diffOpen}
        onClose={() => setDiffOpen(false)}
        fullWidth
        maxWidth="md"
      >
        <DialogTitle className="flex items-center justify-between gap-2 border-b border-slate-100">
          <div className="min-w-0">
            <p className="text-sm font-bold text-slate-900">Git Diff Inspector</p>
            <p className="text-xs font-mono text-slate-500 truncate mt-0.5">
              {run.branch_name}
            </p>
          </div>
        </DialogTitle>
        <DialogContent sx={{ pt: 2.5 }}>
          {diffQuery.isLoading ? (
            <div className="py-10 flex justify-center">
              <CircularProgress size={26} />
            </div>
          ) : diffQuery.isError ? (
            <Alert severity="error">
              {extractErrorMessage(diffQuery.error, "Failed to load git diff")}
            </Alert>
          ) : (
            <div className="flex flex-col gap-3">
              {diffQuery.data?.diff_stat && (
                <DiffStatStrip diffStat={diffQuery.data.diff_stat} />
              )}
              <DiffViewer patch={diffQuery.data?.patch ?? ""} />
            </div>
          )}
        </DialogContent>
        <DialogActions sx={{ px: 3, pb: 2 }}>
          <Button onClick={() => setDiffOpen(false)}>Close</Button>
        </DialogActions>
      </Dialog>

      <ConfirmDialog
        open={discardOpen}
        title="Discard local worktree?"
        description={`This will remove the temporary worktree and delete local branch "${run.branch_name}". Any unmerged commits on this branch will be lost.`}
        confirmLabel="Discard Worktree"
        loading={cleanupMutation.isPending}
        onClose={() => setDiscardOpen(false)}
        onConfirm={() => cleanupMutation.mutate()}
      />
    </div>
  );
}
