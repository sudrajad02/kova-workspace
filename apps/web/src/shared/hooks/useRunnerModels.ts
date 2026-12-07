import { useQuery } from "@tanstack/react-query";
import { useWorkspace } from "../../features/workspaces/WorkspaceContext";
import { apiClient } from "../api/client";
import type { APIEnvelope, RunnerModelOption } from "../api/types";

export function useRunnerModels() {
  const { activeWorkspace } = useWorkspace();
  return useQuery({
    queryKey: ["agent-runner-models", activeWorkspace?.id],
    enabled: Boolean(activeWorkspace?.id),
    staleTime: 5 * 60_000,
    queryFn: async () => {
      const res = await apiClient.get<
        APIEnvelope<Record<string, RunnerModelOption[]>>
      >(`/workspaces/${activeWorkspace!.id}/agent-runners/models`);
      return res.data.data;
    },
  });
}
