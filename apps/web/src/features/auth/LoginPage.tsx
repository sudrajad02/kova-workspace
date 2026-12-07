import {
  AutoAwesomeRounded,
  CheckCircleRounded,
  TerminalRounded,
  Visibility,
  VisibilityOff,
} from "@mui/icons-material";
import {
  Alert,
  Button,
  CircularProgress,
  IconButton,
  InputAdornment,
  TextField,
} from "@mui/material";
import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { extractErrorMessage } from "../../shared/api/client";
import { useAuth } from "./AuthContext";

export default function LoginPage() {
  const navigate = useNavigate();
  const { login } = useAuth();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setLoading(true);
    try {
      await login(email, password);
      navigate("/app/board", { replace: true });
    } catch (err) {
      setError(extractErrorMessage(err, "Invalid email or password"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen w-full grid md:grid-cols-2 bg-slate-50">
      {/* Showcase Panel */}
      <div className="hidden md:flex flex-col justify-between p-12 lg:p-16 bg-[#0b1120] tf-dark-grid text-white relative overflow-hidden">
        <div className="pointer-events-none absolute -top-24 -left-24 w-96 h-96 rounded-full bg-blue-600/20 blur-3xl" />
        <div className="pointer-events-none absolute -bottom-24 -right-24 w-96 h-96 rounded-full bg-indigo-600/20 blur-3xl" />

        <div className="relative z-10 flex items-center gap-3">
          <img
            src="/assets/logo-icon.svg"
            className="w-10 h-10 rounded-xl shadow-md"
            alt="Kova Logo"
          />
          <div>
            <span className="text-xl font-extrabold tracking-tight block leading-none">
              Kova
            </span>
            <span className="text-xs text-slate-400">
              AI-Native Issue &amp; Agent Workspace
            </span>
          </div>
        </div>

        <div className="relative z-10 max-w-md my-auto py-8">
          <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-blue-500/15 border border-blue-400/30 text-blue-300 text-xs font-semibold mb-5">
            <AutoAwesomeRounded sx={{ fontSize: 14 }} />
            Hybrid MCP + Sandbox Orchestrator
          </span>

          <h1 className="text-3xl lg:text-4xl font-extrabold leading-tight tracking-tight">
            Ship issues faster with MCP &amp; AI Agents.
          </h1>
          <p className="text-slate-300 text-sm leading-relaxed mt-4">
            Connect Cursor, Claude Code, Codex, or Antigravity via Streamable HTTP MCP and dispatch isolated git worktree or Docker sandbox runs directly from your Kanban board.
          </p>

          {/* Mini Workflow Preview Card */}
          <div className="mt-8 rounded-2xl border border-slate-800 bg-slate-900/90 p-4 shadow-2xl">
            <div className="flex items-center justify-between text-xs pb-3 border-b border-slate-800">
              <span className="inline-flex items-center gap-2 font-mono text-slate-200 font-semibold">
                <TerminalRounded sx={{ fontSize: 15, color: "#60a5fa" }} />
                TF-14 · Local Worktree Ready
              </span>
              <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-emerald-500/15 text-emerald-300 border border-emerald-500/30 text-[10px] font-semibold">
                <CheckCircleRounded sx={{ fontSize: 12 }} />
                Succeeded
              </span>
            </div>
            <div className="pt-3 font-mono text-[11px] text-slate-300 flex flex-col gap-1">
              <div>
                <span className="text-slate-500">branch:</span>{" "}
                <span className="text-sky-300">todoflow/tf-14-oauth-middleware</span>
              </div>
              <div>
                <span className="text-slate-500">diff:</span>{" "}
                <span className="text-emerald-400">+142</span>{" "}
                <span className="text-rose-400">-18</span> across 3 files
              </div>
            </div>
          </div>
        </div>

        <div className="relative z-10 flex flex-wrap items-center gap-2 text-xs text-slate-400">
          <span>Compatible with:</span>
          {["Cursor", "Claude Code", "Codex", "Antigravity"].map((tool) => (
            <span
              key={tool}
              className="px-2.5 py-1 rounded-lg bg-slate-800/80 border border-slate-700/80 text-slate-300 font-medium"
            >
              {tool}
            </span>
          ))}
        </div>
      </div>

      {/* Form Panel */}
      <div className="flex items-center justify-center px-6 py-12 bg-slate-50 tf-dot-grid">
        <div className="w-full max-w-md bg-white rounded-3xl border border-slate-200/90 p-8 shadow-sm">
          <div className="flex md:hidden items-center gap-2.5 mb-6">
            <img src="/assets/logo-icon.svg" className="w-9 h-9 rounded-lg" alt="Kova Logo" />
            <span className="text-lg font-extrabold text-slate-900">Kova</span>
          </div>

          <form onSubmit={handleSubmit} className="flex flex-col gap-4">
            <div className="mb-1">
              <h2 className="text-2xl font-extrabold text-slate-900 tracking-tight">
                Welcome back
              </h2>
              <p className="text-sm text-slate-500 mt-1">
                Sign in to your Kova workspace
              </p>
            </div>

            {error && <Alert severity="error">{error}</Alert>}

            <TextField
              label="Email"
              type="email"
              placeholder="you@company.com"
              fullWidth
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />

            <TextField
              label="Password"
              type={showPassword ? "text" : "password"}
              placeholder="Your password"
              fullWidth
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              slotProps={{
                input: {
                  endAdornment: (
                    <InputAdornment position="end">
                      <IconButton
                        onClick={() => setShowPassword((prev) => !prev)}
                        edge="end"
                      >
                        {showPassword ? <VisibilityOff /> : <Visibility />}
                      </IconButton>
                    </InputAdornment>
                  ),
                },
              }}
            />

            <Button
              type="submit"
              variant="contained"
              size="large"
              fullWidth
              disabled={loading}
              sx={{ py: 1.3, mt: 0.5 }}
            >
              {loading ? <CircularProgress size={22} color="inherit" /> : "Sign in"}
            </Button>

            <p className="text-center text-sm text-slate-500 mt-2">
              Don&apos;t have an account?{" "}
              <Link
                to="/signup"
                className="text-blue-600 font-semibold hover:underline"
              >
                Create account
              </Link>
            </p>
          </form>
        </div>
      </div>
    </div>
  );
}
