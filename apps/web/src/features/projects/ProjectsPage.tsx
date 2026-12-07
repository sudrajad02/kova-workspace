import {
  AddRounded,
  BoltRounded,
  CheckCircleRounded,
  DeleteOutlineRounded,
  EditRounded,
  FolderRounded,
  GitHub,
  OpenInNewRounded,
  SmartToyRounded,
} from "@mui/icons-material";
import {
  Alert,
  Button,
  Card,
  CardContent,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  FormControl,
  FormControlLabel,
  IconButton,
  InputLabel,
  MenuItem,
  Select,
  Switch,
  TextField,
  Tooltip,
} from "@mui/material";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { apiClient, extractErrorMessage } from "../../shared/api/client";
import type {
  APIEnvelope,
  ExecutionMode,
  LocalBranchMode,
  LocalRepoGitStatus,
  Project,
  RunnerType,
} from "../../shared/api/types";
import ConfirmDialog from "../../shared/components/ConfirmDialog";
import EffortSelector from "../../shared/components/EffortSelector";
import LocalGitBranchControl from "../../shared/components/LocalGitBranchControl";
import ModelSelector from "../../shared/components/ModelSelector";
import {
  normalizeRunnerModelAndEffort,
  supportsReasoningEffort,
} from "../../shared/constants/models";
import { useRunnerModels } from "../../shared/hooks/useRunnerModels";
import {
  formatBranchModeLabel,
  formatExecutionModeLabel,
  formatRunnerLabel,
} from "../../shared/utils/format";
import { useWorkspace } from "../workspaces/WorkspaceContext";

type ProjectFormState = {
  key: string;
  name: string;
  description: string;
  repo_owner: string;
  repo_name: string;
  default_branch: string;
  default_runner: RunnerType;
  default_model: string;
  default_effort: string;
  agent_instructions: string;
  execution_mode: ExecutionMode;
  local_repo_path: string;
  local_branch_mode: LocalBranchMode;
  auto_dispatch_on_todo: boolean;
};

const emptyForm: ProjectFormState = {
  key: "",
  name: "",
  description: "",
  repo_owner: "",
  repo_name: "",
  default_branch: "main",
  default_runner: "opencode",
  default_model: "",
  default_effort: "",
  agent_instructions: "",
  execution_mode: "hybrid",
  local_repo_path: "",
  local_branch_mode: "new_branch",
  auto_dispatch_on_todo: false,
};

