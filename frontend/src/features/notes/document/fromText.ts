import type { Inline, NoteDoc } from "./types";

const blankLines = /\n[ \t]*\n\s*/;
const plainUrl = /https?:\/\/[^\s<>"]+[^\s<>".,;:!?)\]}'*]/g;
const maxLinkUrl = 2048;

/**
 * A document from plain text, like the server's FromText: text separated by
 * blank lines becomes paragraphs, other line breaks stay line breaks, and
 * http(s) URLs become links. Nothing else has a special meaning.
 */
export function docFromText(src: string): NoteDoc {
	const text = src.replace(/\r\n/g, "\n").replace(/^\n+|\n+$/g, "");
	if (text.trim() === "") return { v: 1, blocks: [] };
	return {
		v: 1,
		blocks: text.split(blankLines).map((para) => ({
			type: "paragraph",
			content: para
				.split("\n")
				.flatMap((line, i): Inline[] => [
					...(i > 0 ? [{ type: "break" } as const] : []),
					...linkify(line),
				]),
		})),
	};
}

/** A line as text runs, with its http(s) URLs as links. */
function linkify(line: string): Inline[] {
	const out: Inline[] = [];
	let last = 0;
	for (const m of line.matchAll(plainUrl)) {
		const start = m.index ?? 0;
		if (start > last) out.push({ type: "text", text: line.slice(last, start) });
		const url = m[0];
		const run = { type: "text", text: url } as const;
		out.push(
			url.length > maxLinkUrl ? run : { type: "link", url, content: [run] },
		);
		last = start + url.length;
	}
	if (last < line.length) out.push({ type: "text", text: line.slice(last) });
	return out;
}
