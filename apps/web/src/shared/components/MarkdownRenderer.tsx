import { CheckRounded, ContentCopyRounded } from "@mui/icons-material";
import { useState, type ReactNode } from "react";

type Block =
  | { type: "code"; lang: string; content: string }
  | { type: "heading"; level: number; text: string }
  | { type: "blockquote"; lines: string[] }
  | { type: "ul"; items: { text: string; checked?: boolean }[] }
  | { type: "ol"; items: string[] }
  | { type: "hr" }
  | { type: "paragraph"; lines: string[] };

function parseMarkdownBlocks(raw: string): Block[] {
  const lines = raw.replace(/\r\n/g, "\n").split("\n");
  const blocks: Block[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];

    // Fenced code block
    const fenceMatch = line.match(/^```([a-zA-Z0-9_-]*)\s*$/);
    if (fenceMatch) {
      const lang = fenceMatch[1] || "text";
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !/^```\s*$/.test(lines[i])) {
        codeLines.push(lines[i]);
        i++;
      }
      if (i < lines.length) i++;
      blocks.push({ type: "code", lang, content: codeLines.join("\n") });
      continue;
    }

    if (line.trim() === "") {
      i++;
      continue;
    }

    // Horizontal rule
    if (/^\s*(?:---|\*\*\*|___)\s*$/.test(line)) {
      blocks.push({ type: "hr" });
      i++;
      continue;
    }

    // Heading
    const headingMatch = line.match(/^(#{1,4})\s+(.+)$/);
    if (headingMatch) {
      blocks.push({
        type: "heading",
        level: headingMatch[1].length,
        text: headingMatch[2],
      });
      i++;
      continue;
    }

    // Blockquote
    if (/^\s*>\s?/.test(line)) {
      const quoteLines: string[] = [];
      while (i < lines.length && /^\s*>\s?/.test(lines[i])) {
        quoteLines.push(lines[i].replace(/^\s*>\s?/, ""));
        i++;
      }
      blocks.push({ type: "blockquote", lines: quoteLines });
      continue;
    }

    // Unordered list
    if (/^\s*[-*+]\s+/.test(line)) {
      const items: { text: string; checked?: boolean }[] = [];
      while (i < lines.length && /^\s*[-*+]\s+/.test(lines[i])) {
        const rawItem = lines[i].replace(/^\s*[-*+]\s+/, "");
        const taskMatch = rawItem.match(/^\[( |x|X)\]\s+(.*)$/);
        if (taskMatch) {
          items.push({
            checked: taskMatch[1].toLowerCase() === "x",
            text: taskMatch[2],
          });
        } else {
          items.push({ text: rawItem });
        }
        i++;
      }
      blocks.push({ type: "ul", items });
      continue;
    }

    // Ordered list
    if (/^\s*\d+\.\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*\d+\.\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^\s*\d+\.\s+/, ""));
        i++;
      }
      blocks.push({ type: "ol", items });
      continue;
    }

    // Paragraph
    const paraLines: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== "" &&
      !/^```/.test(lines[i]) &&
      !/^(#{1,4})\s+/.test(lines[i]) &&
      !/^\s*>\s?/.test(lines[i]) &&
      !/^\s*[-*+]\s+/.test(lines[i]) &&
      !/^\s*\d+\.\s+/.test(lines[i]) &&
      !/^\s*(?:---|\*\*\*|___)\s*$/.test(lines[i])
    ) {
      paraLines.push(lines[i]);
      i++;
    }
    blocks.push({ type: "paragraph", lines: paraLines });
  }

  return blocks;
}

function isSafeHttpUrl(url: string): boolean {
  try {
    const parsed = new URL(url);
    return parsed.protocol === "http:" || parsed.protocol === "https:";
  } catch {
    return false;
  }
}

function renderInline(text: string, keyPrefix: string, dark = false): ReactNode[] {
  const tokenRegex =
    /(`[^`\n]+`|\*\*[^*\n]+\*\*|~~[^~\n]+~~|\*[^*\n]+\*|\[[^\]\n]+\]\(https?:\/\/[^\s)]+\)|https?:\/\/[^\s<>()]+[^\s<>().,;!?])/g;

  const nodes: ReactNode[] = [];
  let lastIndex = 0;
  let match: RegExpExecArray | null;
  let idx = 0;

  while ((match = tokenRegex.exec(text)) !== null) {
    if (match.index > lastIndex) {
      nodes.push(text.slice(lastIndex, match.index));
    }

    const token = match[0];
    const key = `${keyPrefix}-${idx++}`;

    if (token.startsWith("`") && token.endsWith("`")) {
      nodes.push(
        <code
          key={key}
          className={`px-1.5 py-0.5 rounded-md font-mono text-[0.82em] font-medium border break-all ${
            dark
              ? "bg-slate-800/90 text-sky-200 border-slate-700"
              : "bg-slate-100 text-slate-800 border-slate-200/80"
          }`}
        >
          {token.slice(1, -1)}
        </code>,
      );
    } else if (token.startsWith("**") && token.endsWith("**")) {
      nodes.push(
        <strong key={key} className="font-semibold">
          {renderInline(token.slice(2, -2), `${key}-b`, dark)}
        </strong>,
      );
    } else if (token.startsWith("~~") && token.endsWith("~~")) {
      nodes.push(
        <del key={key} className="line-through opacity-75">
          {renderInline(token.slice(2, -2), `${key}-s`, dark)}
        </del>,
      );
    } else if (token.startsWith("*") && token.endsWith("*")) {
      nodes.push(
        <em key={key} className="italic">
          {renderInline(token.slice(1, -1), `${key}-i`, dark)}
        </em>,
      );
    } else if (token.startsWith("[")) {
      const linkMatch = token.match(/^\[([^\]]+)\]\(([^)]+)\)$/);
      if (linkMatch && isSafeHttpUrl(linkMatch[2])) {
        nodes.push(
          <a
            key={key}
            href={linkMatch[2]}
            target="_blank"
            rel="noreferrer"
            className={`underline underline-offset-2 font-medium ${
              dark
                ? "text-sky-400 hover:text-sky-300"
                : "text-blue-600 hover:text-blue-700"
            }`}
          >
            {linkMatch[1]}
          </a>,
        );
      } else {
        nodes.push(token);
      }
    } else if (isSafeHttpUrl(token)) {
      nodes.push(
        <a
          key={key}
          href={token}
          target="_blank"
          rel="noreferrer"
          className={`underline underline-offset-2 break-all ${
            dark
              ? "text-sky-400 hover:text-sky-300"
              : "text-blue-600 hover:text-blue-700"
          }`}
        >
          {token}
        </a>,
      );
    } else {
      nodes.push(token);
    }

    lastIndex = match.index + token.length;
  }

  if (lastIndex < text.length) {
    nodes.push(text.slice(lastIndex));
  }

  return nodes;
}

