import { describe, expect, it } from "vitest";
import type { Todo, TodoSection } from "./api";
import { boardColumns, moveSection, stepTarget, targetPosition } from "./board";

function todo(id: string, fields: Partial<Todo> = {}): Todo {
	return {
		id,
		projectId: "home",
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
		createdAt: "2026-12-01T10:00:00.000Z",
		updatedAt: "2026-12-01T10:00:00.000Z",
		...fields,
	};
}

function section(id: string, position: number): TodoSection {
	return {
		id,
		projectId: "home",
		title: id,
		position,
		todoCount: 0,
		createdAt: "2026-12-01T10:00:00.000Z",
		updatedAt: "2026-12-01T10:00:00.000Z",
	};
}

const kitchen = section("kitchen", 0);
const garden = section("garden", 1);

const keys = (columns: ReturnType<typeof boardColumns>) =>
	columns.map((c) => [c.key, c.cards.map((card) => card.todo.id)]);

describe("boardColumns", () => {
	it("puts No section first and the sections in their order", () => {
		const columns = boardColumns(
			[garden, kitchen],
			[
				todo("call"),
				todo("sink", { sectionId: "kitchen", position: 1 }),
				todo("tiles", { sectionId: "kitchen" }),
			],
			{ showCompleted: false },
		);
		expect(keys(columns)).toEqual([
			["", ["call"]],
			["kitchen", ["tiles", "sink"]],
			["garden", []],
		]);
	});

	it("leaves out an empty No section column when there are sections", () => {
		const todos = [
			todo("paint", { done: true }),
			todo("tiles", { sectionId: "kitchen" }),
		];
		expect(
			keys(boardColumns([kitchen], todos, { showCompleted: false })),
		).toEqual([["kitchen", ["tiles"]]]);
		expect(
			keys(boardColumns([kitchen], todos, { showCompleted: true }))[0],
		).toEqual(["", ["paint"]]);
	});

	it("shows an empty No section column without sections", () => {
		expect(keys(boardColumns([], [], { showCompleted: false }))).toEqual([
			["", []],
		]);
	});

	it("counts the subtasks at every depth on the card", () => {
		const columns = boardColumns(
			[garden],
			[
				todo("mow", { sectionId: "garden" }),
				todo("fuel", { sectionId: "garden", parentId: "mow", done: true }),
				todo("blade", { sectionId: "garden", parentId: "mow", position: 1 }),
				todo("file", { sectionId: "garden", parentId: "blade" }),
			],
			{ showCompleted: false },
		);
		expect(columns).toHaveLength(1);
		expect(columns[0].cards).toHaveLength(1);
		expect(columns[0].cards[0]).toMatchObject({ subtasks: 3, doneSubtasks: 1 });
	});

	it("keeps just completed cards in sight", () => {
		const columns = boardColumns([], [todo("call", { done: true })], {
			showCompleted: false,
			shown: new Set(["call"]),
		});
		expect(keys(columns)).toEqual([["", ["call"]]]);
	});
});

describe("targetPosition", () => {
	const todos = [
		todo("call"),
		todo("tiles", { sectionId: "kitchen", position: 0 }),
		todo("paint", { sectionId: "kitchen", position: 1, done: true }),
		todo("sink", { sectionId: "kitchen", position: 2 }),
	];
	const columns = boardColumns([kitchen], todos, { showCompleted: false });

	it("places the card right after the shown card before it", () => {
		expect(
			targetPosition(todos, columns, "call", { column: "kitchen", index: 1 }),
		).toBe(1);
		expect(
			targetPosition(todos, columns, "call", { column: "kitchen", index: 2 }),
		).toBe(3);
		expect(
			targetPosition(todos, columns, "call", { column: "kitchen", index: 0 }),
		).toBe(0);
	});

	it("counts without the card itself within its column", () => {
		expect(
			targetPosition(todos, columns, "tiles", { column: "kitchen", index: 1 }),
		).toBe(2);
	});
});

describe("stepTarget", () => {
	const columns = boardColumns(
		[kitchen, garden],
		[
			todo("call"),
			todo("plan", { position: 1 }),
			todo("tiles", { sectionId: "kitchen" }),
		],
		{ showCompleted: false },
	);

	it("moves to the same place in the neighbouring column", () => {
		expect(
			stepTarget(columns, "plan", { column: "", index: 1 }, "ArrowRight"),
		).toEqual({ column: "kitchen", index: 1 });
		expect(
			stepTarget(
				columns,
				"plan",
				{ column: "kitchen", index: 1 },
				"ArrowRight",
			),
		).toEqual({ column: "garden", index: 0 });
		expect(
			stepTarget(columns, "plan", { column: "", index: 1 }, "ArrowLeft"),
		).toBeNull();
	});

	it("moves up and down within the column", () => {
		expect(
			stepTarget(columns, "call", { column: "", index: 0 }, "ArrowDown"),
		).toEqual({ column: "", index: 1 });
		expect(
			stepTarget(columns, "call", { column: "", index: 1 }, "ArrowDown"),
		).toBeNull();
		expect(
			stepTarget(columns, "call", { column: "", index: 0 }, "ArrowUp"),
		).toBeNull();
	});
});

describe("moveSection", () => {
	it("renumbers the sections in their new order", () => {
		expect(
			moveSection([kitchen, garden], "garden", 0).map((s) => [
				s.id,
				s.position,
			]),
		).toEqual([
			["garden", 0],
			["kitchen", 1],
		]);
	});
});
