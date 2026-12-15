import type { Todo, TodoProject, TodoSection } from "./api";

/** A position far past the end: the server puts the item last. */
export const lastPosition = 1_000_000;

// --- Projects -------------------------------------------------------------

export type ProjectNode = {
	project: TodoProject;
	depth: number;
	children: ProjectNode[];
};

const byPosition = <T extends { position: number }>(a: T, b: T) =>
	a.position - b.position;

/**
 * The projects as a tree in their order. A project whose parent is missing
 * is shown at the top level.
 */
export function buildProjectTree(projects: TodoProject[]): ProjectNode[] {
	const ids = new Set(projects.map((p) => p.id));
	const children = new Map<string | null, TodoProject[]>();
	for (const p of projects) {
		const parent = p.parentId && ids.has(p.parentId) ? p.parentId : null;
		children.set(parent, [...(children.get(parent) ?? []), p]);
	}
	const build = (parent: string | null, depth: number): ProjectNode[] =>
		(children.get(parent) ?? [])
			.slice()
			.sort(byPosition)
			.map((project) => ({
				project,
				depth,
				children: build(project.id, depth + 1),
			}));
	return build(null, 0);
}

/** The visible projects in order, skipping the children of collapsed ones. */
export function flattenProjects(
	tree: ProjectNode[],
	collapsed: ReadonlySet<string>,
): ProjectNode[] {
	const out: ProjectNode[] = [];
	const walk = (nodes: ProjectNode[]) => {
		for (const n of nodes) {
			out.push(n);
			if (!collapsed.has(n.project.id)) walk(n.children);
		}
	};
	walk(tree);
	return out;
}

/** A project's subprojects at every depth. */
export function subprojects(
	projects: TodoProject[],
	id: string,
): TodoProject[] {
	const out: TodoProject[] = [];
	const visit = (parent: string) => {
		for (const p of projects) {
			if (p.parentId === parent) {
				out.push(p);
				visit(p.id);
			}
		}
	};
	visit(id);
	return out;
}

/** The depth of a project: 0 for a top-level project. */
export function projectDepth(projects: TodoProject[], id: string): number {
	const byId = new Map(projects.map((p) => [p.id, p]));
	let depth = 0;
	let current = byId.get(id);
	while (current?.parentId && byId.has(current.parentId) && depth < 10) {
		depth++;
		current = byId.get(current.parentId);
	}
	return depth;
}

// --- Todos ------------------------------------------------------------------

export type TodoRow = {
	todo: Todo;
	depth: number;
	/** All subtasks and the done ones, one level down. */
	subtasks: number;
	doneSubtasks: number;
	/** Shown subtasks below it, before collapsing. */
	hasShownChildren: boolean;
};

export type TodoGroup = { section: TodoSection | null; rows: TodoRow[] };

/**
 * The todos without a section, then each section in order, each as a tree
 * in order, flattened. Done todos are left out unless shown, which holds the
 * IDs of done todos to show anyway (those just completed); the children of
 * collapsed todos are left out.
 */
export function groupTodos(
	sections: TodoSection[],
	todos: Todo[],
	{
		showCompleted,
		shown = new Set(),
		collapsed = new Set(),
	}: {
		showCompleted: boolean;
		shown?: ReadonlySet<string>;
		collapsed?: ReadonlySet<string>;
	},
): TodoGroup[] {
	const ids = new Set(todos.map((t) => t.id));
	const children = new Map<string, Todo[]>();
	const top = new Map<string, Todo[]>(); // by section ID, "" for none
	for (const t of todos) {
		if (t.parentId && ids.has(t.parentId)) {
			children.set(t.parentId, [...(children.get(t.parentId) ?? []), t]);
		} else {
			const key = t.sectionId ?? "";
			top.set(key, [...(top.get(key) ?? []), t]);
		}
	}
	const visible = (t: Todo) => !t.done || showCompleted || shown.has(t.id);
	const flatten = (list: Todo[], depth: number, out: TodoRow[]) => {
		for (const todo of list.slice().sort(byPosition)) {
			if (!visible(todo)) continue;
			const kids = children.get(todo.id) ?? [];
			const shownKids = kids.filter(visible);
			out.push({
				todo,
				depth,
				subtasks: kids.length,
				doneSubtasks: kids.filter((k) => k.done).length,
				hasShownChildren: shownKids.length > 0,
			});
			if (!collapsed.has(todo.id)) flatten(kids, depth + 1, out);
		}
		return out;
	};
	const sorted = sections.slice().sort(byPosition);
	return [
		{ section: null, rows: flatten(top.get("") ?? [], 0, []) },
		...sorted.map((section) => ({
			section,
			rows: flatten(top.get(section.id) ?? [], 0, []),
		})),
	];
}

