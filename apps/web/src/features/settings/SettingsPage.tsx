import {
  AddRounded,
  CheckCircleOutlineRounded,
  CheckRounded,
  ContentCopyRounded,
  DeleteOutlineRounded,
  GitHub,
  GroupRounded,
  KeyRounded,
  PersonAddRounded,
  PersonRounded,
  SecurityRounded,
  VpnKeyRounded,
} from "@mui/icons-material";
import {
  Alert,
  Avatar,
  Button,
  Card,
  CardContent,
  Chip,
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
  Select,
  Tab,
  Tabs,
  TextField,
} from "@mui/material";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { apiClient, extractErrorMessage } from "../../shared/api/client";
import type {
  APIEnvelope,
  APIKey,
  APIKeyCreated,
  GitHubVerifyResult,
  SecretProvider,
  User,
  WorkspaceMember,
  WorkspaceRole,
  WorkspaceSecret,
} from "../../shared/api/types";
import ConfirmDialog from "../../shared/components/ConfirmDialog";
import { useAuth } from "../auth/AuthContext";
import { useWorkspace } from "../workspaces/WorkspaceContext";

const MCP_ENDPOINT =
  import.meta.env.VITE_MCP_URL || "http://localhost:8080/mcp";

export default function SettingsPage() {
  const [tab, setTab] = useState(0);
  const { activeWorkspace } = useWorkspace();

  return (
    <div className="p-6 max-w-5xl mx-auto">
      <div className="mb-5">
        <h1 className="text-2xl font-extrabold text-slate-900 tracking-tight">
          Settings &amp; Integrations
        </h1>
        <p className="text-sm text-slate-500 mt-1">
          Configure MCP API keys for external AI agents, encrypted BYOK LLM keys, GitHub access, members, and profile.
        </p>
      </div>

      <Tabs
        value={tab}
        onChange={(_, val: number) => setTab(val)}
        variant="scrollable"
        scrollButtons="auto"
        sx={{ borderBottom: 1, borderColor: "divider", mb: 3 }}
      >
        <Tab icon={<KeyRounded sx={{ fontSize: 17 }} />} iconPosition="start" label="MCP & API Keys" />
        <Tab icon={<VpnKeyRounded sx={{ fontSize: 17 }} />} iconPosition="start" label="LLM Keys (BYOK)" />
        <Tab icon={<GitHub sx={{ fontSize: 17 }} />} iconPosition="start" label="GitHub" />
        <Tab icon={<GroupRounded sx={{ fontSize: 17 }} />} iconPosition="start" label="Members" />
        <Tab icon={<PersonRounded sx={{ fontSize: 17 }} />} iconPosition="start" label="Profile" />
      </Tabs>

      {tab === 0 && activeWorkspace && (
        <MCPKeysTab workspaceId={activeWorkspace.id} />
      )}
      {tab === 1 && activeWorkspace && (
        <BYOKSecretsTab workspaceId={activeWorkspace.id} />
      )}
      {tab === 2 && activeWorkspace && (
        <GitHubTab workspaceId={activeWorkspace.id} />
      )}
      {tab === 3 && activeWorkspace && (
        <MembersTab workspaceId={activeWorkspace.id} />
      )}
      {tab === 4 && <ProfileTab />}
    </div>
  );
}

type MCPClientTab = "cursor" | "claude" | "codex" | "antigravity";

const CLIENT_LABELS: Record<MCPClientTab, string> = {
  cursor: "Cursor",
  claude: "Claude Code",
  codex: "Codex",
  antigravity: "Antigravity",
};

