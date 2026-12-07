import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  apiClient,
  clearStoredSession,
  getStoredTokens,
  setStoredTokens,
} from "../../shared/api/client";
import type { APIEnvelope, AuthTokensPayload, User } from "../../shared/api/types";

type AuthContextValue = {
  user: User | null;
  loading: boolean;
  login: (email: string, password: string) => Promise<void>;
  register: (fullName: string, email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  refreshUser: () => Promise<void>;
};

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [hasSession, setHasSession] = useState<boolean>(() => {
    const { accessToken, refreshToken } = getStoredTokens();
    return Boolean(accessToken || refreshToken);
  });

  const meQuery = useQuery({
    queryKey: ["auth", "me"],
    enabled: hasSession,
    retry: false,
    queryFn: async () => {
      try {
        const res = await apiClient.get<APIEnvelope<User>>("/me");
        return res.data.data;
      } catch (err) {
        clearStoredSession();
        setHasSession(false);
        throw err;
      }
    },
  });

  useEffect(() => {
    const onUnauthorized = () => {
      setHasSession(false);
      queryClient.clear();
    };
    window.addEventListener("todoflow:unauthorized", onUnauthorized);
    return () => window.removeEventListener("todoflow:unauthorized", onUnauthorized);
  }, [queryClient]);

  const login = useCallback(
    async (email: string, password: string) => {
      const res = await apiClient.post<APIEnvelope<AuthTokensPayload>>(
        "/auth/login",
        { email, password },
      );
      const payload = res.data.data;
      setStoredTokens(payload.access_token, payload.refresh_token);
      queryClient.clear();
      queryClient.setQueryData(["auth", "me"], payload.user);
      setHasSession(true);
    },
    [queryClient],
  );

  const register = useCallback(
    async (fullName: string, email: string, password: string) => {
      const res = await apiClient.post<APIEnvelope<AuthTokensPayload>>(
        "/auth/register",
        { full_name: fullName, email, password },
      );
      const payload = res.data.data;
      setStoredTokens(payload.access_token, payload.refresh_token);
      queryClient.clear();
      queryClient.setQueryData(["auth", "me"], payload.user);
      setHasSession(true);
    },
    [queryClient],
  );

  const logout = useCallback(async () => {
    const { refreshToken } = getStoredTokens();
    if (refreshToken) {
      try {
        await apiClient.post("/auth/logout", { refresh_token: refreshToken });
      } catch {
        // Ignore network errors on logout
      }
    }
    clearStoredSession();
    setHasSession(false);
    queryClient.clear();
  }, [queryClient]);

  const refreshUser = useCallback(async () => {
    await queryClient.invalidateQueries({ queryKey: ["auth", "me"] });
  }, [queryClient]);

  const user = hasSession ? (meQuery.data ?? null) : null;
  const loading = hasSession && meQuery.isLoading;

  return (
    <AuthContext.Provider
      value={{ user, loading, login, register, logout, refreshUser }}
    >
      {children}
    </AuthContext.Provider>
  );
}

// eslint-disable-next-line react-refresh/only-export-components
export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used inside AuthProvider");
  }
  return ctx;
}
