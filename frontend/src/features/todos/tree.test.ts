import { describe, expect, it } from "vitest";
import type { Todo, TodoSection } from "./api";
import {
	type DragRow,
	groupTodos,
	indentTarget,
	isCurrent,
	lastPosition,
	outdentTarget,
	pointerSlot,
	slotsFor,
	targetOf,
	withoutSubtree,
} from "./tree";

function todo(id: string, fields: Partial<Todo> = {}): Todo {
	return {
		id,
		projectId: "p",
		sectionId: null,
		parentId: null,
		position: 0,
		title: id,
		description: null,
		priority: "normal",
		due: null,
		done: false,
		completedAt: null,
		version: 1,
		createdAt: "",
		updatedAt: "",
		...fields,
	};
}

const item = (
	id: string,
	depth: number,
	parentId: string | null,
	position: number,
	group = "",
): DragRow => ({ kind: "item", id, depth, parentId, position, group });

// "" group: a, a/a1, b; section s: c.
const rows: DragRow[] = [
	{ kind: "header", id: "section:", group: "" },
	item("a", 0, null, 0),
	item("a1", 1, "a", 0),
	item("b", 0, null, 1),
	{ kind: "header", id: "section:s", group: "s" },
	item("c", 0, null, 0, "s"),
];

describe("groupTodos", () => {
	const section: TodoSection = {
		id: "s",
		projectId: "p",
		title: "Garden",
		position: 0,
		todoCount: 2,
		createdAt: "",
		updatedAt: "",
	};
	const todos = [
		todo("call", { position: 0 }),
		todo("paint", { position: 1, done: true }),
		todo("mow", { sectionId: "s" }),
		todo("fuel", { sectionId: "s", parentId: "mow", done: true }),
		todo("blade", { sectionId: "s", parentId: "mow", position: 1 }),
	];

	it("groups by section and nests subtasks, hiding done todos", () => {
		const groups = groupTodos([section], todos, { showCompleted: false });
		expect(groups.map((g) => g.rows.map((r) => [r.todo.id, r.depth]))).toEqual([
			[["call", 0]],
			[
				["mow", 0],
				["blade", 1],
			],
		]);
		expect(groups[1].rows[0]).toMatchObject({ subtasks: 2, doneSubtasks: 1 });
	});

	it("shows done todos when asked and leaves out collapsed children", () => {
		const groups = groupTodos([section], todos, {
			showCompleted: true,
			collapsed: new Set(["mow"]),
		});
		expect(groups[0].rows.map((r) => r.todo.id)).toEqual(["call", "paint"]);
		expect(groups[1].rows.map((r) => r.todo.id)).toEqual(["mow"]);
	});
});

describe("dropping", () => {
	it("removes the dragged subtree", () => {
		const cut = withoutSubtree(rows, "a");
		expect(cut?.rest.map((r) => r.id)).toEqual([
			"section:",
			"b",
			"section:s",
			"c",
		]);
		expect(cut?.subtree).toEqual(["a1"]);
	});

	it("offers depths between the neighbours and blocks too deep places", () => {
		const cut = withoutSubtree(rows, "b");
		if (!cut) throw new Error("no cut");
		// After a1: depth 0 (top level), 1 (child of a) or 2 (child of a1).
		const afterA1 = slotsFor(cut.rest, 5, 1).filter((s) => s.index === 3);
		expect(afterA1.map((s) => s.depth)).toEqual([0, 1, 2]);
		// With a subtree of 5 levels, only the top level fits.
		const deep = slotsFor(cut.rest, 5, 5).filter((s) => s.index === 3);
		expect(deep).toEqual([{ index: 3, depth: 0, blocked: false }]);
		// Between a and its child a1 the item has to be a child of a.
		const blocked = slotsFor(cut.rest, 2, 2).filter((s) => s.index === 2);
		expect(blocked).toEqual([{ index: 2, depth: 1, blocked: true }]);
	});

	it("finds parent and position of a drop", () => {
		const cut = withoutSubtree(rows, "b");
		if (!cut) throw new Error("no cut");
		// b as the last child of a, after a1.
		expect(
			targetOf(cut.rest, { index: 3, depth: 1, blocked: false }, cut.dragged),
		).toEqual({ group: "", parentId: "a", position: 1 });
		// b into section s, before c.
		expect(
			targetOf(cut.rest, { index: 4, depth: 0, blocked: false }, cut.dragged),
		).toEqual({ group: "s", parentId: null, position: 0 });
		// b back where it was.
		expect(
			isCurrent(
				targetOf(cut.rest, { index: 3, depth: 0, blocked: false }, cut.dragged),
				cut.dragged,
			),
		).toBe(true);
	});

	it("moves down among its siblings without counting itself", () => {
		const list: DragRow[] = [
			{ kind: "header", id: "section:", group: "" },
			item("x", 0, null, 0),
			item("y", 0, null, 1),
			item("z", 0, null, 2),
		];
		const cut = withoutSubtree(list, "x");
		if (!cut) throw new Error("no cut");
		expect(
			targetOf(cut.rest, { index: 3, depth: 0, blocked: false }, cut.dragged),
		).toEqual({ group: "", parentId: null, position: 2 });
	});

	it("maps the pointer to a slot with the sideways offset", () => {
		const cut = withoutSubtree(rows, "c");
		if (!cut) throw new Error("no cut");
		// Below b, one step right: a child of b.
		expect(
			pointerSlot(cut.rest, cut.dragged, { id: "b", fraction: 0.8 }, 1, 5, 1),
		).toEqual({ index: 4, depth: 1, blocked: false });
		// At the end of the group without a section.
		expect(pointerSlot(cut.rest, cut.dragged, { endOf: "" }, 0, 5, 1)).toEqual({
			index: 4,
			depth: 0,
			blocked: false,
		});
	});

	it("indents below the item above and outdents after the parent", () => {
		expect(indentTarget(rows, "b", 5, 1)).toEqual({
			group: "",
			parentId: "a",
			position: lastPosition,
		});
		expect(indentTarget(rows, "a", 5, 2)).toBeNull();
		expect(indentTarget(rows, "c", 5, 1)).toBeNull();
		expect(indentTarget(rows, "b", 1, 1)).toBeNull();
		expect(outdentTarget(rows, "a1")).toEqual({
			group: "",
			parentId: null,
			position: 1,
		});
		expect(outdentTarget(rows, "a")).toBeNull();
	});
});
