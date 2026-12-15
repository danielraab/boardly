import type { Todo, TodoSection } from "./api";
import { subtasksOf } from "./tree";

/** A card: a top-level todo with its subtasks at every depth counted. */
export type BoardCard = { todo: Todo; subtasks: number; doneSubtasks: number };

/** A column: a section, or "No section" with key "". */
export type BoardColumn = {
	key: string;
	section: TodoSection | null;
	cards: BoardCard[];
};

/** Where a card goes: a column and the index among its other shown cards. */
export type CardTarget = { column: string; index: number };

const byPosition = <T extends { position: number }>(a: T, b: T) =>
	a.position - b.position;

/**
 * The top-level todos of a section ("" for none), done ones included, in
 * their order.
 */
export function topLevelIn(todos: Todo[], column: string): Todo[] {
	const ids = new Set(todos.map((t) => t.id));
	return todos
		.filter(
			(t) =>
				(t.sectionId ?? "") === column && (!t.parentId || !ids.has(t.parentId)),
		)
		.sort(byPosition);
}

/**
 * The board's columns: "No section" first when it has shown cards or the
 * project has no sections, then each section in order. Done cards are left
 * out unless showCompleted is on or shown holds them (just completed).
 */
export function boardColumns(
	sections: TodoSection[],
	todos: Todo[],
	{
		showCompleted,
		shown = new Set(),
	}: { showCompleted: boolean; shown?: ReadonlySet<string> },
): BoardColumn[] {
	const visible = (t: Todo) => !t.done || showCompleted || shown.has(t.id);
	const cardsOf = (key: string): BoardCard[] =>
		topLevelIn(todos, key)
			.filter(visible)
			.map((todo) => {
				const below = subtasksOf(todos, todo.id);
				return {
					todo,
					subtasks: below.length,
					doneSubtasks: below.filter((s) => s.done).length,
				};
			});
	const columns: BoardColumn[] = [];
	const none = cardsOf("");
	if (none.length > 0 || sections.length === 0) {
		columns.push({ key: "", section: null, cards: none });
	}
	for (const section of sections.slice().sort(byPosition)) {
		columns.push({
			key: section.id,
			section,
			cards: cardsOf(section.id),
		});
	}
	return columns;
}

/**
 * The position to send for a card dropped at target: its index among all
 * top-level todos of the column after the move, hidden done ones included.
 * The card goes right after the shown card before it, or first.
 */
export function targetPosition(
	todos: Todo[],
	columns: BoardColumn[],
	id: string,
	target: CardTarget,
): number {
	const full = topLevelIn(todos, target.column).filter((t) => t.id !== id);
	const shown = (
		columns.find((c) => c.key === target.column)?.cards ?? []
	).filter((c) => c.todo.id !== id);
	const before = shown[target.index - 1];
	if (!before) return 0;
	return full.findIndex((t) => t.id === before.todo.id) + 1;
}

/** Where the card id is now, as a target. */
export function currentTarget(
	columns: BoardColumn[],
	id: string,
): CardTarget | null {
	for (const column of columns) {
		const index = column.cards.findIndex((c) => c.todo.id === id);
		if (index >= 0) return { column: column.key, index };
	}
	return null;
}

/**
 * The target one step from target by an arrow key: up and down within the
 * column, left and right to the same index in the neighbouring column (or
 * its end). Null when there is no place that way.
 */
export function stepTarget(
	columns: BoardColumn[],
	id: string,
	target: CardTarget,
	key: "ArrowUp" | "ArrowDown" | "ArrowLeft" | "ArrowRight",
): CardTarget | null {
	const at = columns.findIndex((c) => c.key === target.column);
	if (at < 0) return null;
	const others = (i: number) =>
		columns[i].cards.filter((c) => c.todo.id !== id).length;
	switch (key) {
		case "ArrowUp":
			return target.index > 0
				? { column: target.column, index: target.index - 1 }
				: null;
		case "ArrowDown":
			return target.index < others(at)
				? { column: target.column, index: target.index + 1 }
				: null;
		case "ArrowLeft":
		case "ArrowRight": {
			const next = at + (key === "ArrowRight" ? 1 : -1);
			if (next < 0 || next >= columns.length) return null;
			return {
				column: columns[next].key,
				index: Math.min(target.index, others(next)),
			};
		}
	}
}

/** The sections in order with id moved to index. */
export function moveSection(
	sections: TodoSection[],
	id: string,
	index: number,
): TodoSection[] {
	const ordered = sections.slice().sort(byPosition);
	const from = ordered.findIndex((s) => s.id === id);
	if (from < 0) return ordered;
	const [moved] = ordered.splice(from, 1);
	ordered.splice(index, 0, moved);
	return ordered.map((s, position) => ({ ...s, position }));
}
