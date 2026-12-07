import {
  AutoAwesomeRounded,
  SecurityRounded,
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

export default function SignupPage() {
  const navigate = useNavigate();
  const { register } = useAuth();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fullName, setFullName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setLoading(true);
    try {
      await register(fullName, email, password);
      navigate("/app/projects", { replace: true });
    } catch (err) {
      setError(extractErrorMessage(err, "Registration failed"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen w-full grid md:grid-cols-2 bg-slate-50">
      {/* Showcase Panel */}
      <div className="hidden md:flex flex-col justify-between p-12 lg:p-16 bg-[#0b1120] tf-dark-grid text-white relative overflow-hidden">
        <div className="pointer-events-none absolute -top-24 -left-24 w-96 h-96 rounded-full bg-indigo-600/20 blur-3xl" />
        <div className="pointer-events-none absolute -bottom-24 -right-24 w-96 h-96 rounded-full bg-blue-600/20 blur-3xl" />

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
          <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-indigo-500/15 border border-indigo-400/30 text-indigo-300 text-xs font-semibold mb-5">
            <AutoAwesomeRounded sx={{ fontSize: 14 }} />
            Built for AI Engineering Teams
          </span>

          <h1 className="text-3xl lg:text-4xl font-extrabold leading-tight tracking-tight">
            Your AI Engineering Command Center.
          </h1>
          <p className="text-slate-300 text-sm leading-relaxed mt-4">
            Create a workspace, connect your GitHub repository or local repo, generate an MCP key, and let AI agents solve issues via reviewable diffs and Pull Requests.
          </p>

          <div className="mt-8 grid grid-cols-1 gap-3">
            <div className="rounded-2xl border border-slate-800 bg-slate-900/80 p-4 flex items-start gap-3">
              <SecurityRounded sx={{ fontSize: 19, color: "#34d399", mt: "2px" }} />
              <div>
                <p className="text-xs font-bold text-slate-100">
                  Encrypted BYOK Secrets &amp; Scoped Run Tokens
                </p>
                <p className="text-xs text-slate-400 mt-0.5">
                  AES-256-GCM workspace vault + short-lived MCP sandbox tokens with strict human-in-the-loop merge guardrails.
                </p>
              </div>
            </div>
          </div>
        </div>

        <p className="relative z-10 text-xs text-slate-500">
          Personal workspace provisioned automatically on signup.
        </p>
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
                Create your account
              </h2>
              <p className="text-sm text-slate-500 mt-1">
                Includes a personal workspace ready for MCP &amp; projects
              </p>
            </div>

            {error && <Alert severity="error">{error}</Alert>}

            <TextField
              label="Full name"
              placeholder="Alex Rivera"
              fullWidth
              required
              value={fullName}
              onChange={(e) => setFullName(e.target.value)}
            />

            <TextField
              label="Work email"
              type="email"
              placeholder="alex@company.com"
              fullWidth
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />

            <TextField
              label="Password"
              type={showPassword ? "text" : "password"}
              placeholder="At least 8 characters"
              fullWidth
              required
              slotProps={{
                htmlInput: { minLength: 8 },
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
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />

            <Button
              type="submit"
              variant="contained"
              size="large"
              fullWidth
              disabled={loading}
              sx={{ py: 1.3, mt: 0.5 }}
            >
              {loading ? (
                <CircularProgress size={22} color="inherit" />
              ) : (
                "Create workspace & sign in"
              )}
            </Button>

            <p className="text-center text-sm text-slate-500 mt-2">
              Already have an account?{" "}
              <Link
                to="/login"
                className="text-blue-600 font-semibold hover:underline"
              >
                Sign in
              </Link>
            </p>
          </form>
        </div>
      </div>
    </div>
  );
}
