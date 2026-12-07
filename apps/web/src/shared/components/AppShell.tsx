import {
  AddRounded,
  CheckRounded,
  DashboardRounded,
  FolderCopyRounded,
  GitHub,
  KeyboardArrowDownRounded,
  LogoutRounded,
  MenuRounded,
  SettingsRounded,
  SmartToyRounded,
  UnfoldMoreRounded,
} from "@mui/icons-material";
import {
  Avatar,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  Drawer,
  IconButton,
  Menu,
  MenuItem,
  TextField,
} from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { apiClient, extractErrorMessage } from "../api/client";
import type { AgentRun, APIEnvelope, Workspace } from "../api/types";
import { formatExecutionModeLabel } from "../utils/format";
import { useAuth } from "../../features/auth/AuthContext";
import { useWorkspace } from "../../features/workspaces/WorkspaceContext";

const navItems = [
  { to: "/app/board", label: "Kanban Board", icon: DashboardRounded },
  { to: "/app/projects", label: "Projects", icon: FolderCopyRounded },
  { to: "/app/runs", label: "Agent Runs", icon: SmartToyRounded },
  { to: "/app/settings", label: "Settings & MCP", icon: SettingsRounded },
];

const routeTitles: Record<string, string> = {
  "/app/board": "Kanban Board",
  "/app/projects": "Projects",
  "/app/runs": "Agent Runs",
  "/app/settings": "Settings & MCP",
};