/** A todo's subtasks at every depth. */
export function subtasksOf(todos: Todo[], id: string): Todo[] {
	const out: Todo[] = [];
	const visit = (parent: string) => {
		for (const t of todos) {
			if (t.parentId === parent) {
				out.push(t);
				visit(t.id);
			}
		}
	};
	visit(id);
	return out;
}

/** The depth of a todo: 0 for a top-level todo. */
export function todoDepth(todos: Todo[], id: string): number {
	const byId = new Map(todos.map((t) => [t.id, t]));
	let depth = 0;
	let current = byId.get(id);
	while (current?.parentId && byId.has(current.parentId) && depth < 10) {
		depth++;
		current = byId.get(current.parentId);
	}
	return depth;
}

/** How many levels a subtree has: 1 without children. */
export function subtreeHeight<
	T extends { id: string; parentId: string | null },
>(items: T[], id: string): number {
	const kids = items.filter((i) => i.parentId === id);
	return 1 + Math.max(0, ...kids.map((k) => subtreeHeight(items, k.id)));
}

// --- Dragging -------------------------------------------------------------

/**
 * A row of a tree that can be dragged: an item, or the header that starts a
 * group (a section, or the start of the list). Items follow their group's
 * header, children after their parent.
 */
export type DragRow =
	| {
			kind: "item";
			id: string;
			depth: number;
			parentId: string | null;
			position: number;
			group: string;
			/** Its children are hidden. */
			collapsed?: boolean;
	  }
	| { kind: "header"; id: string; group: string };

type ItemRow = Extract<DragRow, { kind: "item" }>;

/** A place to drop: before rest[index], at depth. */
export type Slot = { index: number; depth: number; blocked: boolean };

/** Where a dropped item goes. */
export type Target = {
	group: string;
	parentId: string | null;
	position: number;
};

/**
 * The rows without the dragged item and its subtree, and the dragged row.
 */
export function withoutSubtree(rows: DragRow[], id: string) {
	const start = rows.findIndex((r) => r.kind === "item" && r.id === id);
	if (start < 0) return null;
	const dragged = rows[start] as ItemRow;
	let end = start + 1;
	while (
		end < rows.length &&
		rows[end].kind === "item" &&
		(rows[end] as ItemRow).depth > dragged.depth
	) {
		end++;
	}
	return {
		rest: [...rows.slice(0, start), ...rows.slice(end)],
		dragged,
		index: start,
		subtree: rows.slice(start + 1, end).map((r) => r.id),
	};
}

/** The depths an item can take before rest[index]; empty before the first header. */
function depthRange(rest: DragRow[], index: number) {
	const prev = rest[index - 1];
	if (!prev) return null;
	const next = rest[index];
	const max = prev.kind === "item" ? prev.depth + 1 : 0;
	const min = next?.kind === "item" ? next.depth : 0;
	return { min, max };
}

/**
 * Every place the dragged item can go, in order, for the keyboard. levels is
 * the nesting limit and height the levels of the dragged subtree; a place
 * where it would be too deep is a single blocked slot.
 */
export function slotsFor(
	rest: DragRow[],
	levels: number,
	height: number,
): Slot[] {
	const slots: Slot[] = [];
	for (let index = 1; index <= rest.length; index++) {
		const range = depthRange(rest, index);
		if (!range) continue;
		const allowed = levels - height;
		if (range.min > allowed) {
			slots.push({ index, depth: range.min, blocked: true });
			continue;
		}
		for (let d = range.min; d <= Math.min(range.max, allowed); d++) {
			slots.push({ index, depth: d, blocked: false });
		}
	}
	return slots;
}

