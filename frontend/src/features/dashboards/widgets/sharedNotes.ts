import { isOwnNote, type Note, type NoteCategory } from "#/features/notes/api";
import { categoryPath } from "#/features/notes/categories/tree";

/** The owner of a note shared with a widget's owner, as widget data has it. */
export type WidgetNoteOwner = { slug: string; name: string | null };

/** The owner of note when it is someone else's, for its share icon. */
export function widgetOwner(note: Note): WidgetNoteOwner | undefined {
	if (isOwnNote(note) || !note.owner) return undefined;
	return { slug: note.owner.slug, name: note.owner.name };
}

/**
 * The category line of note in a widget row: its category with the path,
 * from the topmost category shared with the user for a shared one, or only
 * the title of a shared note's category the user has no access to.
 */
export function rowCategory(
	note: Note,
	categories: NoteCategory[],
): { title: string; path?: string[] } | null {
	if (note.categoryId !== null) {
		const category = categories.find((c) => c.id === note.categoryId);
		return category
			? { title: category.title, path: categoryPath(categories, category.id) }
			: null;
	}
	return note.categoryTitle ? { title: note.categoryTitle } : null;
}
