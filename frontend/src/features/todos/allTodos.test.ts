import { describe, expect, it } from "vitest";
import {
	allProjectsOrder,
	dueGroup,
	type FlatTodo,
	flatTodos,
	groupByDue,
} from "./allTodos";
import type { Due, TodoProject } from "./api";

function project(id: string, fields: Partial<TodoProject> = {}): TodoProject {
	return {
		id,
		parentId: null,
		title: id,
		color: null,
		position: 0,
		openCount: 0,
		todoCount: 0,
		prefs: { showCompleted: false, view: "list" },
		level: "owner",
		createdAt: "",
		updatedAt: "",
		...fields,
	};
}

function todo(id: string, fields: Partial<FlatTodo> = {}): FlatTodo {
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
		createdAt: "",
		updatedAt: "",
		sectionPosition: -1,
		...fields,
	};
}

const day = (date: string, time: string | null = null): Due => ({
	date,
	time,
	timeZone: time ? "Europe/Vienna" : null,
});

const bob = { id: "bob", slug: "bob", name: "Bob" };

describe("allProjectsOrder", () => {
	it("puts own projects depth first before shared ones", () => {
		const order = allProjectsOrder([
			project("club", { level: "read", owner: bob }),
			project("work", { position: 1 }),
			project("home"),
			project("garden", { parentId: "home" }),
		]);
		expect(order.map((p) => p.id)).toEqual(["home", "garden", "work", "club"]);
	});
});

// The same cases as TestTodoListAllProjects in the backend: Ann's "Home" and
// "Work" and Bob's shared "Club".
describe("flatTodos", () => {
	const projects = [
		project("home"),
		project("work", { position: 1 }),
		project("club", { level: "read", owner: bob }),
	];
	const todos = [
		todo("Mow lawn", { position: 0 }),
		todo("Buy fuel", { parentId: "Mow lawn", due: day("2026-12-17") }),
		todo("Call plumber", { position: 1, due: day("2026-12-17", "08:00") }),
		todo("Pay rent", {
			projectId: "work",
			priority: "urgent",
			due: day("2026-12-17"),
		}),
		todo("Pay invoice", {
			projectId: "work",
			position: 1,
			due: day("2026-12-15"),
		}),
		todo("Fix bike", { projectId: "work", position: 2, priority: "high" }),
		todo("Book room", { projectId: "club", due: day("2026-12-16") }),
	];
	const titles = (showSubtasks: boolean) =>
		flatTodos(projects, todos, { showSubtasks }).map((r) => r.todo.title);

	it("orders by day, all-day before timed, priority, then projects", () => {
		expect(titles(true)).toEqual([
			"Pay invoice",
			"Book room",
			"Pay rent",
			"Buy fuel",
			"Call plumber",
			"Fix bike",
			"Mow lawn",
		]);
	});

	it("leaves out subtasks when they are hidden", () => {
		expect(titles(false)).toEqual([
			"Pay invoice",
			"Book room",
			"Pay rent",
			"Call plumber",
			"Fix bike",
			"Mow lawn",
		]);
	});

	it("gives subtasks their parents and rows their project", () => {
		const fuel = flatTodos(projects, todos, { showSubtasks: true }).find(
			(r) => r.todo.title === "Buy fuel",
		);
		expect(fuel?.parents.map((p) => p.title)).toEqual(["Mow lawn"]);
		expect(fuel?.project.id).toBe("home");
	});

	it("orders equal todos by project, section and position", () => {
		const rows = flatTodos(
			projects,
			[
				todo("later", { sectionPosition: 0, position: 0 }),
				todo("second", { position: 1 }),
				todo("first", { position: 0 }),
				todo("work", { projectId: "work" }),
			],
			{ showSubtasks: true },
		);
		expect(rows.map((r) => r.todo.title)).toEqual([
			"first",
			"second",
			"later",
			"work",
		]);
	});
});

describe("dueGroup", () => {
	// 2026-12-17 10:00 in Vienna.
	const now = Date.UTC(2026, 11, 17, 9, 0);
	const options = { zone: "Europe/Vienna", now };

	it("splits by the day in the browser's zone", () => {
		expect(dueGroup({ due: day("2026-12-16") }, options)).toBe("overdue");
		expect(dueGroup({ due: day("2026-12-17") }, options)).toBe("today");
		expect(dueGroup({ due: day("2026-12-17", "08:00") }, options)).toBe(
			"overdue",
		);
		expect(dueGroup({ due: day("2026-12-17", "18:00") }, options)).toBe(
			"today",
		);
		expect(dueGroup({ due: day("2026-12-18", "23:00") }, options)).toBe(
			"tomorrow",
		);
		expect(dueGroup({ due: day("2026-12-19") }, options)).toBe("upcoming");
		expect(dueGroup({ due: day("2027-03-01") }, options)).toBe("upcoming");
		expect(dueGroup({ due: null }, options)).toBe("none");
	});

	it("converts a time in another zone", () => {
		// 03:00 in New York is 09:00 in Vienna, before now.
		const due = {
			date: "2026-12-17",
			time: "03:00",
			timeZone: "America/New_York",
		};
		expect(dueGroup({ due }, options)).toBe("overdue");
		expect(dueGroup({ due }, { ...options, zone: "America/New_York" })).toBe(
			"overdue",
		);
		expect(dueGroup({ due: { ...due, time: "05:00" } }, options)).toBe("today");
		// 20:00 in New York on the 17th is the 18th in Vienna.
		expect(dueGroup({ due: { ...due, time: "20:00" } }, options)).toBe(
			"tomorrow",
		);
	});

	it("puts done todos by their day, never under overdue", () => {
		expect(dueGroup({ due: day("2026-12-01"), done: true }, options)).toBe(
			"earlier",
		);
		expect(
			dueGroup({ due: day("2026-12-17", "08:00"), done: true }, options),
		).toBe("today");
		expect(dueGroup({ due: day("2026-12-18"), done: true }, options)).toBe(
			"tomorrow",
		);
	});

	it("groups rows in order and leaves out empty groups", () => {
		const groups = groupByDue(
			[
				{ due: day("2026-12-15") },
				{ due: day("2026-12-16"), done: true },
				{ due: day("2026-12-17") },
				{ due: day("2026-12-20") },
				{ due: day("2026-12-21") },
				{ due: null },
			],
			(r) => r,
			options,
		);
		expect(groups.map((g) => [g.group, g.rows.length])).toEqual([
			["overdue", 1],
			["earlier", 1],
			["today", 1],
			["upcoming", 2],
			["none", 1],
		]);
	});
});