export default function AppShell() {
  const navigate = useNavigate();
  const location = useLocation();
  const { user, logout } = useAuth();
  const {
    workspaces,
    activeWorkspace,
    setActiveWorkspaceId,
    projects,
    activeProject,
    setActiveProjectId,
    refetchWorkspaces,
  } = useWorkspace();

  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [userMenuAnchor, setUserMenuAnchor] = useState<null | HTMLElement>(null);
  const [wsMenuAnchor, setWsMenuAnchor] = useState<null | HTMLElement>(null);
  const [projMenuAnchor, setProjMenuAnchor] = useState<null | HTMLElement>(null);
  const [wsDialogOpen, setWsDialogOpen] = useState(false);
  const [newWsName, setNewWsName] = useState("");
  const [wsError, setWsError] = useState<string | null>(null);
  const [creatingWs, setCreatingWs] = useState(false);

  const runsQuery = useQuery({
    queryKey: ["agent-runs", activeWorkspace?.id, ""],
    enabled: Boolean(activeWorkspace?.id),
    staleTime: 15_000,
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<AgentRun[]>>(
        `/workspaces/${activeWorkspace!.id}/agent-runs`,
      );
      return res.data.data;
    },
  });

  const activeRunsCount = (runsQuery.data ?? []).filter(
    (r) =>
      r.status === "queued" ||
      r.status === "provisioning" ||
      r.status === "running",
  ).length;

  const initials = (user?.full_name || "TF")
    .split(" ")
    .map((p) => p[0])
    .join("")
    .slice(0, 2)
    .toUpperCase();

  const handleCreateWorkspace = async (e: React.FormEvent) => {
    e.preventDefault();
    setWsError(null);
    setCreatingWs(true);
    try {
      const res = await apiClient.post<APIEnvelope<Workspace>>("/workspaces", {
        name: newWsName,
      });
      await refetchWorkspaces();
      setActiveWorkspaceId(res.data.data.id);
      setNewWsName("");
      setWsDialogOpen(false);
    } catch (err) {
      setWsError(extractErrorMessage(err, "Failed to create workspace"));
    } finally {
      setCreatingWs(false);
    }
  };

  const handleLogout = async () => {
    setUserMenuAnchor(null);
    await logout();
    navigate("/login", { replace: true });
  };

  const sidebarContent = (
    <div className="h-full flex flex-col bg-white">
      {/* Brand Bar */}
      <div className="h-16 px-4 border-b border-slate-200/80 flex items-center gap-2.5 shrink-0">
        <img
          src="/assets/logo-icon.svg"
          className="w-8 h-8 rounded-lg shadow-xs"
          alt="Kova Logo"
        />
        <div className="min-w-0">
          <span className="text-[16px] font-extrabold text-slate-900 tracking-tight block leading-none">
            Kova
          </span>
          <span className="text-[10px] font-medium text-slate-400">
            AI Issue Workspace
          </span>
        </div>
        <span className="ml-auto px-2 py-0.5 rounded-md bg-blue-50 text-blue-700 border border-blue-200/80 text-[10px] font-bold tracking-wide">
          MCP
        </span>
      </div>

      {/* Workspace Switcher */}
      <div className="p-3 border-b border-slate-100">
        <p className="text-[10px] font-bold uppercase tracking-wider text-slate-400 px-1 mb-1.5">
          Workspace
        </p>
        <button
          type="button"
          onClick={(e) => setWsMenuAnchor(e.currentTarget)}
          className="w-full px-2.5 py-2 rounded-xl border border-slate-200/90 bg-slate-50/70 hover:bg-slate-100/80 hover:border-slate-300 transition-all flex items-center justify-between gap-2 text-left cursor-pointer"
        >
          <div className="flex items-center gap-2.5 min-w-0">
            <span className="w-7 h-7 rounded-lg bg-gradient-to-br from-blue-600 to-indigo-600 text-white text-xs font-bold flex items-center justify-center shrink-0">
              {(activeWorkspace?.name?.[0] ?? "W").toUpperCase()}
            </span>
            <div className="min-w-0">
              <p className="text-xs font-bold text-slate-900 truncate">
                {activeWorkspace?.name ?? "Select workspace"}
              </p>
              {activeWorkspace && (
                <p className="text-[10.5px] text-slate-500 capitalize">
                  {activeWorkspace.member_role}
                </p>
              )}
            </div>
          </div>
          <UnfoldMoreRounded sx={{ fontSize: 17, color: "#64748b" }} />
        </button>

        <Menu
          anchorEl={wsMenuAnchor}
          open={Boolean(wsMenuAnchor)}
          onClose={() => setWsMenuAnchor(null)}
          slotProps={{ paper: { sx: { minWidth: 230, mt: 0.5 } } }}
        >
          {workspaces.map((ws) => (
            <MenuItem
              key={ws.id}
              selected={ws.id === activeWorkspace?.id}
              onClick={() => {
                setActiveWorkspaceId(ws.id);
                setWsMenuAnchor(null);
              }}
              sx={{ display: "flex", justifyContent: "space-between", gap: 2 }}
            >
              <span className="text-sm font-medium truncate">{ws.name}</span>
              {ws.id === activeWorkspace?.id && (
                <CheckRounded sx={{ fontSize: 16, color: "#2563eb" }} />
              )}
            </MenuItem>
          ))}
          <Divider />
          <MenuItem
            onClick={() => {
              setWsMenuAnchor(null);
              setWsDialogOpen(true);
            }}
          >
            <AddRounded sx={{ fontSize: 17, mr: 1, color: "#2563eb" }} />
            <span className="text-sm font-semibold text-blue-600">
              New Workspace
            </span>
          </MenuItem>
        </Menu>
      </div>

      {/* Navigation */}
      <nav className="p-3 flex flex-col gap-1 flex-1 overflow-y-auto">
        <p className="text-[10px] font-bold uppercase tracking-wider text-slate-400 px-2.5 mb-1">
          Navigation
        </p>
        {navItems.map(({ to, label, icon: Icon }) => (
          <NavLink
            key={to}
            to={to}
            onClick={() => setMobileNavOpen(false)}
            className={({ isActive }) =>
              `flex items-center justify-between gap-2.5 px-3 py-2.5 rounded-xl text-[13.5px] font-semibold transition-all ${
                isActive
                  ? "bg-blue-50/90 text-blue-700 shadow-[inset_0_0_0_1px_rgba(37,99,235,0.16)]"
                  : "text-slate-600 hover:bg-slate-100/80 hover:text-slate-900"
              }`
            }
          >
            <span className="flex items-center gap-2.5 min-w-0">
              <Icon sx={{ fontSize: 19 }} />
              <span className="truncate">{label}</span>
            </span>

            {to === "/app/projects" && projects.length > 0 && (
              <span className="px-1.5 py-0.5 rounded-md bg-slate-100 text-slate-600 text-[10px] font-bold">
                {projects.length}
              </span>
            )}
            {to === "/app/runs" && activeRunsCount > 0 && (
              <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full bg-indigo-100 text-indigo-700 text-[10px] font-bold">
                <span className="w-1.5 h-1.5 rounded-full bg-indigo-600 animate-pulse" />
                {activeRunsCount}
              </span>
            )}
          </NavLink>
        ))}
      </nav>

      {/* Active Project Switcher */}
      <div className="p-3 border-t border-slate-200/80 bg-slate-50/70">
        <p className="text-[10px] font-bold uppercase tracking-wider text-slate-400 px-1 mb-1.5">
          Active Project
        </p>
        {projects.length > 0 && activeProject ? (
          <>
            <button
              type="button"
              onClick={(e) => setProjMenuAnchor(e.currentTarget)}
              className="w-full px-2.5 py-2 rounded-xl border border-slate-200 bg-white hover:border-slate-300 transition-all flex items-center justify-between gap-2 text-left cursor-pointer shadow-2xs"
            >
              <div className="flex items-center gap-2 min-w-0">
                <span className="px-1.5 py-0.5 rounded-md bg-blue-600 text-white font-mono text-[10.5px] font-bold shrink-0">
                  {activeProject.key}
                </span>
                <div className="min-w-0">
                  <p className="text-xs font-bold text-slate-900 truncate">
                    {activeProject.name}
                  </p>
                  <p className="text-[10px] text-slate-500 truncate">
                    {formatExecutionModeLabel(activeProject.execution_mode)}
                  </p>
                </div>
              </div>
              <UnfoldMoreRounded sx={{ fontSize: 16, color: "#64748b" }} />
            </button>

            <Menu
              anchorEl={projMenuAnchor}
              open={Boolean(projMenuAnchor)}
              onClose={() => setProjMenuAnchor(null)}
              slotProps={{ paper: { sx: { minWidth: 230 } } }}
            >
              {projects.map((p) => (
                <MenuItem
                  key={p.id}
                  selected={p.id === activeProject.id}
                  onClick={() => {
                    setActiveProjectId(p.id);
                    setProjMenuAnchor(null);
                  }}
                  sx={{ display: "flex", justifyContent: "space-between", gap: 1.5 }}
                >
                  <div className="flex items-center gap-2 min-w-0">
                    <span className="text-[11px] font-mono font-bold px-1.5 py-0.5 rounded bg-slate-100 text-slate-700">
                      {p.key}
                    </span>
                    <span className="text-sm truncate">{p.name}</span>
                  </div>
                  {p.id === activeProject.id && (
                    <CheckRounded sx={{ fontSize: 16, color: "#2563eb" }} />
                  )}
                </MenuItem>
              ))}
              <Divider />
              <MenuItem
                onClick={() => {
                  setProjMenuAnchor(null);
                  navigate("/app/projects");
                }}
              >
                <span className="text-xs font-semibold text-blue-600">
                  Manage all projects →
                </span>
              </MenuItem>
            </Menu>
          </>
        ) : (
          <Button
            size="small"
            variant="outlined"
            fullWidth
            onClick={() => navigate("/app/projects")}
            sx={{ bgcolor: "white" }}
          >
            Create First Project
          </Button>
        )}
      </div>
    </div>
  );

  return (
    <div className="h-screen w-full flex overflow-hidden bg-slate-50">
      {/* Desktop Sidebar */}
      <aside className="hidden md:flex w-64 shrink-0 border-r border-slate-200/90 flex-col">
        {sidebarContent}
      </aside>

      {/* Mobile Drawer Sidebar */}
      <Drawer
        anchor="left"
        open={mobileNavOpen}
        onClose={() => setMobileNavOpen(false)}
        slotProps={{ paper: { sx: { width: 264 } } }}
      >
        {sidebarContent}
      </Drawer>

      <div className="flex-1 flex flex-col min-w-0">
        <header className="h-16 shrink-0 bg-white/95 backdrop-blur-xs border-b border-slate-200/90 px-4 sm:px-6 flex items-center justify-between gap-4">
          <div className="flex items-center gap-2.5 min-w-0">
            <IconButton
              size="small"
              onClick={() => setMobileNavOpen(true)}
              sx={{ display: { md: "none" } }}
              aria-label="Open navigation"
            >
              <MenuRounded />
            </IconButton>

            <div className="flex items-center gap-2 min-w-0 text-sm">
              <span className="font-semibold text-slate-900 hidden sm:inline">
                {routeTitles[location.pathname] ?? "Workspace"}
              </span>
              {activeProject && (
                <>
                  <span className="text-slate-300 hidden sm:inline">/</span>
                  <span className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-lg bg-slate-100 border border-slate-200/70 text-xs font-semibold text-slate-800 truncate">
                    <span className="font-mono text-blue-700">
                      {activeProject.key}
                    </span>
                    <span className="truncate">{activeProject.name}</span>
                  </span>
                </>
              )}
              {activeProject?.repo_owner && activeProject?.repo_name && (
                <a
                  href={`https://github.com/${activeProject.repo_owner}/${activeProject.repo_name}`}
                  target="_blank"
                  rel="noreferrer"
                  className="hidden lg:inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-lg bg-slate-50 hover:bg-slate-100 border border-slate-200/80 text-xs font-mono text-slate-600 transition-colors"
                >
                  <GitHub sx={{ fontSize: 13 }} />
                  <span>
                    {activeProject.repo_owner}/{activeProject.repo_name}
                  </span>
                </a>
              )}
            </div>
          </div>

          <div className="flex items-center gap-2.5">
            {activeWorkspace && (
              <span className="hidden sm:inline-flex items-center px-2 py-0.5 rounded-md border border-slate-200 bg-slate-50 text-[11px] font-semibold text-slate-600 capitalize">
                {activeWorkspace.member_role}
              </span>
            )}

            <button
              type="button"
              onClick={(e) => setUserMenuAnchor(e.currentTarget)}
              className="flex items-center gap-2 pl-1.5 pr-2 py-1 rounded-xl border border-transparent hover:border-slate-200 hover:bg-slate-50 transition-all cursor-pointer"
            >
              <Avatar
                sx={{
                  width: 30,
                  height: 30,
                  bgcolor: "primary.main",
                  fontSize: 12,
                  fontWeight: 700,
                }}
              >
                {initials}
              </Avatar>
              <div className="hidden sm:block text-left leading-tight">
                <p className="text-xs font-semibold text-slate-800">
                  {user?.full_name}
                </p>
              </div>
              <KeyboardArrowDownRounded sx={{ fontSize: 18, color: "#64748b" }} />
            </button>

            <Menu
              anchorEl={userMenuAnchor}
              open={Boolean(userMenuAnchor)}
              onClose={() => setUserMenuAnchor(null)}
              slotProps={{ paper: { sx: { minWidth: 210, mt: 0.5 } } }}
            >
              <div className="px-4 py-2.5 border-b border-slate-100">
                <p className="text-xs font-bold text-slate-900 truncate">
                  {user?.full_name}
                </p>
                <p className="text-[11px] text-slate-500 truncate">
                  {user?.email}
                </p>
              </div>
              <MenuItem
                onClick={() => {
                  setUserMenuAnchor(null);
                  navigate("/app/settings");
                }}
              >
                <SettingsRounded sx={{ fontSize: 17, mr: 1.5, color: "#475569" }} />
                Settings &amp; MCP
              </MenuItem>
              <Divider />
              <MenuItem onClick={handleLogout} sx={{ color: "error.main" }}>
                <LogoutRounded sx={{ fontSize: 17, mr: 1.5 }} />
                Sign out
              </MenuItem>
            </Menu>
          </div>
        </header>

        <main className="flex-1 min-h-0 overflow-y-auto">
          <Outlet />
        </main>
      </div>

      <Dialog
        open={wsDialogOpen}
        onClose={() => setWsDialogOpen(false)}
        fullWidth
        maxWidth="xs"
      >
        <form onSubmit={handleCreateWorkspace}>
          <DialogTitle>Create Workspace</DialogTitle>
          <DialogContent className="flex flex-col gap-3 pt-2">
            {wsError && <p className="text-xs text-red-600">{wsError}</p>}
            <TextField
              autoFocus
              label="Workspace name"
              placeholder="Acme Engineering"
              required
              fullWidth
              margin="dense"
              value={newWsName}
              onChange={(e) => setNewWsName(e.target.value)}
            />
          </DialogContent>
          <DialogActions sx={{ px: 3, pb: 2.5 }}>
            <Button onClick={() => setWsDialogOpen(false)}>Cancel</Button>
            <Button type="submit" variant="contained" disabled={creatingWs}>
              {creatingWs ? "Creating..." : "Create"}
            </Button>
          </DialogActions>
        </form>
      </Dialog>
    </div>
  );
}
