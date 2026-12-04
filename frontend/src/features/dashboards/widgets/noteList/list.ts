import {
	isOwnNote,
	type Note,
	type NoteCategory,
	type NoteIcon,
} from "#/features/notes/api";
import { subtreeIds } from "#/features/notes/categories/tree";
import type { NoteColour } from "#/features/notes/colours";
import { displayTitle } from "#/features/notes/document/text";
import { rowCategory, type WidgetNoteOwner, widgetOwner } from "../sharedNotes";

/** Which notes a note list shows: all, the uncategorized ones, or a category's. */
export type NoteListCategory = "all" | "none" | "category";

/** The order of a note list. */
export type NoteListSort = "updated" | "created" | "title";

/** One note of a note list, as the server resolves it; id and path are the owner's. */
export type ListedNote = {
	id?: string;
	/** The display title, or null for "Untitled note". */
	title: string | null;
	icon: NoteIcon | null;
	color: NoteColour | null;
	pinned: boolean;
	archived: boolean;
	/** The category of a note that isn't directly in the chosen one. */
	category: { title: string; path?: string[] } | null;
	/** The owner of a note shared with the widget's owner. */
	owner?: WidgetNoteOwner;
};

/**
 * What a note list shows: its notes, or that its category is gone, or no
 * longer shared with the widget's owner ("access").
 */
export type NoteListData =
	| { notes: ListedNote[] }
	| { missing: true | "access" };

const byID = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0);

/**
 * The notes a note list shows, as the server picks and orders them, from the
 * user's notes and those shared with them: "none" only the user's own; pinned
 * notes first, then each by the sort: "updated" and "created" newest first, then by ID descending; "title" by display title
 * ignoring case and accents, untitled last, then by ID; at most limit. The
 * server's collation may differ in rare cases.
 */
export function noteList(
	notes: Note[],
	categories: NoteCategory[],
	config: {
		category: NoteListCategory;
		categoryId: string | null;
		subcategories: boolean;
		sort: NoteListSort;
		limit: number;
	},
): NoteListData {
	const chosen = config.category === "category" ? config.categoryId : null;
	let shown: Note[];
	if (config.category === "all") shown = notes;
	else if (config.category === "none")
		shown = notes.filter((n) => isOwnNote(n) && n.categoryId === null);
	else {
		if (!chosen || !categories.some((c) => c.id === chosen))
			return { missing: true };
		const ids = config.subcategories
			? subtreeIds(categories, chosen)
			: new Set([chosen]);
		shown = notes.filter((n) => n.categoryId !== null && ids.has(n.categoryId));
	}

	const titled = shown.map((n) => ({ note: n, title: displayTitle(n) }));
	if (config.sort === "title") {
		const collator = new Intl.Collator(undefined, { sensitivity: "base" });
		titled.sort((a, b) => {
			if (a.note.pinned !== b.note.pinned) return a.note.pinned ? -1 : 1;
			if (a.title === null || b.title === null)
				return (
					(a.title === null ? 1 : 0) - (b.title === null ? 1 : 0) ||
					byID(a.note.id, b.note.id)
				);
			return collator.compare(a.title, b.title) || byID(a.note.id, b.note.id);
		});
	} else {
		const timeOf = (n: Note) =>
			config.sort === "created" ? n.createdAt : n.updatedAt;
		titled.sort(
			(a, b) =>
				Number(b.note.pinned) - Number(a.note.pinned) ||
				Date.parse(timeOf(b.note)) - Date.parse(timeOf(a.note)) ||
				byID(b.note.id, a.note.id),
		);
	}

	return {
		notes: titled.slice(0, config.limit).map(({ note, title }) => ({
			id: note.id,
			title,
			icon: note.icon,
			color: note.color,
			pinned: note.pinned,
			archived: note.archived,
			category:
				note.categoryId !== null && note.categoryId === chosen
					? null
					: rowCategory(note, categories),
			owner: widgetOwner(note),
		})),
	};
}