function MCPKeysTab({ workspaceId }: { workspaceId: string }) {
  const queryClient = useQueryClient();
  const [keyName, setKeyName] = useState("");
  const [createdKey, setCreatedKey] = useState<string | null>(null);
  const [clientTab, setClientTab] = useState<MCPClientTab>("cursor");
  const [copiedEndpoint, setCopiedEndpoint] = useState(false);
  const [copiedCreatedKey, setCopiedCreatedKey] = useState(false);
  const [copiedSnippet, setCopiedSnippet] = useState(false);
  const [revokingKey, setRevokingKey] = useState<APIKey | null>(null);

  const keysQuery = useQuery({
    queryKey: ["api-keys", workspaceId],
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<APIKey[]>>(
        `/workspaces/${workspaceId}/api-keys`,
      );
      return res.data.data;
    },
  });

  const createMutation = useMutation({
    mutationFn: async () => {
      const res = await apiClient.post<APIEnvelope<APIKeyCreated>>(
        `/workspaces/${workspaceId}/api-keys`,
        { name: keyName },
      );
      return res.data.data;
    },
    onSuccess: async (res) => {
      setCreatedKey(res.plaintext_key);
      setKeyName("");
      await queryClient.invalidateQueries({ queryKey: ["api-keys", workspaceId] });
    },
  });

  const revokeMutation = useMutation({
    mutationFn: async (keyId: string) => {
      await apiClient.delete(`/workspaces/${workspaceId}/api-keys/${keyId}`);
    },
    onSuccess: async () => {
      setRevokingKey(null);
      await queryClient.invalidateQueries({ queryKey: ["api-keys", workspaceId] });
    },
  });

  const tokenPlaceholder = createdKey || "<YOUR_TODOFLOW_API_KEY>";

  const configSnippets: Record<MCPClientTab, string> = {
    cursor: JSON.stringify(
      {
        mcpServers: {
          todoflow: {
            url: MCP_ENDPOINT,
            headers: {
              Authorization: `Bearer ${tokenPlaceholder}`,
            },
          },
        },
      },
      null,
      2,
    ),
    claude: `claude mcp add --transport http todoflow ${MCP_ENDPOINT} --header "Authorization: Bearer ${tokenPlaceholder}"`,
    codex: `export TODOFLOW_MCP_TOKEN="${tokenPlaceholder}"\ncodex mcp add todoflow --url ${MCP_ENDPOINT} --bearer-token-env-var TODOFLOW_MCP_TOKEN`,
    antigravity: `agy mcp add --header "Authorization: Bearer ${tokenPlaceholder}" todoflow ${MCP_ENDPOINT}`,
  };

  const keys = keysQuery.data ?? [];

  return (
    <div className="flex flex-col gap-5">
      <Card variant="outlined">
        <CardContent className="flex flex-col gap-4" sx={{ p: 3 }}>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-base font-bold text-slate-900">
                Streamable HTTP MCP Server
              </h2>
              <p className="text-xs text-slate-500 mt-0.5">
                Connect Cursor, Claude Code, Codex, or Antigravity directly to your workspace issues and agents.
              </p>
            </div>
            <button
              type="button"
              onClick={async () => {
                await navigator.clipboard.writeText(MCP_ENDPOINT);
                setCopiedEndpoint(true);
                setTimeout(() => setCopiedEndpoint(false), 1600);
              }}
              className="inline-flex items-center gap-2 px-3 py-1.5 rounded-xl bg-slate-100 hover:bg-slate-200/80 border border-slate-200 text-xs font-mono text-slate-800 transition-colors cursor-pointer"
            >
              <span>{MCP_ENDPOINT}</span>
              {copiedEndpoint ? (
                <CheckRounded sx={{ fontSize: 14, color: "#059669" }} />
              ) : (
                <ContentCopyRounded sx={{ fontSize: 13, color: "#64748b" }} />
              )}
            </button>
          </div>

          <form
            onSubmit={(e) => {
              e.preventDefault();
              createMutation.mutate();
            }}
            className="flex flex-wrap gap-2.5"
          >
            <TextField
              size="small"
              label="New API Key Name"
              placeholder="Cursor / Codex / Antigravity"
              required
              value={keyName}
              onChange={(e) => setKeyName(e.target.value)}
              className="flex-1 min-w-60"
            />
            <Button
              type="submit"
              variant="contained"
              startIcon={<AddRounded />}
              disabled={createMutation.isPending}
            >
              Generate MCP Key
            </Button>
          </form>

          {createdKey && (
            <Alert
              severity="success"
              action={
                <Button
                  size="small"
                  startIcon={copiedCreatedKey ? <CheckRounded /> : <ContentCopyRounded />}
                  onClick={async () => {
                    await navigator.clipboard.writeText(createdKey);
                    setCopiedCreatedKey(true);
                    setTimeout(() => setCopiedCreatedKey(false), 1600);
                  }}
                >
                  {copiedCreatedKey ? "Copied" : "Copy"}
                </Button>
              }
            >
              Save this key now (it will not be shown again):{" "}
              <code className="font-mono font-bold break-all">{createdKey}</code>
            </Alert>
          )}

          {keys.length === 0 ? (
            <div className="rounded-xl border border-dashed border-slate-200 bg-slate-50/60 p-6 text-center text-xs text-slate-500">
              No MCP API keys created yet. Generate one above to connect an external AI coding agent.
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              {keys.map((k) => (
                <div
                  key={k.id}
                  className="flex items-center justify-between gap-3 px-3.5 py-2.5 rounded-xl border border-slate-200 bg-slate-50/60"
                >
                  <div className="flex items-center gap-3">
                    <div className="w-8 h-8 rounded-lg bg-blue-50 text-blue-600 flex items-center justify-center">
                      <KeyRounded sx={{ fontSize: 17 }} />
                    </div>
                    <div>
                      <p className="text-sm font-semibold text-slate-900">
                        {k.name}
                      </p>
                      <p className="text-xs font-mono text-slate-500">
                        {k.key_prefix}••••••••
                      </p>
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    {k.revoked_at ? (
                      <Chip size="small" label="Revoked" />
                    ) : (
                      <IconButton
                        size="small"
                        color="error"
                        onClick={() => setRevokingKey(k)}
                      >
                        <DeleteOutlineRounded fontSize="small" />
                      </IconButton>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      <Card variant="outlined">
        <CardContent className="flex flex-col gap-3" sx={{ p: 3 }}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 className="text-sm font-bold text-slate-900">
                MCP Client Configuration Snippets
              </h3>
              <p className="text-xs text-slate-500">
                Ready-to-paste config for your preferred AI coding tool.
              </p>
            </div>
            <div className="inline-flex flex-wrap gap-1 p-1 rounded-xl bg-slate-100 border border-slate-200/80">
              {(Object.keys(CLIENT_LABELS) as MCPClientTab[]).map((t) => (
                <button
                  type="button"
                  key={t}
                  onClick={() => setClientTab(t)}
                  className={`px-3 py-1 rounded-lg text-xs font-semibold transition-all cursor-pointer ${
                    clientTab === t
                      ? "bg-white text-slate-900 shadow-xs"
                      : "text-slate-600 hover:text-slate-900"
                  }`}
                >
                  {CLIENT_LABELS[t]}
                </button>
              ))}
            </div>
          </div>

          <div className="bg-[#0b1120] text-slate-100 rounded-xl overflow-hidden border border-slate-800">
            <div className="flex items-center justify-between px-3.5 py-2 border-b border-slate-800 bg-slate-900/90">
              <span className="text-[11px] font-mono text-slate-400">
                {clientTab === "claude" ||
                clientTab === "codex" ||
                clientTab === "antigravity"
                  ? "bash"
                  : "mcp.json"}
              </span>
              <button
                type="button"
                onClick={async () => {
                  await navigator.clipboard.writeText(configSnippets[clientTab]);
                  setCopiedSnippet(true);
                  setTimeout(() => setCopiedSnippet(false), 1600);
                }}
                className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md text-xs font-medium text-slate-300 hover:text-white hover:bg-slate-800 transition-colors cursor-pointer"
              >
                {copiedSnippet ? (
                  <>
                    <CheckRounded sx={{ fontSize: 13 }} className="text-emerald-400" />
                    <span className="text-emerald-400">Copied</span>
                  </>
                ) : (
                  <>
                    <ContentCopyRounded sx={{ fontSize: 13 }} />
                    <span>Copy</span>
                  </>
                )}
              </button>
            </div>
            <pre className="p-4 font-mono text-xs overflow-x-auto leading-relaxed">
              {configSnippets[clientTab]}
            </pre>
          </div>
          {clientTab === "antigravity" && (
            <p className="text-xs text-slate-500">
              Menyimpan konfigurasi ke{" "}
              <code className="font-mono text-slate-700">
                ~/.gemini/config/mcp_config.json
              </code>{" "}
              dan wajib aktif sebelum menjalankan issue dengan runner{" "}
              <code className="font-mono text-slate-700">agy</code>. Cek status
              dengan <code className="font-mono text-slate-700">agy mcp list</code>.
            </p>
          )}
        </CardContent>
      </Card>

      <ConfirmDialog
        open={Boolean(revokingKey)}
        title={`Revoke "${revokingKey?.name}"?`}
        description="External MCP clients using this token will immediately lose access to this workspace."
        confirmLabel="Revoke Key"
        loading={revokeMutation.isPending}
        onClose={() => setRevokingKey(null)}
        onConfirm={() => {
          if (revokingKey) revokeMutation.mutate(revokingKey.id);
        }}
      />
    </div>
  );
}

const PROVIDER_META: Record<SecretProvider, { label: string; badge: string }> = {
  anthropic: { label: "Anthropic", badge: "bg-amber-50 text-amber-800 border-amber-200" },
  openai: { label: "OpenAI", badge: "bg-emerald-50 text-emerald-800 border-emerald-200" },
  google: { label: "Google Gemini", badge: "bg-blue-50 text-blue-800 border-blue-200" },
  github_pat: { label: "GitHub PAT", badge: "bg-slate-100 text-slate-800 border-slate-200" },
};

function BYOKSecretsTab({ workspaceId }: { workspaceId: string }) {
  const queryClient = useQueryClient();
  const [provider, setProvider] = useState<SecretProvider>("anthropic");
  const [label, setLabel] = useState("Default");
  const [value, setValue] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [deletingSecret, setDeletingSecret] = useState<WorkspaceSecret | null>(null);

  const secretsQuery = useQuery({
    queryKey: ["secrets", workspaceId],
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<WorkspaceSecret[]>>(
        `/workspaces/${workspaceId}/secrets`,
      );
      return res.data.data;
    },
  });

  const saveMutation = useMutation({
    mutationFn: async () => {
      await apiClient.put(`/workspaces/${workspaceId}/secrets`, {
        provider,
        label,
        value,
      });
    },
    onSuccess: async () => {
      setValue("");
      setError(null);
      await queryClient.invalidateQueries({ queryKey: ["secrets", workspaceId] });
    },
    onError: (err) => setError(extractErrorMessage(err, "Failed to save secret")),
  });

  const deleteMutation = useMutation({
    mutationFn: async (secretId: string) => {
      await apiClient.delete(`/workspaces/${workspaceId}/secrets/${secretId}`);
    },
    onSuccess: async () => {
      setDeletingSecret(null);
      await queryClient.invalidateQueries({ queryKey: ["secrets", workspaceId] });
    },
  });

  const secrets = secretsQuery.data ?? [];

  return (
    <Card variant="outlined">
      <CardContent className="flex flex-col gap-4" sx={{ p: 3 }}>
        <div>
          <h2 className="text-base font-bold text-slate-900">
            Encrypted Workspace Secrets (AES-256-GCM)
          </h2>
          <p className="text-xs text-slate-500 mt-0.5">
            Store BYOK LLM provider keys or a development GitHub PAT fallback. Plaintext values never leave the backend API.
          </p>
        </div>

        {error && <Alert severity="error">{error}</Alert>}

        <form
          onSubmit={(e) => {
            e.preventDefault();
            saveMutation.mutate();
          }}
          className="grid grid-cols-1 sm:grid-cols-4 gap-2.5"
        >
          <FormControl size="small">
            <InputLabel>Provider</InputLabel>
            <Select
              label="Provider"
              value={provider}
              onChange={(e) => setProvider(e.target.value as SecretProvider)}
            >
              <MenuItem value="anthropic">Anthropic</MenuItem>
              <MenuItem value="openai">OpenAI</MenuItem>
              <MenuItem value="google">Google Gemini</MenuItem>
              <MenuItem value="github_pat">GitHub PAT (Dev Fallback)</MenuItem>
            </Select>
          </FormControl>

          <TextField
            size="small"
            label="Label"
            required
            value={label}
            onChange={(e) => setLabel(e.target.value)}
          />

          <TextField
            size="small"
            type="password"
            label="Secret Key"
            required
            value={value}
            onChange={(e) => setValue(e.target.value)}
          />

          <Button
            type="submit"
            variant="contained"
            disabled={saveMutation.isPending}
          >
            Save Encrypted
          </Button>
        </form>

        {secrets.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-200 bg-slate-50/60 p-6 text-center text-xs text-slate-500">
            No encrypted secrets stored in this workspace yet.
          </div>
        ) : (
          <div className="flex flex-col gap-2">
            {secrets.map((sec) => {
              const meta = PROVIDER_META[sec.provider] ?? PROVIDER_META.openai;
              return (
                <div
                  key={sec.id}
                  className="flex items-center justify-between px-3.5 py-2.5 rounded-xl border border-slate-200 bg-slate-50/60"
                >
                  <div className="flex items-center gap-3">
                    <div className="w-8 h-8 rounded-lg bg-emerald-50 text-emerald-700 flex items-center justify-center">
                      <SecurityRounded sx={{ fontSize: 17 }} />
                    </div>
                    <div>
                      <div className="flex items-center gap-2">
                        <span
                          className={`px-2 py-0.5 rounded-md border text-[10.5px] font-bold ${meta.badge}`}
                        >
                          {meta.label}
                        </span>
                        <span className="text-sm font-semibold text-slate-900">
                          {sec.label}
                        </span>
                      </div>
                      <p className="text-xs font-mono text-slate-500 mt-0.5">
                        {sec.key_hint}
                      </p>
                    </div>
                  </div>
                  <IconButton
                    size="small"
                    color="error"
                    onClick={() => setDeletingSecret(sec)}
                  >
                    <DeleteOutlineRounded fontSize="small" />
                  </IconButton>
                </div>
              );
            })}
          </div>
        )}
      </CardContent>

      <ConfirmDialog
        open={Boolean(deletingSecret)}
        title="Delete encrypted secret?"
        description={`Remove "${deletingSecret?.provider} — ${deletingSecret?.label}"? Agent runs relying on this key will fall back to environment defaults if configured.`}
        confirmLabel="Delete Secret"
        loading={deleteMutation.isPending}
        onClose={() => setDeletingSecret(null)}
        onConfirm={() => {
          if (deletingSecret) deleteMutation.mutate(deletingSecret.id);
        }}
      />
    </Card>
  );
}

function GitHubTab({ workspaceId }: { workspaceId: string }) {
  const verifyMutation = useMutation({
    mutationFn: async () => {
      const res = await apiClient.post<APIEnvelope<GitHubVerifyResult>>(
        `/workspaces/${workspaceId}/github/verify`,
      );
      return res.data.data;
    },
  });

  return (
    <Card variant="outlined">
      <CardContent className="flex flex-col gap-4" sx={{ p: 3 }}>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-base font-bold text-slate-900 flex items-center gap-2">
              <GitHub sx={{ fontSize: 20 }} />
              GitHub Integration Verification
            </h2>
            <p className="text-xs text-slate-500 mt-0.5">
              Save your <code>github_pat</code> in the <strong>LLM Keys (BYOK)</strong> tab, then verify repository access here for Docker Sandbox &amp; Promote-to-PR workflows.
            </p>
          </div>

          <Button
            variant="contained"
            startIcon={<GitHub />}
            disabled={verifyMutation.isPending}
            onClick={() => verifyMutation.mutate()}
          >
            {verifyMutation.isPending ? "Verifying..." : "Verify GitHub Access"}
          </Button>
        </div>

        {verifyMutation.isError && (
          <Alert severity="error">
            {extractErrorMessage(
              verifyMutation.error,
              "GitHub verification failed",
            )}
          </Alert>
        )}

        {verifyMutation.data && (
          <div className="flex flex-col gap-3">
            <Alert severity="success" icon={<CheckCircleOutlineRounded />}>
              Authenticated as{" "}
              <strong>@{verifyMutation.data.account_login}</strong> (
              {verifyMutation.data.auth_mode}) —{" "}
              {verifyMutation.data.repositories.length} repositories accessible.
            </Alert>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              {verifyMutation.data.repositories.slice(0, 12).map((repo) => (
                <div
                  key={repo.full_name}
                  className="px-3 py-2.5 rounded-xl border border-slate-200 bg-slate-50/70 flex items-center justify-between gap-2 text-xs"
                >
                  <span className="font-mono font-semibold text-slate-800 truncate">
                    {repo.full_name}
                  </span>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <Chip
                      size="small"
                      label={repo.default_branch}
                      variant="outlined"
                      sx={{ height: 18, fontSize: 10 }}
                    />
                    <Chip
                      size="small"
                      label={repo.private ? "Private" : "Public"}
                      sx={{ height: 18, fontSize: 10 }}
                    />
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

function MembersTab({ workspaceId }: { workspaceId: string }) {
  const queryClient = useQueryClient();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<WorkspaceRole>("member");
  const [error, setError] = useState<string | null>(null);
  const [removingMember, setRemovingMember] = useState<WorkspaceMember | null>(
    null,
  );

  const membersQuery = useQuery({
    queryKey: ["members", workspaceId],
    queryFn: async () => {
      const res = await apiClient.get<APIEnvelope<WorkspaceMember[]>>(
        `/workspaces/${workspaceId}/members`,
      );
      return res.data.data;
    },
  });

  const addMutation = useMutation({
    mutationFn: async () => {
      await apiClient.post(`/workspaces/${workspaceId}/members`, {
        email,
        role,
      });
    },
    onSuccess: async () => {
      setEmail("");
      setError(null);
      await queryClient.invalidateQueries({ queryKey: ["members", workspaceId] });
    },
    onError: (err) => setError(extractErrorMessage(err, "Failed to add member")),
  });

  const removeMutation = useMutation({
    mutationFn: async (userId: string) => {
      await apiClient.delete(`/workspaces/${workspaceId}/members/${userId}`);
    },
    onSuccess: async () => {
      setRemovingMember(null);
      await queryClient.invalidateQueries({ queryKey: ["members", workspaceId] });
    },
  });

  return (
    <Card variant="outlined">
      <CardContent className="flex flex-col gap-4" sx={{ p: 3 }}>
        <div>
          <h2 className="text-base font-bold text-slate-900">
            Workspace Members
          </h2>
          <p className="text-xs text-slate-500 mt-0.5">
            Collaborate with engineers in this workspace with role-based access control.
          </p>
        </div>

        {error && <Alert severity="error">{error}</Alert>}

        <form
          onSubmit={(e) => {
            e.preventDefault();
            addMutation.mutate();
          }}
          className="flex flex-wrap gap-2.5"
        >
          <TextField
            size="small"
            type="email"
            label="User Email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            className="flex-1 min-w-56"
          />
          <FormControl size="small" sx={{ minWidth: 120 }}>
            <InputLabel>Role</InputLabel>
            <Select
              label="Role"
              value={role}
              onChange={(e) => setRole(e.target.value as WorkspaceRole)}
            >
              <MenuItem value="member">Member</MenuItem>
              <MenuItem value="admin">Admin</MenuItem>
            </Select>
          </FormControl>
          <Button
            type="submit"
            variant="contained"
            startIcon={<PersonAddRounded />}
            disabled={addMutation.isPending}
          >
            Add Member
          </Button>
        </form>

        <div className="flex flex-col gap-2">
          {(membersQuery.data ?? []).map((m) => {
            const initials = (m.full_name || m.email)
              .split(" ")
              .map((p) => p[0])
              .join("")
              .slice(0, 2)
              .toUpperCase();
            return (
              <div
                key={m.user_id}
                className="flex items-center justify-between px-3.5 py-2.5 rounded-xl border border-slate-200 bg-slate-50/40"
              >
                <div className="flex items-center gap-3 min-w-0">
                  <Avatar
                    sx={{
                      width: 32,
                      height: 32,
                      fontSize: 12,
                      fontWeight: 700,
                      bgcolor: m.role === "owner" ? "#2563eb" : "#475569",
                    }}
                  >
                    {initials}
                  </Avatar>
                  <div className="min-w-0">
                    <p className="text-sm font-semibold text-slate-900 truncate">
                      {m.full_name}
                    </p>
                    <p className="text-xs text-slate-500 truncate">{m.email}</p>
                  </div>
                </div>
                <div className="flex items-center gap-2 shrink-0">
                  <Chip
                    size="small"
                    label={m.role}
                    color={m.role === "owner" ? "primary" : "default"}
                    variant={m.role === "owner" ? "filled" : "outlined"}
                    sx={{ textTransform: "capitalize" }}
                  />
                  {m.role !== "owner" && (
                    <IconButton
                      size="small"
                      color="error"
                      onClick={() => setRemovingMember(m)}
                    >
                      <DeleteOutlineRounded fontSize="small" />
                    </IconButton>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      </CardContent>

      <ConfirmDialog
        open={Boolean(removingMember)}
        title="Remove workspace member?"
        description={`Remove ${removingMember?.full_name} (${removingMember?.email}) from this workspace?`}
        confirmLabel="Remove Member"
        loading={removeMutation.isPending}
        onClose={() => setRemovingMember(null)}
        onConfirm={() => {
          if (removingMember) removeMutation.mutate(removingMember.user_id);
        }}
      />
    </Card>
  );
}

function ProfileTab() {
  const { user, refreshUser } = useAuth();
  const [fullName, setFullName] = useState(user?.full_name ?? "");
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const initials = (fullName || user?.full_name || "TF")
    .split(" ")
    .map((p) => p[0])
    .join("")
    .slice(0, 2)
    .toUpperCase();

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      await apiClient.patch<APIEnvelope<User>>("/me", {
        full_name: fullName,
        avatar_url: user?.avatar_url ?? "",
      });
      await refreshUser();
      setSaved(true);
      setTimeout(() => setSaved(false), 2200);
    } catch (err) {
      setError(extractErrorMessage(err, "Failed to update profile"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card variant="outlined" sx={{ maxWidth: 540 }}>
      <CardContent sx={{ p: 3 }}>
        <form onSubmit={handleSave} className="flex flex-col gap-4">
          <div className="flex items-center gap-3 pb-2 border-b border-slate-100">
            <Avatar
              sx={{
                width: 44,
                height: 44,
                bgcolor: "primary.main",
                fontWeight: 700,
              }}
            >
              {initials}
            </Avatar>
            <div>
              <h2 className="text-base font-bold text-slate-900">
                Personal Profile
              </h2>
              <p className="text-xs text-slate-500">{user?.email}</p>
            </div>
          </div>

          {error && <Alert severity="error">{error}</Alert>}
          {saved && <Alert severity="success">Profile updated!</Alert>}

          <TextField
            label="Full Name"
            required
            fullWidth
            value={fullName}
            onChange={(e) => setFullName(e.target.value)}
          />
          <TextField
            label="Email"
            disabled
            fullWidth
            value={user?.email ?? ""}
          />
          <div>
            <Button type="submit" variant="contained" disabled={saving}>
              {saving ? "Saving..." : "Save Profile"}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}
