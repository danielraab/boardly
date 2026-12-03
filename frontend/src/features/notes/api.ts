import { queryOptions } from "@tanstack/react-query";
import type { NoteAttachment } from "#/features/attachments/api";
import { ApiError, api } from "#/lib/api";
import type { NoteColour } from "./colours";
import type { NoteDoc } from "./document/types";

/** The icon of a note or a category. */
export type NoteIcon =
	| { type: "symbol"; name: string }
	| { type: "image"; imageId: string };

/** A person as others see them. */
export type NoteOwner = { id: string; slug: string; name: string | null };

/** What the signed-in user may do with a note. */
export type NoteLevel = "owner" | "edit" | "read";

export type Note = {
	id: string;
	title: string | null;
	icon: NoteIcon | null;
	color: NoteColour | null;
	categoryId: string | null;
	content: NoteDoc;
	pinned: boolean;
	archived: boolean;
	version: number;
	createdAt: string;
	updatedAt: string;
	/** The attachments the content contains, in the order they appear. */
	attachments: NoteAttachment[];
	/** The note's owner. */
	owner?: NoteOwner;
	/** The user's level; missing means their own note. */
	level?: NoteLevel;
	/** The user's own note has at least one share. */
	shared?: boolean;
	/** For a note shared with the user: the title of its category. */
	categoryTitle?: string | null;
};

/** Whether the note is the signed-in user's own. */
export const isOwnNote = (note: Pick<Note, "level">) =>
	!note.level || note.level === "owner";

/** Whether the user may change the note's title, icon, colour and content. */
export const canEditNote = (note: Pick<Note, "level">) => note.level !== "read";

/** A person's name, or their slug when they have none. */
export const personName = (p: { slug: string; name: string | null }) =>
	p.name?.trim() ? p.name : p.slug;

/** The fields of a note that can be changed. */
export type NoteFields = Pick<
	Note,
	"title" | "icon" | "color" | "categoryId" | "content" | "pinned" | "archived"
>;

export type NoteCategory = {
	id: string;
	title: string;
	icon: NoteIcon | null;
	color: NoteColour | null;
	parentId: string | null;
};

export type CategoryFields = Omit<NoteCategory, "id">;

/** The longest note title, in characters. */
export const MAX_NOTE_TITLE = 200;

export const notesQueryKey = ["notes"] as const;
export const noteCategoriesQueryKey = ["note-categories"] as const;

const notePath = (id: string) => `/api/notes/${encodeURIComponent(id)}`;
const categoryPath = (id: string) =>
	`/api/note-categories/${encodeURIComponent(id)}`;

export const notesQueryOptions = queryOptions({
	queryKey: notesQueryKey,
	queryFn: () => api<Note[]>("/api/notes"),
});

/** The user's own notes and the notes shared with them, for /notes. */
export const notesWithSharedQueryOptions = queryOptions({
	queryKey: [...notesQueryKey, { include: "shared" }],
	queryFn: () => api<Note[]>("/api/notes?include=shared"),
});

export const noteQueryOptions = (id: string) =>
	queryOptions({
		queryKey: [...notesQueryKey, id],
		queryFn: () => api<Note>(notePath(id)),
	});

export const noteCategoriesQueryOptions = queryOptions({
	queryKey: noteCategoriesQueryKey,
	queryFn: () => api<NoteCategory[]>("/api/note-categories"),
});

export function createNote(fields: Partial<NoteFields>) {
	return api<Note>("/api/notes", { method: "POST", json: fields });
}

/** Creates a note whose content the server builds from plain text. */
export function createNoteFromText(
	fields: Partial<Omit<NoteFields, "content">> & { text: string },
) {
	return api<Note>("/api/notes", { method: "POST", json: fields });
}

/** How a save was applied: null when it was based on the current version. */
export type NoteMerge = "clean" | "conflicts" | null;

/** A saved note and how the save was merged with changes made elsewhere. */
export type SavedNote = Note & { merge: NoteMerge };

/** The version a change is based on (see useAutosave). */
export type NoteBase = {
	version: number;
	/** Based on what the last, merged save sent rather than on version. */
	sent: boolean;
};

/**
 * Changes a note, based on base. Changes made elsewhere since are merged by
 * the server; a base it no longer keeps throws an ApiError with the code
 * version_conflict.
 */
export function updateNote(
	id: string,
	base: number | NoteBase,
	fields: Partial<NoteFields>,
	init: { keepalive?: boolean } = {},
) {
	const { version, sent } =
		typeof base === "number" ? { version: base, sent: false } : base;
	return api<SavedNote>(notePath(id), {
		method: "PATCH",
		json: { version, ...(sent ? { baseSent: true } : {}), ...fields },
		...init,
	});
}

/** The answer to a presence report: the note's version and other editors. */
export type NotePresence = { version: number; others: { name: string }[] };

/** Reports that the editor clientId has the note open. */
export function reportPresence(id: string, clientId: string) {
	return api<NotePresence>(`${notePath(id)}/presence`, {
		method: "POST",
		json: { clientId },
	});
}

/** Reports that the editor clientId closed the note. */
export function leavePresence(id: string, clientId: string) {
	return api<void>(`${notePath(id)}/presence/${encodeURIComponent(clientId)}`, {
		method: "DELETE",
		keepalive: true,
	});
}

export function deleteNote(id: string) {
	return api<void>(notePath(id), { method: "DELETE" });
}

export function createCategory(fields: CategoryFields) {
	return api<NoteCategory>("/api/note-categories", {
		method: "POST",
		json: fields,
	});
}

export function updateCategory(id: string, fields: Partial<CategoryFields>) {
	return api<NoteCategory>(categoryPath(id), { method: "PATCH", json: fields });
}

export function deleteCategory(id: string) {
	return api<void>(categoryPath(id), { method: "DELETE" });
}

export function isVersionConflict(err: unknown): boolean {
	return err instanceof ApiError && err.code === "version_conflict";
}
