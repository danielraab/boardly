import {
	isOwnCategory,
	isOwnNote,
	type Note,
	type NoteCategory,
	type NoteOwner,
	personName,
} from "../api";

/** A category with its subcategories, sorted by title. */
export type CategoryTreeNode = {
	category: NoteCategory;
	children: CategoryTreeNode[];
	depth: number;
};

/**
 * The categories as a tree, siblings ordered by title, case-insensitively in
 * the given language. A category whose parent is missing is shown at the top
 * level.
 */
export function buildTree(
	categories: NoteCategory[],
	locale: string,
): CategoryTreeNode[] {
	const ids = new Set(categories.map((c) => c.id));
	const byParent = new Map<string | null, NoteCategory[]>();
	for (const c of categories) {
		const parent = c.parentId && ids.has(c.parentId) ? c.parentId : null;
		byParent.set(parent, [...(byParent.get(parent) ?? []), c]);
	}
	const collator = new Intl.Collator(locale, { sensitivity: "base" });
	const build = (parent: string | null, depth: number): CategoryTreeNode[] =>
		(byParent.get(parent) ?? [])
			.sort(
				(a, b) =>
					collator.compare(a.title, b.title) || a.id.localeCompare(b.id),
			)
			.map((category) => ({
				category,
				children: build(category.id, depth + 1),
				depth,
			}));
	return build(null, 0);
}

/** The tree's nodes in display order, parents before their children. */
export function flatten(tree: CategoryTreeNode[]): CategoryTreeNode[] {
	return tree.flatMap((node) => [node, ...flatten(node.children)]);
}

/** The IDs of a category and all its subcategories at every depth. */
export function subtreeIds(
	categories: NoteCategory[],
	id: string,
): Set<string> {
	const ids = new Set([id]);
	let grew = true;
	while (grew) {
		grew = false;
		for (const c of categories) {
			if (c.parentId && ids.has(c.parentId) && !ids.has(c.id)) {
				ids.add(c.id);
				grew = true;
			}
		}
	}
	return ids;
}

/** The titles from the top-level category down to id, e.g. ["Home", "Garden"]. */
export function categoryPath(categories: NoteCategory[], id: string): string[] {
	const byId = new Map(categories.map((c) => [c.id, c]));
	const path: string[] = [];
	const seen = new Set<string>();
	let current = byId.get(id);
	while (current && !seen.has(current.id)) {
		seen.add(current.id);
		path.unshift(current.title);
		current = current.parentId ? byId.get(current.parentId) : undefined;
	}
	return path;
}

/**
 * The side panel's choice: all notes, the uncategorized ones, the archived
 * ones, a category, the notes shared with the user, or those of one owner
 * (by slug).
 */
export type CategoryFilter =
	| "all"
	| "none"
	| "archived"
	| "shared"
	| { id: string }
	| { owner: string };

/** Whether two filters are the same choice. */
export function sameFilter(a: CategoryFilter, b: CategoryFilter): boolean {
	if (typeof a === "string" || typeof b === "string") return a === b;
	if ("id" in a && "id" in b) return a.id === b.id;
	if ("owner" in a && "owner" in b) return a.owner === b.owner;
	return false;
}

/** The category ID of a filter, or null when it isn't a category. */
export const filterCategory = (filter: CategoryFilter) =>
	typeof filter === "object" && "id" in filter ? filter.id : null;

/**
 * The owners of the notes and categories shared with the user, each once,
 * sorted by name, ignoring case, in the given language.
 */
export function sharedOwners(
	notes: Note[],
	locale: string,
	categories: NoteCategory[] = [],
): NoteOwner[] {
	const byId = new Map<string, NoteOwner>();
	for (const n of notes) {
		if (!isOwnNote(n) && n.owner) byId.set(n.owner.id, n.owner);
	}
	for (const c of categories) {
		if (!isOwnCategory(c) && c.owner) byId.set(c.owner.id, c.owner);
	}
	const collator = new Intl.Collator(locale, { sensitivity: "base" });
	return [...byId.values()].sort(
		(a, b) =>
			collator.compare(personName(a), personName(b)) ||
			a.slug.localeCompare(b.slug),
	);
}

/**
 * The notes a filter shows, in the order given: "archived" every archived
 * note, the others only notes that aren't archived. For notes shared with the
 * user, archived is the user's own flag. "none" shows only the user's own
 * notes; a category, own or shared with the user, the notes in it and its
 * subcategories.
 */
export function filterNotes(
	notes: Note[],
	categories: NoteCategory[],
	filter: CategoryFilter,
): Note[] {
	if (filter === "archived") return notes.filter((n) => n.archived);
	const active = notes.filter((n) => !n.archived);
	if (filter === "all") return active;
	if (filter === "none")
		return active.filter((n) => isOwnNote(n) && n.categoryId === null);
	if (filter === "shared") return active.filter((n) => !isOwnNote(n));
	if ("owner" in filter)
		return active.filter(
			(n) => !isOwnNote(n) && n.owner?.slug === filter.owner,
		);
	const ids = subtreeIds(categories, filter.id);
	return active.filter((n) => n.categoryId !== null && ids.has(n.categoryId));
}

/** Notes with pinned ones first, otherwise in the order given. */
export function pinnedFirst(notes: Note[]): Note[] {
	return [...notes.filter((n) => n.pinned), ...notes.filter((n) => !n.pinned)];
}

/** A category shared with the user, with what the badge picker may offer. */
export type SharedCategoryScope = {
	category: NoteCategory;
	/** The owner's categories shared with the user, for paths. */
	scope: NoteCategory[];
	/**
	 * The categories a note in category may move to: those the user may edit
	 * below the topmost shared category above it.
	 */
	options: NoteCategory[];
	/** The user may move notes out of category. */
	canMove: boolean;
};

/**
 * The scope of the category id when it is shared with the user, or null
 * when it is their own or unknown.
 */
export function sharedCategoryScope(
	categories: NoteCategory[],
	id: string | null,
): SharedCategoryScope | null {
	const category = categories.find((c) => c.id === id);
	if (!category || isOwnCategory(category)) return null;
	const scope = categories.filter(
		(c) => !isOwnCategory(c) && c.owner?.id === category.owner?.id,
	);
	const byId = new Map(scope.map((c) => [c.id, c]));
	let root = category;
	const seen = new Set<string>();
	while (root.parentId && byId.has(root.parentId) && !seen.has(root.id)) {
		seen.add(root.id);
		root = byId.get(root.parentId) ?? root;
	}
	const ids = subtreeIds(scope, root.id);
	return {
		category,
		scope,
		options: scope.filter((c) => ids.has(c.id) && c.level === "edit"),
		canMove: category.level === "edit",
	};
}
