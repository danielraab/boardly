import type {
	Block,
	Inline,
	ListBlock,
	NoteDoc,
} from "#/features/notes/document/types";

function hasText(content: Inline[]): boolean {
	return content.some((i) =>
		i.type === "text"
			? i.text.trim() !== ""
			: i.type === "link"
				? i.content.some((r) => r.text.trim() !== "")
				: false,
	);
}

function listHasText(list: ListBlock): boolean {
	return list.items.some(
		(item) =>
			hasText(item.content) || (item.children && listHasText(item.children)),
	);
}

/** A list as a description allows it: task lists become bullet lists. */
function plainList(list: ListBlock): ListBlock {
	return {
		type: "list",
		style: list.style === "task" ? "bullet" : list.style,
		items: list.items.map((item) => ({
			content: item.content,
			...(item.children ? { children: plainList(item.children) } : {}),
		})),
	};
}

/**
 * doc as a todo's description: task lists become bullet lists, attachments
 * and locations are left out, and a document without text is null.
 */
export function toDescription(doc: NoteDoc): NoteDoc | null {
	const blocks: Block[] = [];
	let text = false;
	for (const block of doc.blocks) {
		switch (block.type) {
			case "attachment":
			case "location":
				continue;
			case "list":
				blocks.push(plainList(block));
				text ||= listHasText(block);
				break;
			case "code":
				blocks.push(block);
				text ||= block.text.trim() !== "";
				break;
			case "divider":
				blocks.push(block);
				break;
			default:
				blocks.push(block);
				text ||= hasText(block.content);
		}
	}
	return text ? { v: 1, blocks } : null;
}
