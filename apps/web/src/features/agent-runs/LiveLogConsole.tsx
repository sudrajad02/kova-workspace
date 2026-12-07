import {
  CancelRounded,
  CheckCircleOutlineRounded,
  CheckRounded,
  ContentCopyRounded,
  KeyboardArrowDownRounded,
  TerminalRounded,
  VisibilityOffOutlined,
  VisibilityOutlined,
  WarningAmberRounded,
} from "@mui/icons-material";
import { Button } from "@mui/material";
import { useEffect, useMemo, useRef, useState } from "react";
import { TOKEN_STORAGE_KEY } from "../../shared/api/client";
import type { AgentRunEvent, AgentRunStatus } from "../../shared/api/types";
import { DiffStatStrip } from "../../shared/components/DiffViewer";

const API_BASE_URL =
  import.meta.env.VITE_API_BASE_URL || "http://localhost:8080/api/v1";

type Props = {
  workspaceId: string;
  runId: string;
  status: AgentRunStatus;
  workerOnline?: boolean;
  onCancel?: () => void;
  cancelling?: boolean;
  onTerminalEvent?: (nextStatus?: string) => void;
  maxHeightClass?: string;
};

type ParsedLine = {
  tag: string;
  tagTone: string;
  text: string;
  colorClass: string;
  isThought?: boolean;
  tokens?: { inTok: string; outTok: string };
};

function isTerminal(status: string): boolean {
  return status === "succeeded" || status === "failed" || status === "cancelled";
}

function formatRunnerJSONLine(raw: string): ParsedLine | null {
  const trimmed = raw.trim();
  if (!trimmed.startsWith("{")) return null;
  try {
    const obj = JSON.parse(trimmed) as Record<string, unknown>;
    const type = String(obj.type ?? "");

    // Codex CLI --json events
    if (type === "thread.started") {
      return {
        tag: "CODEX",
        tagTone: "bg-sky-500/15 text-sky-300 border-sky-500/30",
        text: `Session started (${String(obj.thread_id ?? "")})`,
        colorClass: "text-sky-200",
      };
    }
    if (type === "turn.started") {
      return {
        tag: "CODEX",
        tagTone: "bg-sky-500/15 text-sky-300 border-sky-500/30",
        text: "Agent turn started...",
        colorClass: "text-sky-200",
      };
    }
    if (type === "turn.completed") {
      const usage = obj.usage as Record<string, unknown> | undefined;
      const inTok = String(usage?.input_tokens ?? "?");
      const outTok = String(usage?.output_tokens ?? "?");
      return {
        tag: "CODEX",
        tagTone: "bg-emerald-500/15 text-emerald-300 border-emerald-500/30",
        text: "Turn completed",
        colorClass: "text-emerald-300",
        tokens: { inTok, outTok },
      };
    }
    if (type === "error") {
      return {
        tag: "ERR",
        tagTone: "bg-rose-500/15 text-rose-300 border-rose-500/30",
        text: String(obj.message ?? trimmed),
        colorClass: "text-rose-300",
      };
    }
    if ((type === "item.started" || type === "item.completed") && obj.item) {
      const item = obj.item as Record<string, unknown>;
      const itemType = String(item.type ?? "");
      if (itemType === "command_execution") {
        const cmd = String(item.command ?? "");
        if (type === "item.started") {
          return {
            tag: "CMD",
            tagTone: "bg-amber-500/15 text-amber-300 border-amber-500/30",
            text: `$ ${cmd}`,
            colorClass: "text-amber-200",
          };
        }
        const exitCode = item.exit_code ?? 0;
        const out = String(item.aggregated_output ?? "").trim();
        return {
          tag: `CMD:${exitCode}`,
          tagTone:
            exitCode === 0
              ? "bg-slate-700/80 text-slate-300 border-slate-600"
              : "bg-rose-500/15 text-rose-300 border-rose-500/30",
          text: out ? `$ ${cmd}\n${out}` : `$ ${cmd} (exit ${exitCode})`,
          colorClass: exitCode === 0 ? "text-slate-200" : "text-rose-300",
        };
      }
      if (itemType === "agent_message" || itemType === "reasoning") {
        const text = String(item.text ?? "");
        if (text) {
          return {
            tag: itemType === "reasoning" ? "THINK" : "AGENT",
            tagTone:
              itemType === "reasoning"
                ? "bg-slate-800 text-slate-400 border-slate-700"
                : "bg-emerald-500/15 text-emerald-300 border-emerald-500/30",
            text,
            colorClass:
              itemType === "reasoning" ? "text-slate-400 italic" : "text-emerald-100",
            isThought: itemType === "reasoning",
          };
        }
      }
      if (itemType === "mcp_tool_call") {
        const tool = `${String(item.server ?? "mcp")}.${String(item.tool ?? "")}`;
        return {
          tag: "MCP",
          tagTone: "bg-indigo-500/15 text-indigo-300 border-indigo-500/30",
          text: `${tool} (${String(item.status ?? type)})`,
          colorClass: "text-indigo-200",
        };
      }
    }

    // Claude Code stream-json events
    if (type === "assistant" && obj.message) {
      const msg = obj.message as Record<string, unknown>;
      const content = Array.isArray(msg.content) ? msg.content : [];
      const texts = content
        .map((c) => {
          const part = c as Record<string, unknown>;
          if (part.type === "text") return String(part.text ?? "");
          if (part.type === "tool_use") return `[tool] ${String(part.name ?? "")}`;
          return "";
        })
        .filter(Boolean);
      if (texts.length > 0) {
        return {
          tag: "CLAUDE",
          tagTone: "bg-emerald-500/15 text-emerald-300 border-emerald-500/30",
          text: texts.join("\n"),
          colorClass: "text-emerald-100",
        };
      }
    }
    if (type === "result" && typeof obj.result === "string") {
      return {
        tag: "RESULT",
        tagTone: "bg-emerald-500/20 text-emerald-200 border-emerald-500/40",
        text: obj.result,
        colorClass: "text-emerald-200 font-medium",
      };
    }
    if (type === "system" && typeof obj.subtype === "string") {
      const model = obj.model ? ` (${String(obj.model)})` : "";
      return {
        tag: "SYSTEM",
        tagTone: "bg-sky-500/15 text-sky-300 border-sky-500/30",
        text: `${String(obj.subtype)}${model}`,
        colorClass: "text-sky-200",
      };
    }
  } catch {
    return null;
  }
  return null;
}