function renderDiffStatOrCodeLine(line: string, idx: number, lang: string) {
  // Highlight git diff --stat style lines: " README.md | 10 +++++++++-"
  const statMatch = line.match(/^(\s*.+?\s*\|\s*\d+\s+)([+-]+)\s*$/);
  if (statMatch) {
    const plusCount = (statMatch[2].match(/\+/g) || []).length;
    const minusCount = (statMatch[2].match(/-/g) || []).length;
    return (
      <div key={idx} className="leading-relaxed">
        <span className="text-slate-200">{statMatch[1]}</span>
        {plusCount > 0 && (
          <span className="text-emerald-400 font-semibold">
            {"+".repeat(plusCount)}
          </span>
        )}
        {minusCount > 0 && (
          <span className="text-rose-400 font-semibold">
            {"-".repeat(minusCount)}
          </span>
        )}
      </div>
    );
  }

  // Summary line like " 1 file changed, 9 insertions(+), 1 deletion(-)"
  if (/\d+\s+files?\s+changed/.test(line)) {
    return (
      <div key={idx} className="text-slate-400 pt-1">
        {line}
      </div>
    );
  }

  if (lang === "diff") {
    if (line.startsWith("+") && !line.startsWith("+++")) {
      return (
        <div key={idx} className="bg-emerald-500/15 text-emerald-300 px-1 -mx-1 rounded">
          {line}
        </div>
      );
    }
    if (line.startsWith("-") && !line.startsWith("---")) {
      return (
        <div key={idx} className="bg-rose-500/15 text-rose-300 px-1 -mx-1 rounded">
          {line}
        </div>
      );
    }
    if (line.startsWith("@@")) {
      return (
        <div key={idx} className="text-sky-300">
          {line}
        </div>
      );
    }
  }

  return (
    <div key={idx} className="text-slate-100">
      {line || " "}
    </div>
  );
}

