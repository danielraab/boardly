import {
	type Due,
	isOwnProject,
	type Priority,
	type Todo,
	type TodoProject,
} from "./api";
import { browserZone, dueLabel, instantOf } from "./due";
import { buildProjectTree, flattenProjects } from "./tree";

/**
 * Projects in the order of the all-todos view, as the server orders them for
 * the todo list widget: the user's own projects depth first, then the shared
 * ones, each owner's together, depth first.
 */
export function allProjectsOrder(projects: TodoProject[]): TodoProject[] {
	const depthFirst = (list: TodoProject[]) =>
		flattenProjects(buildProjectTree(list), new Set()).map((n) => n.project);
	const owners = new Map<string, TodoProject[]>();
	for (const p of projects) {
		if (isOwnProject(p)) continue;
		const owner = p.owner?.id ?? "";
		owners.set(owner, [...(owners.get(owner) ?? []), p]);
	}
	return [
		...depthFirst(projects.filter(isOwnProject)),
		...[...owners.values()].flatMap(depthFirst),
	];
}

const priorityRank: Record<Priority, number> = {
	urgent: 0,
	high: 1,
	normal: 2,
	low: 3,
};

/** When a due date falls, for sorting: a floating time in the browser's zone. */
function dueInstant(due: Due): number {
	return instantOf(
		due.date,
		due.time ?? "00:00",
		due.timeZone ?? browserZone(),
	);
}

/**
 * Due dates by day, todos without one last, then a day without a time before
 * one with a time, then by the due moment.
 */
export function compareDueDay(a: Due | null, b: Due | null): number {
	if (!a || !b) return (a ? 0 : 1) - (b ? 0 : 1);
	if (a.date !== b.date) return a.date < b.date ? -1 : 1;
	return (a.time ? 1 : 0) - (b.time ? 1 : 0) || dueInstant(a) - dueInstant(b);
}

/** A todo with what the flat order needs beyond it. */
export type FlatTodo = Todo & { sectionPosition?: number };

/** A row of a flat list: the todo, its parents (top first) and its project. */
export type FlatRow<T extends FlatTodo> = {
	todo: T;
	parents: T[];
	project: TodoProject;
};

const compareArrays = (a: number[], b: number[]) => {
	for (let i = 0; i < Math.min(a.length, b.length); i++) {
		if (a[i] !== b[i]) return a[i] - b[i];
	}
	return a.length - b.length;
};

/**
 * The todos as one flat list, each placed by its own due date: due day (none
 * last), all-day before timed, the due moment, priority, then as in their
 * projects: project order (from allProjectsOrder), section, the positions down
 * its parents and its own, and ID. Without showSubtasks, only top-level todos.
 * Todos of projects not in projects, and subtasks whose parent is missing,
 * are left out. The server orders a widget grouped by due date the same way.
 */
export function flatTodos<T extends FlatTodo>(
	projects: TodoProject[],
	todos: T[],
	{ showSubtasks }: { showSubtasks: boolean },
): FlatRow<T>[] {
	const projectIndex = new Map(projects.map((p, i) => [p.id, i]));
	const byId = new Map(todos.map((t) => [t.id, t]));
	type Keyed = FlatRow<T> & { path: number[]; index: number };
	const rows: Keyed[] = [];
	for (const todo of todos) {
		const index = projectIndex.get(todo.projectId);
		if (index === undefined) continue;
		if (!showSubtasks && todo.parentId) continue;
		const parents: T[] = [];
		let parentId = todo.parentId;
		let complete = true;
		while (parentId) {
			const parent = byId.get(parentId);
			if (!parent) {
				complete = false;
				break;
			}
			parents.unshift(parent);
			parentId = parent.parentId;
		}
		if (!complete) continue;
		rows.push({
			todo,
			parents,
			project: projects[index],
			index,
			path: [...parents.map((p) => p.position), todo.position],
		});
	}
	rows.sort(
		(a, b) =>
			compareDueDay(a.todo.due, b.todo.due) ||
			priorityRank[a.todo.priority] - priorityRank[b.todo.priority] ||
			a.index - b.index ||
			(a.todo.sectionPosition ?? -1) - (b.todo.sectionPosition ?? -1) ||
			compareArrays(a.path, b.path) ||
			(a.todo.id < b.todo.id ? -1 : a.todo.id > b.todo.id ? 1 : 0),
	);
	return rows.map(({ todo, parents, project }) => ({ todo, parents, project }));
}

export const dueGroups = [
	"overdue",
	"earlier",
	"today",
	"tomorrow",
	"upcoming",
	"none",
] as const;
export type DueGroup = (typeof dueGroups)[number];

/**
 * The group of a todo: none without a due date, overdue when it is open and
 * its due date is before today or its due time has passed in the browser,
 * otherwise by its due day in the browser's zone: earlier (only done todos
 * get there), today, tomorrow or upcoming.
 */
export function dueGroup(
	todo: { due: Due | null; done?: boolean },
	options: { zone?: string; now?: number } = {},
): DueGroup {
	if (!todo.due) return "none";
	const { overdue, days } = dueLabel(todo.due, options);
	if (overdue && !todo.done) return "overdue";
	if (days < 0) return "earlier";
	if (days === 0) return "today";
	return days === 1 ? "tomorrow" : "upcoming";
}

/**
 * Splits rows, already in the flat order, into the groups that have rows, in
 * the order of dueGroups, keeping their order within each.
 */
export function groupByDue<R>(
	rows: R[],
	todoOf: (row: R) => { due: Due | null; done?: boolean },
	options: { zone?: string; now?: number } = {},
): { group: DueGroup; rows: R[] }[] {
	const groups = new Map<DueGroup, R[]>(dueGroups.map((g) => [g, []]));
	for (const row of rows) {
		groups.get(dueGroup(todoOf(row), options))?.push(row);
	}
	return dueGroups
		.map((group) => ({ group, rows: groups.get(group) ?? [] }))
		.filter((g) => g.rows.length > 0);
}
