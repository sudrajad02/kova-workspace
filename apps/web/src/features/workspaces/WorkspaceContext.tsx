import {
  createContext,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  apiClient,
  PROJECT_STORAGE_KEY,
  WORKSPACE_STORAGE_KEY,
} from "../../shared/api/client";
import type { APIEnvelope, Project, Workspace } from "../../shared/api/types";
import { useAuth } from "../auth/AuthContext";

type WorkspaceContextValue = {
  workspaces: Workspace[];
  activeWorkspace: Workspace | null;
  setActiveWorkspaceId: (id: string) => void;
  projects: Project[];
  activeProject: Project | null;
  setActiveProjectId: (id: string) => void;
  loadingWorkspaces: boolean;
  loadingProjects: boolean;
  refetchWorkspaces: () => Promise<void>;
  refetchProjects: () => Promise<void>;
};

const WorkspaceContext = createContext<WorkspaceContextValue | null>(null);

export function WorkspaceProvider({ children }: { children: ReactNode }) {
  const { user } = useAuth();
  const queryClient = useQueryClient();

  const [selectedWsId, setSelectedWsId] = useState<string>(
    () => localStorage.getItem(WORKSPACE_STORAGE_KEY) || "",
  );
  const [selectedProjectId, setSelectedProjectId] = useState<string>(
    () => localStorage.getItem(PROJECT_STORAGE_KEY) || "",
  );

  const wsQuery = useQuery({
    queryKey: ["workspaces", user?.id],
    enabled: Boolean(user),
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<Workspace[]>>("/workspaces");
      return res.data.data;
    },
  });

  const workspaces = useMemo(() => wsQuery.data ?? [], [wsQuery.data]);

  const activeWorkspace = useMemo(() => {
    if (workspaces.length === 0) return null;
    return workspaces.find((w) => w.id === selectedWsId) ?? workspaces[0];
  }, [workspaces, selectedWsId]);

  useEffect(() => {
    if (activeWorkspace) {
      localStorage.setItem(WORKSPACE_STORAGE_KEY, activeWorkspace.id);
    }
  }, [activeWorkspace]);

  const projectsQuery = useQuery({
    queryKey: ["projects", activeWorkspace?.id],
    enabled: Boolean(activeWorkspace?.id),
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<Project[]>>(
        `/workspaces/${activeWorkspace!.id}/projects`,
      );
      return res.data.data;
    },
  });

  const projects = useMemo(() => projectsQuery.data ?? [], [projectsQuery.data]);

  const activeProject = useMemo(() => {
    if (projects.length === 0) return null;
    return projects.find((p) => p.id === selectedProjectId) ?? projects[0];
  }, [projects, selectedProjectId]);

  useEffect(() => {
    if (activeProject) {
      localStorage.setItem(PROJECT_STORAGE_KEY, activeProject.id);
    }
  }, [activeProject]);

  const setActiveWorkspaceId = (id: string) => {
    setSelectedWsId(id);
    localStorage.setItem(WORKSPACE_STORAGE_KEY, id);
    setSelectedProjectId("");
    localStorage.removeItem(PROJECT_STORAGE_KEY);
  };

  const setActiveProjectId = (id: string) => {
    setSelectedProjectId(id);
    localStorage.setItem(PROJECT_STORAGE_KEY, id);
  };

  const refetchWorkspaces = async () => {
    await queryClient.invalidateQueries({ queryKey: ["workspaces"] });
  };

  const refetchProjects = async () => {
    await queryClient.invalidateQueries({
      queryKey: ["projects", activeWorkspace?.id],
    });
  };

  return (
    <WorkspaceContext.Provider
      value={{
        workspaces,
        activeWorkspace,
        setActiveWorkspaceId,
        projects,
        activeProject,
        setActiveProjectId,
        loadingWorkspaces: wsQuery.isLoading,
        loadingProjects: projectsQuery.isLoading,
        refetchWorkspaces,
        refetchProjects,
      }}
    >
      {children}
    </WorkspaceContext.Provider>
  );
}

// eslint-disable-next-line react-refresh/only-export-components
export function useWorkspace() {
  const ctx = useContext(WorkspaceContext);
  if (!ctx) {
    throw new Error("useWorkspace must be used inside WorkspaceProvider");
  }
  return ctx;
}
