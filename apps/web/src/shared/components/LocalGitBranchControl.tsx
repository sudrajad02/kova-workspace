import {
  AccountTreeRounded,
  CheckCircleOutlineRounded,
  RefreshRounded,
  WarningAmberRounded,
} from "@mui/icons-material";
import {
  Button,
  CircularProgress,
  FormControl,
  FormHelperText,
  InputLabel,
  MenuItem,
  Select,
} from "@mui/material";
import type { LocalBranchMode, LocalRepoGitStatus } from "../api/types";

type Props = {
  status?: LocalRepoGitStatus | null;
  loading?: boolean;
  error?: string | null;
  branchMode: LocalBranchMode;
  onBranchModeChange: (mode: LocalBranchMode) => void;
  onCheck?: () => void;
  checkLabel?: string;
  compact?: boolean;
  disabled?: boolean;
};

export default function LocalGitBranchControl({
  status,
  loading = false,
  error = null,
  branchMode,
  onBranchModeChange,
  onCheck,
  checkLabel = "Check Branch",
  compact = false,
  disabled = false,
}: Props) {
  const isDetached = Boolean(status?.valid && status.detached_head);
  const activeBranch = status?.valid && !status.detached_head ? status.active_branch : "";

  const newBranchLabel = activeBranch
    ? `Create new branch (from ${activeBranch})`
    : "Create new branch (from active branch)";
  const activeBranchLabel = activeBranch
    ? `Use active branch (${activeBranch})`
    : "Use active branch directly (in-place)";

  const statusChips = (
    <div className="flex flex-wrap items-center gap-1.5 min-w-0">
      {loading ? (
        <span className="inline-flex items-center gap-1.5 text-xs text-slate-500">
          <CircularProgress size={13} />
          Checking active branch...
        </span>
      ) : error ? (
        <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-rose-50 border border-rose-200 text-[11px] text-rose-700">
          <WarningAmberRounded sx={{ fontSize: 13 }} />
          {error}
        </span>
      ) : status ? (
        status.valid ? (
          <>
            {status.detached_head ? (
              <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-amber-50 border border-amber-200 text-[11px] font-semibold text-amber-800">
                <WarningAmberRounded sx={{ fontSize: 13 }} />
                Detached HEAD{status.head_sha ? ` (${status.head_sha})` : ""}
              </span>
            ) : (
              <span className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md bg-emerald-50 border border-emerald-200 text-[11px] font-mono font-semibold text-emerald-800 max-w-full">
                <AccountTreeRounded sx={{ fontSize: 13, color: "#059669" }} />
                <span className="truncate">{status.active_branch}</span>
                {status.head_sha && (
                  <span className="text-emerald-600/80 font-normal">
                    @{status.head_sha}
                  </span>
                )}
              </span>
            )}

            {status.is_dirty ? (
              <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-amber-50 border border-amber-200 text-[11px] font-medium text-amber-800">
                {status.dirty_files_count} uncommitted{" "}
                {status.dirty_files_count === 1 ? "file" : "files"}
              </span>
            ) : (
              <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-slate-100 border border-slate-200/80 text-[11px] font-medium text-slate-600">
                <CheckCircleOutlineRounded sx={{ fontSize: 12, color: "#059669" }} />
                Clean tree
              </span>
            )}
          </>
        ) : (
          <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-amber-50 border border-amber-200 text-[11px] text-amber-800">
            <WarningAmberRounded sx={{ fontSize: 13 }} />
            {status.error || "Unable to inspect local git repository"}
          </span>
        )
      ) : (
        <span className="text-[11px] text-slate-400">
          Click Check Branch to inspect the active branch of this local repo.
        </span>
      )}
    </div>
  );

  if (compact) {
    return (
      <div className="px-6 py-2 bg-slate-50/90 border-b border-slate-200/80 flex flex-wrap items-center justify-between gap-2.5 shrink-0">
        <div className="flex flex-wrap items-center gap-2 min-w-0">
          <span className="text-[11px] font-bold uppercase tracking-wider text-slate-500">
            Local Git
          </span>
          {statusChips}
          {onCheck && (
            <Button
              size="small"
              variant="text"
              startIcon={<RefreshRounded sx={{ fontSize: 14 }} />}
              onClick={onCheck}
              disabled={loading || disabled}
              sx={{ minWidth: 0, px: 1, py: 0.25, fontSize: "0.72rem" }}
            >
              {checkLabel}
            </Button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Select
            size="small"
            value={branchMode}
            disabled={disabled}
            onChange={(e) => onBranchModeChange(e.target.value as LocalBranchMode)}
            sx={{ minWidth: 230, bgcolor: "white", fontSize: "0.78rem" }}
          >
            <MenuItem value="new_branch">{newBranchLabel}</MenuItem>
            <MenuItem value="active_branch" disabled={isDetached}>
              {activeBranchLabel}
            </MenuItem>
          </Select>

          <span className="text-[11px] text-slate-500">
            {branchMode === "active_branch"
              ? isDetached
                ? "Detached HEAD: switch to a branch first."
                : "In-place, no auto-commit."
              : "Isolated worktree + auto-commit."}
          </span>
        </div>
      </div>
    );
  }

  return (
    <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-3 flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0 flex-1">{statusChips}</div>
        {onCheck && (
          <Button
            size="small"
            variant="outlined"
            startIcon={<RefreshRounded sx={{ fontSize: 15 }} />}
            onClick={onCheck}
            disabled={loading || disabled}
            sx={{ bgcolor: "white", flexShrink: 0 }}
          >
            {loading ? "Checking..." : checkLabel}
          </Button>
        )}
      </div>

      <FormControl fullWidth size="small" disabled={disabled}>
        <InputLabel>Local Branch Strategy</InputLabel>
        <Select
          label="Local Branch Strategy"
          value={branchMode}
          onChange={(e) => onBranchModeChange(e.target.value as LocalBranchMode)}
          sx={{ bgcolor: "white" }}
        >
          <MenuItem value="new_branch">{newBranchLabel}</MenuItem>
          <MenuItem value="active_branch">{activeBranchLabel}</MenuItem>
        </Select>
        <FormHelperText>
          {branchMode === "active_branch"
            ? "Runs directly inside local_repo_path on the checked-out branch without auto-committing. Changes stay in your working tree for manual review."
            : "Creates an isolated git worktree and a new branch starting from the currently checked-out branch, then auto-commits on completion."}
        </FormHelperText>
      </FormControl>
    </div>
  );
}