function CodeBlockCard({ lang, content }: { lang: string; content: string }) {
  const [copied, setCopied] = useState(false);

  const isDiffStat =
    /\|\s*\d+\s+[+-]+/.test(content) || /\d+\s+files?\s+changed/.test(content);
  const label = isDiffStat && lang === "text" ? "git diff --stat" : lang || "text";

  const handleCopy = async () => {
    await navigator.clipboard.writeText(content);
    setCopied(true);
    setTimeout(() => setCopied(false), 1600);
  };

  return (
    <div className="my-2 rounded-xl overflow-hidden border border-slate-800/90 bg-slate-950 shadow-xs">
      <div className="px-3 py-1.5 bg-slate-900/90 border-b border-slate-800 flex items-center justify-between gap-2">
        <span className="text-[10px] font-mono font-semibold uppercase tracking-wider text-slate-400">
          {label}
        </span>
        <button
          type="button"
          onClick={() => void handleCopy()}
          className="inline-flex items-center gap-1 text-[11px] font-medium text-slate-400 hover:text-slate-100 transition-colors cursor-pointer"
        >
          {copied ? (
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
      </div>
      <pre className="p-3 font-mono text-[11.5px] leading-relaxed overflow-x-auto">
        {content.split("\n").map((line, idx) => renderDiffStatOrCodeLine(line, idx, lang))}
      </pre>
    </div>
  );
}

type Props = {
  content: string;
  className?: string;
  compact?: boolean;
};

export default function MarkdownRenderer({
  content,
  className = "",
  compact = false,
}: Props) {
  const blocks = parseMarkdownBlocks(content);
  const textSize = compact ? "text-[13px]" : "text-sm";

  return (
    <div className={`flex flex-col gap-2 text-slate-700 leading-relaxed ${textSize} ${className}`}>
      {blocks.map((block, bIdx) => {
        switch (block.type) {
          case "code":
            return (
              <CodeBlockCard
                key={bIdx}
                lang={block.lang}
                content={block.content}
              />
            );
          case "hr":
            return <hr key={bIdx} className="my-1 border-slate-200" />;
          case "heading": {
            const sizes = [
              "text-base font-bold text-slate-900 mt-1",
              "text-[15px] font-bold text-slate-900 mt-1",
              "text-sm font-bold text-slate-800 mt-0.5",
              "text-xs font-bold uppercase tracking-wider text-slate-600 mt-0.5",
            ];
            return (
              <div key={bIdx} className={sizes[block.level - 1] ?? sizes[2]}>
                {renderInline(block.text, `h-${bIdx}`)}
              </div>
            );
          }
          case "blockquote":
            return (
              <blockquote
                key={bIdx}
                className="border-l-2 border-indigo-300 pl-3 py-0.5 text-slate-600 italic bg-slate-50/70 rounded-r-lg"
              >
                {block.lines.map((l, lIdx) => (
                  <p key={lIdx}>{renderInline(l, `q-${bIdx}-${lIdx}`)}</p>
                ))}
              </blockquote>
            );
          case "ul":
            return (
              <ul key={bIdx} className="flex flex-col gap-1 pl-4 list-disc marker:text-slate-400">
                {block.items.map((item, iIdx) => (
                  <li key={iIdx} className={item.checked !== undefined ? "list-none -ml-4 flex items-start gap-2" : ""}>
                    {item.checked !== undefined && (
                      <span
                        className={`mt-1 w-3.5 h-3.5 rounded border inline-flex items-center justify-center shrink-0 ${
                          item.checked
                            ? "bg-emerald-500 border-emerald-500 text-white"
                            : "border-slate-300 bg-white"
                        }`}
                      >
                        {item.checked && <CheckRounded sx={{ fontSize: 11 }} />}
                      </span>
                    )}
                    <span className={item.checked ? "line-through text-slate-400" : ""}>
                      {renderInline(item.text, `ul-${bIdx}-${iIdx}`)}
                    </span>
                  </li>
                ))}
              </ul>
            );
          case "ol":
            return (
              <ol key={bIdx} className="flex flex-col gap-1 pl-5 list-decimal marker:text-slate-400 marker:font-medium">
                {block.items.map((item, iIdx) => (
                  <li key={iIdx}>{renderInline(item, `ol-${bIdx}-${iIdx}`)}</li>
                ))}
              </ol>
            );
          case "paragraph":
            return (
              <p key={bIdx} className="break-words">
                {block.lines.map((l, lIdx) => (
                  <span key={lIdx}>
                    {lIdx > 0 && <br />}
                    {renderInline(l, `p-${bIdx}-${lIdx}`)}
                  </span>
                ))}
              </p>
            );
        }
      })}
    </div>
  );
}