export default function ProjectsPage() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const {
    activeWorkspace,
    projects,
    activeProject,
    setActiveProjectId,
    loadingProjects,
  } = useWorkspace();

  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<Project | null>(null);
  const [deletingProject, setDeletingProject] = useState<Project | null>(null);
  const [form, setForm] = useState<ProjectFormState>(emptyForm);
  const [error, setError] = useState<string | null>(null);
  const [localRepoStatus, setLocalRepoStatus] =
    useState<LocalRepoGitStatus | null>(null);
  const [inspectError, setInspectError] = useState<string | null>(null);

  const modelsQuery = useRunnerModels();

  const inspectRepoMutation = useMutation({
    mutationFn: async (repoPath: string) => {
      if (!activeWorkspace) throw new Error("No active workspace");
      const res = await apiClient.post<APIEnvelope<LocalRepoGitStatus>>(
        `/workspaces/${activeWorkspace.id}/projects/inspect-local-repo`,
        { local_repo_path: repoPath },
      );
      return res.data.data;
    },
    onSuccess: (status) => {
      setInspectError(null);
      setLocalRepoStatus(status);
    },
    onError: (err) => {
      setLocalRepoStatus(null);
      setInspectError(extractErrorMessage(err, "Failed to inspect local repo"));
    },
  });

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!activeWorkspace) throw new Error("No active workspace");
      const normalized = normalizeRunnerModelAndEffort(
        form.default_runner,
        form.default_model,
        form.default_effort,
        modelsQuery.data,
      );
      const branchMode: LocalBranchMode =
        form.execution_mode === "github_docker"
          ? "new_branch"
          : form.local_branch_mode;
      if (editing) {
        const res = await apiClient.patch<APIEnvelope<Project>>(
          `/workspaces/${activeWorkspace.id}/projects/${editing.id}`,
          {
            name: form.name,
            description: form.description,
            repo_owner: form.repo_owner,
            repo_name: form.repo_name,
            default_branch: form.default_branch,
            default_runner: form.default_runner,
            default_model: normalized.model,
            default_effort: normalized.effort,
            agent_instructions: form.agent_instructions,
            execution_mode: form.execution_mode,
            local_repo_path: form.local_repo_path,
            local_branch_mode: branchMode,
            auto_dispatch_on_todo: form.auto_dispatch_on_todo,
          },
        );
        return res.data.data;
      }
      const res = await apiClient.post<APIEnvelope<Project>>(
        `/workspaces/${activeWorkspace.id}/projects`,
        {
          ...form,
          default_model: normalized.model,
          default_effort: normalized.effort,
          local_branch_mode: branchMode,
        },
      );
      return res.data.data;
    },
    onSuccess: async (proj) => {
      await queryClient.invalidateQueries({
        queryKey: ["projects", activeWorkspace?.id],
      });
      await queryClient.invalidateQueries({
        queryKey: ["project-local-git-status", activeWorkspace?.id, proj.id],
      });
      setActiveProjectId(proj.id);
      setDialogOpen(false);
      setEditing(null);
      setForm(emptyForm);
      setLocalRepoStatus(null);
      setInspectError(null);
    },
    onError: (err) => setError(extractErrorMessage(err, "Failed to save project")),
  });

  const deleteMutation = useMutation({
    mutationFn: async (projectId: string) => {
      if (!activeWorkspace) return;
      await apiClient.delete(
        `/workspaces/${activeWorkspace.id}/projects/${projectId}`,
      );
    },
    onSuccess: async () => {
      setDeletingProject(null);
      await queryClient.invalidateQueries({
        queryKey: ["projects", activeWorkspace?.id],
      });
    },
  });

  const openCreate = () => {
    setEditing(null);
    setForm(emptyForm);
    setError(null);
    setLocalRepoStatus(null);
    setInspectError(null);
    setDialogOpen(true);
  };

  const openEdit = (p: Project) => {
    const normalized = normalizeRunnerModelAndEffort(
      p.default_runner,
      p.default_model ?? "",
      p.default_effort ?? "",
      modelsQuery.data,
    );
    setEditing(p);
    setForm({
      key: p.key,
      name: p.name,
      description: p.description,
      repo_owner: p.repo_owner,
      repo_name: p.repo_name,
      default_branch: p.default_branch,
      default_runner: p.default_runner,
      default_model: normalized.model,
      default_effort: normalized.effort,
      agent_instructions: p.agent_instructions,
      execution_mode: p.execution_mode,
      local_repo_path: p.local_repo_path,
      local_branch_mode: p.local_branch_mode || "new_branch",
      auto_dispatch_on_todo: p.auto_dispatch_on_todo,
    });
    setError(null);
    setLocalRepoStatus(null);
    setInspectError(null);
    setDialogOpen(true);
    if (p.execution_mode !== "github_docker" && p.local_repo_path.trim()) {
      inspectRepoMutation.mutate(p.local_repo_path.trim());
    }
  };

  return (
    <div className="p-6 max-w-6xl mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-4 mb-6">
        <div>
          <h1 className="text-2xl font-extrabold text-slate-900 tracking-tight">
            Projects
          </h1>
          <p className="text-sm text-slate-500 mt-1">
            Bind each project to a GitHub repository or local git repo and configure AI agent instructions.
          </p>
        </div>
        <Button
          variant="contained"
          startIcon={<AddRounded />}
          onClick={openCreate}
          disabled={!activeWorkspace}
        >
          New Project
        </Button>
      </div>

      {!loadingProjects && projects.length === 0 ? (
        <div className="bg-white border border-slate-200 rounded-3xl p-12 text-center flex flex-col items-center gap-3 shadow-xs">
          <img
            src="/assets/empty-state.svg"
            alt="No projects"
            className="w-36 mb-2"
          />
          <h2 className="text-lg font-bold text-slate-900">
            No projects in this workspace yet
          </h2>
          <p className="text-sm text-slate-500 max-w-md">
            Create your first project with a short key (like TF) and optional GitHub repository so issues and MCP agents can target it.
          </p>
          <Button variant="contained" onClick={openCreate} sx={{ mt: 1 }}>
            Create Project
          </Button>
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          {projects.map((p) => {
            const isActive = activeProject?.id === p.id;
            return (
              <Card
                key={p.id}
                variant="outlined"
                sx={{
                  borderRadius: 3.5,
                  borderColor: isActive ? "#60a5fa" : "divider",
                  boxShadow: isActive
                    ? "0 0 0 3px rgba(59, 130, 246, 0.08), 0 4px 12px rgba(15, 23, 42, 0.05)"
                    : undefined,
                  display: "flex",
                  flexDirection: "column",
                  transition: "all 0.18s ease",
                  "&:hover": {
                    borderColor: isActive ? "#3b82f6" : "#cbd5e1",
                    boxShadow: "0 6px 16px rgba(15, 23, 42, 0.06)",
                  },
                }}
              >
                <CardContent className="flex-1 flex flex-col gap-3.5" sx={{ p: 2.5 }}>
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="flex items-center gap-2 mb-1.5">
                        <span className="px-2 py-0.5 rounded-md bg-blue-600 text-white font-mono text-[11px] font-bold">
                          {p.key}
                        </span>
                        {isActive && (
                          <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-blue-50 text-blue-700 border border-blue-200 text-[10px] font-bold">
                            <CheckCircleRounded sx={{ fontSize: 12 }} />
                            Active
                          </span>
                        )}
                      </div>
                      <h3 className="text-base font-bold text-slate-900 truncate">
                        {p.name}
                      </h3>
                    </div>
                    <div className="flex items-center shrink-0">
                      <Tooltip title="Edit project">
                        <IconButton size="small" onClick={() => openEdit(p)}>
                          <EditRounded fontSize="small" />
                        </IconButton>
                      </Tooltip>
                      <Tooltip title="Delete project">
                        <IconButton
                          size="small"
                          color="error"
                          onClick={() => setDeletingProject(p)}
                        >
                          <DeleteOutlineRounded fontSize="small" />
                        </IconButton>
                      </Tooltip>
                    </div>
                  </div>

                  <p className="text-xs text-slate-500 line-clamp-2 min-h-8 leading-relaxed">
                    {p.description || "No description provided."}
                  </p>

                  <div className="flex flex-col gap-1.5 text-xs text-slate-600 bg-slate-50/80 border border-slate-200/70 rounded-xl p-2.5">
                    <div className="flex items-center gap-1.5 min-w-0">
                      <GitHub sx={{ fontSize: 14, color: "#475569" }} />
                      {p.repo_owner && p.repo_name ? (
                        <a
                          href={`https://github.com/${p.repo_owner}/${p.repo_name}`}
                          target="_blank"
                          rel="noreferrer"
                          className="font-mono text-[11.5px] text-slate-700 hover:text-blue-600 truncate"
                        >
                          {p.repo_owner}/{p.repo_name}{" "}
                          <span className="text-slate-400">
                            ({p.default_branch || "main"})
                          </span>
                        </a>
                      ) : (
                        <span className="text-slate-400">No GitHub repo linked</span>
                      )}
                    </div>

                    {p.local_repo_path && (
                      <div className="flex items-center gap-1.5 min-w-0">
                        <FolderRounded sx={{ fontSize: 14, color: "#475569" }} />
                        <span
                          className="font-mono text-[11px] text-slate-600 truncate"
                          title={p.local_repo_path}
                        >
                          {p.local_repo_path}
                        </span>
                      </div>
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-indigo-50 text-indigo-700 border border-indigo-200/70 text-[11px] font-semibold">
                      <SmartToyRounded sx={{ fontSize: 12 }} />
                      {formatRunnerLabel(p.default_runner)}
                    </span>
                    {p.default_model && (
                      <span className="px-2 py-0.5 rounded-md bg-slate-100 border border-slate-200/80 font-mono text-[10.5px] font-medium text-slate-700">
                        {p.default_model}
                      </span>
                    )}
                    {p.default_effort && (
                      <span className="px-2 py-0.5 rounded-md bg-amber-50 border border-amber-200/80 font-mono text-[10px] font-semibold uppercase text-amber-800">
                        {p.default_effort}
                      </span>
                    )}
                    <span className="px-2 py-0.5 rounded-md bg-slate-100 text-slate-700 text-[11px] font-medium">
                      {formatExecutionModeLabel(p.execution_mode)}
                    </span>
                    {p.execution_mode !== "github_docker" &&
                      p.local_branch_mode === "active_branch" && (
                        <span className="px-2 py-0.5 rounded-md bg-teal-50 text-teal-800 border border-teal-200/70 text-[10.5px] font-semibold">
                          {formatBranchModeLabel(p.local_branch_mode)}
                        </span>
                      )}
                    {p.auto_dispatch_on_todo && (
                      <span className="inline-flex items-center gap-0.5 px-2 py-0.5 rounded-md bg-emerald-50 text-emerald-700 border border-emerald-200/70 text-[10.5px] font-semibold">
                        <BoltRounded sx={{ fontSize: 12 }} />
                        Auto
                      </span>
                    )}
                  </div>

                  <div className="pt-2.5 mt-auto border-t border-slate-100 flex items-center justify-between gap-2">
                    <span className="text-xs font-medium text-slate-400">
                      {p.issue_seq} {p.issue_seq === 1 ? "issue" : "issues"} created
                    </span>
                    <Button
                      size="small"
                      variant={isActive ? "contained" : "outlined"}
                      endIcon={<OpenInNewRounded sx={{ fontSize: 14 }} />}
                      onClick={() => {
                        setActiveProjectId(p.id);
                        navigate("/app/board");
                      }}
                    >
                      Open Board
                    </Button>
                  </div>
                </CardContent>
              </Card>
            );
          })}
        </div>
      )}

      <Dialog
        open={dialogOpen}
        onClose={() => setDialogOpen(false)}
        fullWidth
        maxWidth="sm"
      >
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setError(null);
            saveMutation.mutate();
          }}
        >
          <DialogTitle className="border-b border-slate-100 font-bold">
            {editing ? `Edit Project (${editing.key})` : "Create Project"}
          </DialogTitle>
          <DialogContent className="flex flex-col gap-4" sx={{ pt: 2.5 }}>
            {error && <Alert severity="error">{error}</Alert>}

            <div>
              <p className="text-[11px] font-bold uppercase tracking-wider text-slate-400 mb-2">
                Project Identity
              </p>
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <TextField
                  label="Key"
                  placeholder="TF"
                  required
                  disabled={Boolean(editing)}
                  value={form.key}
                  onChange={(e) =>
                    setForm((f) => ({ ...f, key: e.target.value.toUpperCase() }))
                  }
                  helperText="2-16 uppercase chars"
                />
                <TextField
                  className="sm:col-span-2"
                  label="Project Name"
                  placeholder="Kova Core"
                  required
                  value={form.name}
                  onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                />
              </div>

              <TextField
                label="Description"
                multiline
                minRows={2}
                fullWidth
                sx={{ mt: 2 }}
                value={form.description}
                onChange={(e) =>
                  setForm((f) => ({ ...f, description: e.target.value }))
                }
              />
            </div>

            <Divider />

            <div>
              <p className="text-[11px] font-bold uppercase tracking-wider text-slate-400 mb-2">
                Repository &amp; Local Worktree
              </p>
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <TextField
                  label="GitHub Owner / Org"
                  placeholder="acme-org"
                  value={form.repo_owner}
                  onChange={(e) =>
                    setForm((f) => ({ ...f, repo_owner: e.target.value }))
                  }
                />
                <TextField
                  label="Repository Name"
                  placeholder="backend-api"
                  value={form.repo_name}
                  onChange={(e) =>
                    setForm((f) => ({ ...f, repo_name: e.target.value }))
                  }
                />
                <TextField
                  label="Default Branch"
                  placeholder="main"
                  value={form.default_branch}
                  onChange={(e) =>
                    setForm((f) => ({ ...f, default_branch: e.target.value }))
                  }
                />
              </div>

              {form.execution_mode !== "github_docker" && (
                <div className="mt-3 flex flex-col gap-3">
                  <TextField
                    label="Local Git Repository Path"
                    placeholder="/home/angg/Projects/my-repo"
                    fullWidth
                    value={form.local_repo_path}
                    onChange={(e) => {
                      const nextPath = e.target.value;
                      setForm((f) => ({ ...f, local_repo_path: nextPath }));
                      setLocalRepoStatus(null);
                      setInspectError(null);
                    }}
                    helperText="Absolute path to a local git repository within LOCAL_REPO_ALLOWED_ROOTS"
                  />

                  <LocalGitBranchControl
                    status={localRepoStatus}
                    loading={inspectRepoMutation.isPending}
                    error={inspectError}
                    branchMode={form.local_branch_mode}
                    onBranchModeChange={(mode) =>
                      setForm((f) => ({ ...f, local_branch_mode: mode }))
                    }
                    onCheck={
                      form.local_repo_path.trim()
                        ? () =>
                            inspectRepoMutation.mutate(form.local_repo_path.trim())
                        : undefined
                    }
                  />
                </div>
              )}
            </div>

            <Divider />

            <div>
              <p className="text-[11px] font-bold uppercase tracking-wider text-slate-400 mb-2">
                Agent Orchestration
              </p>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <FormControl fullWidth size="small">
                  <InputLabel>Execution Mode</InputLabel>
                  <Select
                    label="Execution Mode"
                    value={form.execution_mode}
                    onChange={(e) =>
                      setForm((f) => ({
                        ...f,
                        execution_mode: e.target.value as ExecutionMode,
                      }))
                    }
                  >
                    <MenuItem value="hybrid">Hybrid (Local Worktree + GitHub Docker)</MenuItem>
                    <MenuItem value="local_worktree">Local Git Worktree Only</MenuItem>
                    <MenuItem value="github_docker">GitHub + Docker Sandbox Only</MenuItem>
                  </Select>
                </FormControl>

                <FormControl fullWidth size="small">
                  <InputLabel>Default Agent Runner</InputLabel>
                  <Select
                    label="Default Agent Runner"
                    value={form.default_runner}
                    onChange={(e) => {
                      const nextRunner = e.target.value as RunnerType;
                      setForm((f) => ({
                        ...f,
                        default_runner: nextRunner,
                        default_model:
                          nextRunner === f.default_runner && nextRunner !== "mock"
                            ? f.default_model
                            : "",
                        default_effort:
                          nextRunner === f.default_runner &&
                          supportsReasoningEffort(nextRunner)
                            ? f.default_effort
                            : "",
                      }));
                    }}
                  >
                    <MenuItem value="opencode">OpenCode CLI</MenuItem>
                    <MenuItem value="claude_code">Claude Code CLI</MenuItem>
                    <MenuItem value="codex">Codex CLI</MenuItem>
                    <MenuItem value="agy">Antigravity CLI (agy)</MenuItem>
                    <MenuItem value="mock">Mock Runner (Dev/Test)</MenuItem>
                  </Select>
                </FormControl>
              </div>

              <div className="mt-3 grid grid-cols-1 sm:grid-cols-[1fr_140px] gap-3 items-start">
                <ModelSelector
                  runner={form.default_runner}
                  value={form.default_model}
                  onChange={(nextModel) =>
                    setForm((f) => {
                      const next = normalizeRunnerModelAndEffort(
                        f.default_runner,
                        nextModel,
                        f.default_effort,
                        modelsQuery.data,
                      );
                      return {
                        ...f,
                        default_model: next.model,
                        default_effort: next.effort,
                      };
                    })
                  }
                  label="Default Model (Optional)"
                  placeholder="CLI Default — or choose/type a model ID"
                  helperText="Empty uses the CLI default model."
                  fullWidth
                />

                <EffortSelector
                  runner={form.default_runner}
                  model={form.default_model}
                  value={form.default_effort}
                  onChange={(nextEffort) =>
                    setForm((f) => ({ ...f, default_effort: nextEffort }))
                  }
                  label="Default Effort"
                  fullWidth
                />
              </div>

              <FormControlLabel
                sx={{ mt: 1.5 }}
                control={
                  <Switch
                    checked={form.auto_dispatch_on_todo}
                    onChange={(e) =>
                      setForm((f) => ({
                        ...f,
                        auto_dispatch_on_todo: e.target.checked,
                      }))
                    }
                  />
                }
                label="Auto-run AI agent whenever an issue enters Todo"
              />

              <TextField
                label="Agent Instructions (exposed via MCP Resource)"
                placeholder="e.g. Follow Go layered architecture, run `go test ./...` before opening a PR."
                multiline
                minRows={3}
                fullWidth
                sx={{ mt: 1.5 }}
                value={form.agent_instructions}
                onChange={(e) =>
                  setForm((f) => ({ ...f, agent_instructions: e.target.value }))
                }
              />
            </div>
          </DialogContent>
          <DialogActions sx={{ px: 3, pb: 2.5, borderTop: "1px solid #f1f5f9", pt: 2 }}>
            <Button onClick={() => setDialogOpen(false)}>Cancel</Button>
            <Button
              type="submit"
              variant="contained"
              disabled={saveMutation.isPending}
            >
              {editing ? "Save Changes" : "Create Project"}
            </Button>
          </DialogActions>
        </form>
      </Dialog>

      <ConfirmDialog
        open={Boolean(deletingProject)}
        title={`Delete project ${deletingProject?.key}?`}
        description={`This permanently removes "${deletingProject?.name}" along with all its issues, comments, and agent run logs.`}
        confirmLabel="Delete Project"
        loading={deleteMutation.isPending}
        onClose={() => setDeletingProject(null)}
        onConfirm={() => {
          if (deletingProject) deleteMutation.mutate(deletingProject.id);
        }}
      />
    </div>
  );
}