function formatEventLine(ev: AgentRunEvent): ParsedLine {
  const payload = ev.payload as Record<string, unknown>;
  switch (ev.event_type) {
    case "stderr": {
      const raw = String(payload.line ?? JSON.stringify(payload));
      return {
        tag: "ERR",
        tagTone: "bg-rose-500/15 text-rose-300 border-rose-500/30",
        text: raw,
        colorClass: "text-rose-300",
      };
    }
    case "stdout": {
      const raw = String(payload.line ?? JSON.stringify(payload));
      const parsed = formatRunnerJSONLine(raw);
      if (parsed) return parsed;
      return {
        tag: "OUT",
        tagTone: "bg-slate-800 text-slate-400 border-slate-700",
        text: raw,
        colorClass: "text-slate-100",
      };
    }
    case "status": {
      const st = String(payload.status ?? "");
      const msg = String(payload.message ?? "");
      const tagTone =
        st === "failed"
          ? "bg-rose-500/15 text-rose-300 border-rose-500/30"
          : st === "succeeded"
            ? "bg-emerald-500/15 text-emerald-300 border-emerald-500/30"
            : "bg-sky-500/15 text-sky-300 border-sky-500/30";
      return {
        tag: st ? `STATUS:${st}` : "STATUS",
        tagTone,
        text: msg || JSON.stringify(payload),
        colorClass:
          st === "failed"
            ? "text-rose-300 font-medium"
            : st === "succeeded"
              ? "text-emerald-200 font-medium"
              : "text-sky-200 font-medium",
      };
    }
    default:
      return {
        tag: ev.event_type.toUpperCase(),
        tagTone: "bg-indigo-500/15 text-indigo-300 border-indigo-500/30",
        text: JSON.stringify(payload),
        colorClass: "text-indigo-200",
      };
  }
}