/** The slot at index nearest to the wanted depth. */
export function slotAt(
	rest: DragRow[],
	index: number,
	depth: number,
	levels: number,
	height: number,
): Slot | null {
	const range = depthRange(rest, index);
	if (!range) return null;
	const allowed = levels - height;
	const d = Math.min(Math.max(depth, range.min), range.max);
	return { index, depth: d, blocked: d > allowed };
}

/** Where an item dropped in slot goes. */
export function targetOf(
	rest: DragRow[],
	slot: Slot,
	dragged: ItemRow,
): Target {
	const group = rest[slot.index - 1]?.group ?? "";
	let parent: ItemRow | null = null;
	let from = 0;
	for (let i = slot.index - 1; i >= 0; i--) {
		const r = rest[i];
		if (r.kind === "header") {
			from = i + 1;
			break;
		}
		if (slot.depth > 0 && r.depth === slot.depth - 1) {
			parent = r;
			from = i + 1;
			break;
		}
	}
	let prev: ItemRow | null = null;
	for (let i = from; i < slot.index; i++) {
		const r = rest[i];
		if (r.kind === "item" && r.depth === slot.depth) prev = r;
	}
	const parentId = parent?.id ?? null;
	let position = 0;
	if (parent?.collapsed) {
		position = lastPosition;
	} else if (prev) {
		const sameSiblings =
			dragged.group === group && dragged.parentId === parentId;
		position =
			sameSiblings && prev.position > dragged.position
				? prev.position
				: prev.position + 1;
	}
	return { group, parentId, position };
}

/** Whether target is where the dragged item already is. */
export function isCurrent(target: Target, dragged: ItemRow) {
	return (
		target.group === dragged.group &&
		target.parentId === dragged.parentId &&
		target.position === dragged.position
	);
}

/**
 * The slot for a pointer over the row overId, at fraction of its height,
 * moved sideways by offset levels from the dragged item's depth. endOf
 * names a group whose end is dropped on.
 */
export function pointerSlot(
	rest: DragRow[],
	dragged: ItemRow,
	over: { id: string; fraction: number } | { endOf: string },
	offset: number,
	levels: number,
	height: number,
): Slot | null {
	let index: number;
	if ("endOf" in over) {
		const header = rest.findIndex(
			(r) => r.kind === "header" && r.group === over.endOf,
		);
		if (header < 0) return null;
		index = rest.findIndex((r, i) => i > header && r.kind === "header");
		if (index < 0) index = rest.length;
	} else {
		const i = rest.findIndex((r) => r.id === over.id);
		if (i < 0) return null;
		index = rest[i].kind === "header" || over.fraction >= 0.5 ? i + 1 : i;
	}
	return slotAt(rest, index, dragged.depth + offset, levels, height);
}

/**
 * Indenting with Tab: the item becomes the last child of the item above it
 * at its level, unless that is too deep. null when it can't be indented.
 */
export function indentTarget(
	rows: DragRow[],
	id: string,
	levels: number,
	height: number,
): Target | null {
	const i = rows.findIndex((r) => r.kind === "item" && r.id === id);
	if (i < 0) return null;
	const row = rows[i] as ItemRow;
	for (let j = i - 1; j >= 0; j--) {
		const r = rows[j];
		if (r.kind === "header" || r.depth < row.depth) return null;
		if (r.depth === row.depth) {
			if (row.depth + 1 + height > levels) return null;
			return { group: row.group, parentId: r.id, position: lastPosition };
		}
	}
	return null;
}

/** Outdenting with Shift+Tab: the item goes right after its parent. */
export function outdentTarget(rows: DragRow[], id: string): Target | null {
	const row = rows.find((r) => r.kind === "item" && r.id === id) as
		| ItemRow
		| undefined;
	if (!row?.parentId) return null;
	const parent = rows.find((r) => r.kind === "item" && r.id === row.parentId) as
		| ItemRow
		| undefined;
	if (!parent) return null;
	return {
		group: row.group,
		parentId: parent.parentId,
		position: parent.position + 1,
	};
}
