import type { Note, NoteCategory, NoteIcon } from "#/features/notes/api";
import type { NoteColour } from "#/features/notes/colours";
import { displayTitle } from "#/features/notes/document/text";
import { rowCategory, type WidgetNoteOwner, widgetOwner } from "../sharedNotes";

/** Which time of a note a recent notes widget sorts and limits by. */
export type RecentNotesSort = "created" | "updated";

/** One note of a recent notes widget, as the server resolves it; id and path are the owner's. */
export type RecentNote = {
	id?: string;
	/** The display title, or null for "Untitled note". */
	title: string | null;
	icon: NoteIcon | null;
	color: NoteColour | null;
	pinned: boolean;
	archived: boolean;
	/** The time sorted by, as RFC 3339. */
	time: string;
	category: { title: string; path?: string[] } | null;
	/** The owner of a note shared with the widget's owner. */
	owner?: WidgetNoteOwner;
};

export type RecentNotesData = { notes: RecentNote[] };

const dayMs = 24 * 60 * 60 * 1000;

/**
 * The newest of notes, as the server picks them: by creation time or time of
 * last change, within the last days × 24 hours (any time without days),
 * pinned first, then newest first, then by ID descending, at most limit.
 */
export function recentNotes(
	notes: Note[],
	categories: NoteCategory[],
	sortBy: RecentNotesSort,
	limit: number,
	days: number | null,
	now: Date,
): RecentNote[] {
	const since = days === null ? -Infinity : now.getTime() - days * dayMs;
	const timeOf = (n: Note) =>
		sortBy === "updated" ? n.updatedAt : n.createdAt;
	return notes
		.filter((n) => Date.parse(timeOf(n)) >= since)
		.sort(
			(a, b) =>
				Number(b.pinned) - Number(a.pinned) ||
				Date.parse(timeOf(b)) - Date.parse(timeOf(a)) ||
				(a.id < b.id ? 1 : a.id > b.id ? -1 : 0),
		)
		.slice(0, limit)
		.map((n) => ({
			id: n.id,
			title: displayTitle(n),
			icon: n.icon,
			color: n.color,
			pinned: n.pinned,
			archived: n.archived,
			time: timeOf(n),
			category: rowCategory(n, categories),
			owner: widgetOwner(n),
		}));
}