function ConsoleMessageBody({
  text,
  colorClass,
}: {
  text: string;
  colorClass: string;
}) {
  // Split fenced ```...``` blocks inside console messages so raw ```text fences look clean
  const fenceRegex = /```(?:[a-zA-Z0-9_-]*)\r?\n([\s\S]*?)```/g;
  const parts: { kind: "text" | "fence"; value: string }[] = [];
  let lastIndex = 0;
  let match: RegExpExecArray | null;

  while ((match = fenceRegex.exec(text)) !== null) {
    if (match.index > lastIndex) {
      parts.push({ kind: "text", value: text.slice(lastIndex, match.index).trimEnd() });
    }
    parts.push({ kind: "fence", value: match[1].trimEnd() });
    lastIndex = match.index + match[0].length;
  }
  if (lastIndex < text.length) {
    parts.push({ kind: "text", value: text.slice(lastIndex) });
  }

  if (parts.length === 0) {
    return <span className={`whitespace-pre-wrap ${colorClass}`}>{text}</span>;
  }

  return (
    <div className="flex flex-col gap-2 min-w-0">
      {parts.map((part, pIdx) => {
        if (part.kind === "fence") {
          const looksLikeStat =
            /\|\s*\d+\s+[+-]+/.test(part.value) ||
            /\d+\s+files?\s+changed/.test(part.value);
          if (looksLikeStat) {
            return <DiffStatStrip key={pIdx} diffStat={part.value} />;
          }
          return (
            <pre
              key={pIdx}
              className="rounded-lg bg-slate-900/90 border border-slate-800 px-3 py-2 text-[11px] text-slate-200 overflow-x-auto whitespace-pre-wrap"
            >
              {part.value}
            </pre>
          );
        }

        // Format inline backticks cleanly inside console text
        const inlineParts = part.value.split(/(`[^`\n]+`)/g);
        return (
          <span key={pIdx} className={`whitespace-pre-wrap break-words ${colorClass}`}>
            {inlineParts.map((seg, sIdx) =>
              seg.startsWith("`") && seg.endsWith("`") ? (
                <code
                  key={sIdx}
                  className="px-1.5 py-0.5 mx-0.5 rounded bg-slate-800 text-sky-200 border border-slate-700/80 text-[11px]"
                >
                  {seg.slice(1, -1)}
                </code>
              ) : (
                seg
              ),
            )}
          </span>
        );
      })}
    </div>
  );
}

export default function LiveLogConsole(props: Props) {
  return <LiveLogConsoleInner key={`${props.workspaceId}-${props.runId}`} {...props} />;
}

function LiveLogConsoleInner({
  workspaceId,
  runId,
  status,
  workerOnline,
  onCancel,
  cancelling = false,
  onTerminalEvent,
  maxHeightClass = "max-h-96",
}: Props) {
  const [events, setEvents] = useState<AgentRunEvent[]>([]);
  const [streamWorkerOnline, setStreamWorkerOnline] = useState<boolean | undefined>(
    undefined,
  );
  const [connState, setConnState] = useState<
    "connecting" | "live" | "done" | "error"
  >("connecting");
  const [streamError, setStreamError] = useState<string | null>(null);
  const [hideThoughts, setHideThoughts] = useState(false);
  const [copiedLogs, setCopiedLogs] = useState(false);

  const scrollContainerRef = useRef<HTMLDivElement | null>(null);
  const bottomRef = useRef<HTMLDivElement | null>(null);
  const onTerminalRef = useRef(onTerminalEvent);
  const statusRef = useRef(status);

  useEffect(() => {
    onTerminalRef.current = onTerminalEvent;
    statusRef.current = status;
  }, [onTerminalEvent, status]);

  useEffect(() => {
    const controller = new AbortController();
    let cancelled = false;

    const connect = async () => {
      try {
        const token = localStorage.getItem(TOKEN_STORAGE_KEY);
        const res = await fetch(
          `${API_BASE_URL}/workspaces/${workspaceId}/agent-runs/${runId}/stream`,
          {
            headers: token ? { Authorization: `Bearer ${token}` } : {},
            signal: controller.signal,
          },
        );
        if (!res.ok || !res.body) {
          throw new Error(`Stream unavailable (HTTP ${res.status})`);
        }

        if (!cancelled) {
          setConnState(isTerminal(statusRef.current) ? "done" : "live");
        }

        const reader = res.body.getReader();
        const decoder = new TextDecoder();
        let buffer = "";
        let currentEvent = "message";
        const dataLines: string[] = [];

        const dispatchFrame = () => {
          if (dataLines.length === 0) return;
          const rawData = dataLines.join("\n");
          dataLines.length = 0;

          if (currentEvent === "worker_status") {
            try {
              const wsObj = JSON.parse(rawData) as { worker_online?: boolean };
              if (typeof wsObj.worker_online === "boolean") {
                setStreamWorkerOnline(wsObj.worker_online);
              }
            } catch {
              // ignore malformed payload
            }
          } else if (currentEvent === "agent_event") {
            try {
              const ev = JSON.parse(rawData) as AgentRunEvent;
              setEvents((prev) => {
                if (prev.some((p) => p.seq === ev.seq)) return prev;
                return [...prev, ev];
              });
            } catch {
              // ignore malformed line
            }
          } else if (currentEvent === "done") {
            setConnState("done");
            try {
              const doneObj = JSON.parse(rawData) as { status?: string };
              onTerminalRef.current?.(doneObj.status);
            } catch {
              onTerminalRef.current?.();
            }
          }
          currentEvent = "message";
        };

        while (!cancelled) {
          const { done, value } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });

          const lines = buffer.split(/\r?\n/);
          buffer = lines.pop() ?? "";

          for (const line of lines) {
            if (line === "") {
              dispatchFrame();
            } else if (line.startsWith(":")) {
              // heartbeat comment
            } else if (line.startsWith("event:")) {
              currentEvent = line.slice("event:".length).trim();
            } else if (line.startsWith("data:")) {
              dataLines.push(line.slice("data:".length).trimStart());
            }
          }
        }
        dispatchFrame();
        if (!cancelled) {
          setConnState("done");
        }
      } catch (err) {
        if (cancelled || controller.signal.aborted) return;
        setConnState("error");
        setStreamError(
          err instanceof Error ? err.message : "Failed to stream logs",
        );
      }
    };

    void connect();

    return () => {
      cancelled = true;
      controller.abort();
    };
  }, [workspaceId, runId]);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [events.length]);

  const parsedEvents = useMemo(
    () => events.map((ev) => ({ ev, fmt: formatEventLine(ev) })),
    [events],
  );

  const hasThoughts = useMemo(
    () => parsedEvents.some((p) => p.fmt.isThought),
    [parsedEvents],
  );

  const visibleEvents = useMemo(
    () =>
      hideThoughts
        ? parsedEvents.filter((p) => !p.fmt.isThought)
        : parsedEvents,
    [parsedEvents, hideThoughts],
  );

  const active = !isTerminal(status);
  const effectiveWorkerOnline = streamWorkerOnline ?? workerOnline;
  const queuedWithoutWorker =
    status === "queued" &&
    (effectiveWorkerOnline === false ||
      events.some(
        (ev) =>
          (ev.payload as Record<string, unknown>)?.worker_online === false,
      ));

  const handleCopyLogs = async () => {
    const text = parsedEvents
      .map(({ ev, fmt }) => `[${ev.seq}] ${fmt.tag} ${fmt.text}`)
      .join("\n");
    await navigator.clipboard.writeText(text);
    setCopiedLogs(true);
    setTimeout(() => setCopiedLogs(false), 1600);
  };

  return (
    <div className="rounded-2xl border border-slate-800 bg-[#0b1120] text-slate-100 overflow-hidden shadow-sm">
      <div className="px-3.5 py-2.5 border-b border-slate-800/90 bg-slate-900/95 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2.5">
          <div className="w-6 h-6 rounded-md bg-slate-800 border border-slate-700 flex items-center justify-center">
            <TerminalRounded sx={{ fontSize: 14, color: "#94a3b8" }} />
          </div>
          <span className="text-xs font-semibold text-slate-100 tracking-tight">
            Agent Console
          </span>
          <span
            className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[10px] font-semibold border ${
              connState === "live"
                ? "bg-blue-500/15 text-blue-300 border-blue-500/30"
                : connState === "done"
                  ? "bg-emerald-500/15 text-emerald-300 border-emerald-500/30"
                  : connState === "error"
                    ? "bg-rose-500/15 text-rose-300 border-rose-500/30"
                    : "bg-slate-800 text-slate-300 border-slate-700"
            }`}
          >
            {connState === "live" ? (
              <span className="relative flex h-1.5 w-1.5">
                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-blue-400 opacity-75" />
                <span className="relative inline-flex rounded-full h-1.5 w-1.5 bg-blue-400" />
              </span>
            ) : connState === "done" ? (
              <CheckCircleOutlineRounded sx={{ fontSize: 12 }} />
            ) : null}
            {connState === "live"
              ? "Live Stream"
              : connState === "done"
                ? "Finished"
                : connState === "error"
                  ? "Disconnected"
                  : "Connecting"}
          </span>

          {events.length > 0 && (
            <span className="text-[10px] font-mono text-slate-500 hidden sm:inline">
              {visibleEvents.length} lines
            </span>
          )}
        </div>

        <div className="flex items-center gap-1.5">
          {hasThoughts && (
            <button
              type="button"
              onClick={() => setHideThoughts((v) => !v)}
              className="inline-flex items-center gap-1 px-2 py-1 rounded-md text-[11px] font-medium text-slate-400 hover:text-slate-100 hover:bg-slate-800 transition-colors cursor-pointer"
            >
              {hideThoughts ? (
                <>
                  <VisibilityOutlined sx={{ fontSize: 13 }} />
                  <span>Show thoughts</span>
                </>
              ) : (
                <>
                  <VisibilityOffOutlined sx={{ fontSize: 13 }} />
                  <span>Hide thoughts</span>
                </>
              )}
            </button>
          )}

          {events.length > 0 && (
            <>
              <button
                type="button"
                onClick={() => bottomRef.current?.scrollIntoView({ behavior: "smooth" })}
                title="Jump to latest"
                className="inline-flex items-center gap-1 px-2 py-1 rounded-md text-[11px] font-medium text-slate-400 hover:text-slate-100 hover:bg-slate-800 transition-colors cursor-pointer"
              >
                <KeyboardArrowDownRounded sx={{ fontSize: 14 }} />
              </button>

              <button
                type="button"
                onClick={() => void handleCopyLogs()}
                className="inline-flex items-center gap-1 px-2 py-1 rounded-md text-[11px] font-medium text-slate-400 hover:text-slate-100 hover:bg-slate-800 transition-colors cursor-pointer"
              >
                {copiedLogs ? (
                  <>
                    <CheckRounded sx={{ fontSize: 13 }} className="text-emerald-400" />
                    <span className="text-emerald-400">Copied</span>
                  </>
                ) : (
                  <>
                    <ContentCopyRounded sx={{ fontSize: 12 }} />
                    <span>Copy</span>
                  </>
                )}
              </button>
            </>
          )}

          {active && onCancel && (
            <Button
              size="small"
              color="error"
              variant="outlined"
              startIcon={<CancelRounded sx={{ fontSize: 14 }} />}
              disabled={cancelling}
              onClick={onCancel}
              sx={{
                py: 0.25,
                px: 1.25,
                fontSize: 11,
                borderColor: "rgba(244, 63, 94, 0.45)",
                color: "#fda4af",
                "&:hover": {
                  borderColor: "#fb7185",
                  backgroundColor: "rgba(244, 63, 94, 0.12)",
                },
              }}
            >
              {cancelling ? "Cancelling..." : "Cancel"}
            </Button>
          )}
        </div>
      </div>

      {queuedWithoutWorker && (
        <div className="px-3.5 py-2.5 bg-amber-950/80 border-b border-amber-800/70 flex items-start gap-2 text-xs text-amber-200">
          <WarningAmberRounded sx={{ fontSize: 16, color: "#fbbf24", mt: "1px" }} />
          <span>
            Worker is not running. Start{" "}
            <code className="px-1.5 py-0.5 rounded bg-amber-900/70 text-amber-100 font-mono text-[11px]">
              make dev-worker
            </code>{" "}
            (or{" "}
            <code className="px-1.5 py-0.5 rounded bg-amber-900/70 text-amber-100 font-mono text-[11px]">
              make dev
            </code>
            ) to process the queue.
          </span>
        </div>
      )}

      <div
        ref={scrollContainerRef}
        className={`p-3.5 overflow-y-auto font-mono text-[12px] flex flex-col gap-1.5 ${maxHeightClass}`}
      >
        {streamError && (
          <div className="text-rose-400 text-xs bg-rose-950/40 border border-rose-900/50 px-3 py-2 rounded-lg">
            {streamError}
          </div>
        )}
        {visibleEvents.length === 0 ? (
          <div className="text-slate-500 py-4 text-center text-xs">
            {active ? "Waiting for agent output..." : "No log events recorded."}
          </div>
        ) : (
          visibleEvents.map(({ ev, fmt }) => (
            <div
              key={ev.seq}
              className="grid grid-cols-[2.2rem_auto_1fr] items-start gap-2 leading-relaxed py-0.5 px-1.5 -mx-1.5 rounded-md hover:bg-slate-900/60 transition-colors"
            >
              <span className="text-slate-600 text-[10.5px] text-right select-none pt-0.5 tabular-nums">
                {String(ev.seq).padStart(2, "0")}
              </span>
              <span
                className={`px-1.5 py-0.5 rounded border text-[9.5px] font-bold tracking-wide uppercase select-none whitespace-nowrap ${fmt.tagTone}`}
              >
                {fmt.tag}
              </span>
              <div className="min-w-0">
                <ConsoleMessageBody text={fmt.text} colorClass={fmt.colorClass} />
                {fmt.tokens && (
                  <div className="inline-flex items-center gap-1.5 ml-2 align-middle">
                    <span className="px-1.5 py-0.5 rounded bg-slate-800/90 border border-slate-700 text-[10px] text-slate-300">
                      in: {fmt.tokens.inTok}
                    </span>
                    <span className="px-1.5 py-0.5 rounded bg-slate-800/90 border border-slate-700 text-[10px] text-slate-300">
                      out: {fmt.tokens.outTok}
                    </span>
                  </div>
                )}
              </div>
            </div>
          ))
        )}
        <div ref={bottomRef} />
      </div>
    </div>
  );
}
