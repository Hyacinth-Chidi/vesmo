export type Format = "heading" | "bold" | "italic" | "list" | "link";
export type Edit = { value: string; start: number; end: number };

const placeholder: Record<"bold" | "italic" | "link", string> = { bold: "bold text", italic: "italic text", link: "link text" };

/** Applies a toolbar format to the selection [start, end) and returns the new text and selection. */
export function applyFormat(value: string, start: number, end: number, f: Format): Edit {
  if (f === "heading" || f === "list") {
    const lineStart = value.lastIndexOf("\n", start - 1) + 1;
    const nl = value.indexOf("\n", Math.max(end - (end > start ? 1 : 0), start));
    const lineEnd = nl === -1 ? value.length : nl;
    const block = value.slice(lineStart, lineEnd);
    const out = f === "heading"
      ? "## " + block.replace(/^#+\s*/, "")
      : block.split("\n").map((l) => (l.startsWith("- ") ? l : "- " + l)).join("\n");
    return { value: value.slice(0, lineStart) + out + value.slice(lineEnd), start: lineStart, end: lineStart + out.length };
  }
  const sel = value.slice(start, end) || placeholder[f];
  const [open, close] = f === "bold" ? ["**", "**"] : f === "italic" ? ["_", "_"] : ["[", "](https://)"];
  const text = open + sel + close;
  return { value: value.slice(0, start) + text + value.slice(end), start: start + open.length, end: start + open.length + sel.length };
}
