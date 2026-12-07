import { AddRounded, BoltRounded, CloseRounded } from "@mui/icons-material";
import {
  Alert,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
  Select,
  TextField,
} from "@mui/material";
import { useState } from "react";
import type {
  AcceptanceCriterion,
  IssuePriority,
  IssueStatus,
} from "../../shared/api/types";
import { getLabelTone } from "../../shared/utils/format";

type Props = {
  open: boolean;
  projectKey?: string;
  autoDispatchOnTodo?: boolean;
  defaultStatus: IssueStatus;
  submitting: boolean;
  error: string | null;
  onClose: () => void;
  onSubmit: (payload: {
    title: string;
    description: string;
    status: IssueStatus;
    priority: IssuePriority;
    labels: string[];
    acceptance_criteria: AcceptanceCriterion[];
  }) => Promise<void>;
};

const SUGGESTED_LABELS = ["backend", "frontend", "mcp", "bug", "security", "docs"];

export default function NewIssueDialog({
  open,
  projectKey,
  autoDispatchOnTodo = false,
  defaultStatus,
  submitting,
  error,
  onClose,
  onSubmit,
}: Props) {
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [status, setStatus] = useState<IssueStatus>(defaultStatus);
  const [priority, setPriority] = useState<IssuePriority>("medium");
  const [labels, setLabels] = useState<string[]>([]);
  const [labelDraft, setLabelDraft] = useState("");
  const [criteria, setCriteria] = useState<AcceptanceCriterion[]>([]);
  const [criterionDraft, setCriterionDraft] = useState("");

  const addLabelsFromString = (raw: string) => {
    const incoming = raw
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    if (incoming.length === 0) return;
    setLabels((prev) => {
      const next = [...prev];
      for (const item of incoming) {
        if (!next.includes(item)) next.push(item);
      }
      return next;
    });
    setLabelDraft("");
  };

  const addCriterion = () => {
    const text = criterionDraft.trim();
    if (!text) return;
    setCriteria((prev) => [
      ...prev,
      { id: crypto.randomUUID(), text, completed: false },
    ]);
    setCriterionDraft("");
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const pendingLabels = labelDraft
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    const mergedLabels = Array.from(new Set([...labels, ...pendingLabels]));

    await onSubmit({
      title,
      description,
      status,
      priority,
      labels: mergedLabels,
      acceptance_criteria: criteria,
    });
    setTitle("");
    setDescription("");
    setLabels([]);
    setLabelDraft("");
    setCriteria([]);
    setCriterionDraft("");
  };

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm">
      <form onSubmit={handleSubmit}>
        <DialogTitle className="flex items-center justify-between gap-2 border-b border-slate-100">
          <div className="flex items-center gap-2.5">
            {projectKey && (
              <span className="px-2 py-0.5 rounded-md bg-slate-100 text-slate-700 font-mono text-xs font-bold">
                {projectKey}-new
              </span>
            )}
            <span className="text-base font-bold text-slate-900">
              Create Issue
            </span>
          </div>
        </DialogTitle>

        <DialogContent className="flex flex-col gap-4" sx={{ pt: 2.5 }}>
          {error && <Alert severity="error">{error}</Alert>}

          {autoDispatchOnTodo && status === "todo" && (
            <div className="px-3.5 py-2.5 rounded-xl bg-emerald-50 border border-emerald-200 flex items-center gap-2 text-xs text-emerald-800">
              <BoltRounded sx={{ fontSize: 16, color: "#059669" }} />
              <span>
                <strong>Auto-dispatch active:</strong> Creating this issue in{" "}
                <strong>Todo</strong> will immediately queue an AI agent run.
              </span>
            </div>
          )}

          <TextField
            autoFocus
            label="Title"
            placeholder="Implement Streamable HTTP auth middleware"
            required
            fullWidth
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />

          <TextField
            label="Specification (Markdown)"
            placeholder="Describe context, edge cases, and expected behavior..."
            multiline
            minRows={4}
            fullWidth
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <FormControl size="small" fullWidth>
              <InputLabel>Status</InputLabel>
              <Select
                label="Status"
                value={status}
                onChange={(e) => setStatus(e.target.value as IssueStatus)}
              >
                <MenuItem value="backlog">Backlog</MenuItem>
                <MenuItem value="todo">Todo</MenuItem>
                <MenuItem value="in_progress">In Progress</MenuItem>
                <MenuItem value="in_review">In Review</MenuItem>
                <MenuItem value="done">Done</MenuItem>
              </Select>
            </FormControl>

            <FormControl size="small" fullWidth>
              <InputLabel>Priority</InputLabel>
              <Select
                label="Priority"
                value={priority}
                onChange={(e) => setPriority(e.target.value as IssuePriority)}
              >
                <MenuItem value="low">Low</MenuItem>
                <MenuItem value="medium">Medium</MenuItem>
                <MenuItem value="high">High</MenuItem>
                <MenuItem value="urgent">Urgent</MenuItem>
              </Select>
            </FormControl>
          </div>

          {/* Interactive Label Chips */}
          <div>
            <p className="text-xs font-semibold text-slate-600 mb-1.5">Labels</p>
            {labels.length > 0 && (
              <div className="flex flex-wrap gap-1.5 mb-2">
                {labels.map((label) => {
                  const tone = getLabelTone(label);
                  return (
                    <span
                      key={label}
                      className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-xs font-semibold border"
                      style={{
                        backgroundColor: tone.bg,
                        color: tone.text,
                        borderColor: tone.border,
                      }}
                    >
                      {label}
                      <button
                        type="button"
                        onClick={() =>
                          setLabels((prev) => prev.filter((l) => l !== label))
                        }
                        className="hover:opacity-70 cursor-pointer"
                      >
                        <CloseRounded sx={{ fontSize: 13 }} />
                      </button>
                    </span>
                  );
                })}
              </div>
            )}

            <TextField
              size="small"
              fullWidth
              placeholder="Type label and press Enter (e.g. backend, mcp)"
              value={labelDraft}
              onChange={(e) => setLabelDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === ",") {
                  e.preventDefault();
                  addLabelsFromString(labelDraft);
                }
              }}
            />
            <div className="flex flex-wrap items-center gap-1.5 mt-1.5">
              <span className="text-[11px] text-slate-400">Quick add:</span>
              {SUGGESTED_LABELS.filter((s) => !labels.includes(s)).map((tag) => (
                <button
                  key={tag}
                  type="button"
                  onClick={() => setLabels((prev) => [...prev, tag])}
                  className="px-2 py-0.5 rounded-md bg-slate-100 hover:bg-slate-200 text-[11px] font-medium text-slate-600 transition-colors cursor-pointer"
                >
                  + {tag}
                </button>
              ))}
            </div>
          </div>

          {/* Quick Acceptance Criteria */}
          <div>
            <p className="text-xs font-semibold text-slate-600 mb-1.5">
              Acceptance Criteria (Optional)
            </p>
            {criteria.length > 0 && (
              <div className="flex flex-col gap-1 mb-2">
                {criteria.map((c) => (
                  <div
                    key={c.id}
                    className="flex items-center justify-between gap-2 px-2.5 py-1 rounded-lg bg-slate-50 border border-slate-200/70 text-xs text-slate-700"
                  >
                    <span>{c.text}</span>
                    <IconButton
                      size="small"
                      onClick={() =>
                        setCriteria((prev) => prev.filter((it) => it.id !== c.id))
                      }
                    >
                      <CloseRounded sx={{ fontSize: 14 }} />
                    </IconButton>
                  </div>
                ))}
              </div>
            )}
            <div className="flex gap-2">
              <TextField
                size="small"
                fullWidth
                placeholder="Add acceptance criterion and press Enter..."
                value={criterionDraft}
                onChange={(e) => setCriterionDraft(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    addCriterion();
                  }
                }}
              />
              <Button
                size="small"
                variant="outlined"
                startIcon={<AddRounded />}
                onClick={addCriterion}
              >
                Add
              </Button>
            </div>
          </div>
        </DialogContent>

        <DialogActions sx={{ px: 3, pb: 2.5, borderTop: "1px solid #f1f5f9", pt: 2 }}>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="contained" disabled={submitting}>
            {submitting ? "Creating..." : "Create Issue"}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}
