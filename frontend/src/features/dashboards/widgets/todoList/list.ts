import {
	allProjectsOrder,
	type FlatTodo,
	flatTodos,
} from "#/features/todos/allTodos";
import {
	type ListedTodo as AllListedTodo,
	canEditProject,
	type Due,
	isOwnProject,
	type Priority,
	type ProjectTodos,
	type Todo,
	type TodoProject,
} from "#/features/todos/api";
import { browserZone, instantOf } from "#/features/todos/due";
import {
	buildProjectTree,
	flattenProjects,
	subprojects,
} from "#/features/todos/tree";

export type TodoListSort = "manual" | "due" | "priority" | "created";

export const todoListSorts: TodoListSort[] = [
	"manual",
	"due",
	"priority",
	"created",
];

export const maxTodoCount = 100;

/**
 * A row of a todo list. Visitors get only depth, title, priority, due and,
 * with subprojects included, projectTitle; the widget's owner also the rest.
 */
export type ListedTodo = {
	id?: string;
	projectId?: string;
	projectTitle?: string;
	/** 0 for a top-level todo. */
	depth: number;
	title: string;
	priority: Priority;
	due: Due | null;
	hasDescription?: boolean;
	version?: number;
	canComplete?: boolean;
	/** It repeats in a CalDAV client and can't be ticked off here. */
	recurring?: boolean;
	/** Grouped by due date: the titles of a subtask's parents, top first. */
	parents?: string[];
};

/** canAdd only comes for the widget's owner. */
export type TodoListData =
	| { missing: true }
	| { todos: ListedTodo[]; canAdd?: boolean };

export type TodoListScope = "project" | "all";

export type TodoListOptions = {
	projectId: string;
	includeSubprojects: boolean;
	sort: TodoListSort;
	count: number;
};

/**
 * The projects a todo list reads, in their manual order: the project, then
 * with includeSubprojects its subprojects depth first. Empty when the
 * project isn't among projects.
 */
export function listedProjects(
	projects: TodoProject[],
	projectId: string,
	includeSubprojects: boolean,
): TodoProject[] {
	const root = projects.find((p) => p.id === projectId);
	if (!root) return [];
	if (!includeSubprojects) return [root];
	const set = [root, ...subprojects(projects, projectId)];
	// The root's parent isn't in the set, so it is the tree's only top.
	return flattenProjects(buildProjectTree(set), new Set()).map(
		(n) => n.project,
	);
}

const priorityRank: Record<Priority, number> = {
	urgent: 0,
	high: 1,
	normal: 2,
	low: 3,
};

/** When a due date falls, for sorting: date-only at the start of its day. */
function dueInstant(due: Due): number {
	return instantOf(
		due.date,
		due.time ?? "00:00",
		due.timeZone ?? browserZone(),
	);
}

/** Earliest first, todos without a due date last. */
function compareDue(a: Due | null, b: Due | null): number {
	if (!a || !b) return (a ? 0 : 1) - (b ? 0 : 1);
	return dueInstant(a) - dueInstant(b);
}

type Entry = { todo: Todo; projectIndex: number; sectionPosition: number };

function compareFor(sort: TodoListSort) {
	const tie = (a: Entry, b: Entry) =>
		a.todo.position - b.todo.position ||
		(a.todo.id < b.todo.id ? -1 : a.todo.id > b.todo.id ? 1 : 0);
	switch (sort) {
		case "due":
			return (a: Entry, b: Entry) =>
				compareDue(a.todo.due, b.todo.due) || tie(a, b);
		case "priority":
			return (a: Entry, b: Entry) =>
				priorityRank[a.todo.priority] - priorityRank[b.todo.priority] ||
				compareDue(a.todo.due, b.todo.due) ||
				tie(a, b);
		case "created":
			return (a: Entry, b: Entry) =>
				Date.parse(b.todo.createdAt) - Date.parse(a.todo.createdAt) ||
				tie(a, b);
		default:
			return (a: Entry, b: Entry) =>
				a.projectIndex - b.projectIndex ||
				a.sectionPosition - b.sectionPosition ||
				tie(a, b);
	}
}

/**
 * The rows of a todo list, as the server lists them for the widget's owner:
 * the open todos of the projects (from listedProjects), subtasks directly
 * below their parent, siblings sorted at every level, cut after count rows.
 */
export function todoListRows(
	projects: TodoProject[],
	todosOf: (projectId: string) => ProjectTodos | undefined,
	options: Omit<TodoListOptions, "projectId">,
): ListedTodo[] {
	const children = new Map<string | null, Entry[]>();
	projects.forEach((project, projectIndex) => {
		const data = todosOf(project.id);
		if (!data) return;
		const sectionPosition = new Map(
			data.sections.map((s) => [s.id, s.position]),
		);
		for (const todo of data.todos) {
			if (todo.done) continue;
			const entry = {
				todo,
				projectIndex,
				sectionPosition: todo.sectionId
					? (sectionPosition.get(todo.sectionId) ?? -1)
					: -1,
			};
			children.set(todo.parentId, [
				...(children.get(todo.parentId) ?? []),
				entry,
			]);
		}
	});
	const compare = compareFor(options.sort);
	const rows: ListedTodo[] = [];
	const walk = (parent: string | null, depth: number) => {
		for (const { todo, projectIndex } of (children.get(parent) ?? []).sort(
			compare,
		)) {
			if (rows.length >= options.count) return;
			const project = projects[projectIndex];
			rows.push({
				id: todo.id,
				projectId: todo.projectId,
				projectTitle: options.includeSubprojects ? project.title : undefined,
				depth,
				title: todo.title,
				priority: todo.priority,
				due: todo.due,
				hasDescription: todo.description !== null,
				version: todo.version,
				canComplete: canEditProject(project),
				recurring: todo.recurring,
			});
			walk(todo.id, depth + 1);
		}
	};
	walk(null, 0);
	return rows;
}

/** The settings of a todo list that decide its rows. */
export type DraftOptions = {
	scope: TodoListScope;
	includeSubprojects: boolean;
	includeShared: boolean;
	showSubtasks: boolean;
	groupByDue: boolean;
	sort: TodoListSort;
	count: number;
};

/**
 * The rows of a todo list for its owner, as the server lists them, from the
 * projects it reads (in their order) and their todos: open ones only,
 * without subtasks unless showSubtasks, flat and placed by due date with
 * groupByDue, otherwise as trees by todoListRows.
 */
export function draftRows(
	projects: TodoProject[],
	todosOf: (projectId: string) => ProjectTodos | undefined,
	options: DraftOptions,
): ListedTodo[] {
	const named = options.scope === "all" || options.includeSubprojects;
	const visible = (data: ProjectTodos): ProjectTodos => ({
		...data,
		todos: data.todos.filter(
			(t) => !t.done && (options.showSubtasks || !t.parentId),
		),
	});
	if (!options.groupByDue) {
		return todoListRows(
			projects,
			(id) => {
				const data = todosOf(id);
				return data && visible(data);
			},
			{ ...options, includeSubprojects: named },
		);
	}
	const todos: FlatTodo[] = projects.flatMap((project) => {
		const data = todosOf(project.id);
		if (!data) return [];
		const sectionPosition = new Map(
			data.sections.map((s) => [s.id, s.position]),
		);
		return visible(data).todos.map((todo) => ({
			...todo,
			sectionPosition: todo.sectionId
				? (sectionPosition.get(todo.sectionId) ?? -1)
				: -1,
		}));
	});
	return flatTodos(projects, todos, { showSubtasks: true })
		.slice(0, options.count)
		.map(({ todo, parents, project }) => ({
			id: todo.id,
			projectId: todo.projectId,
			projectTitle: named ? project.title : undefined,
			depth: 0,
			title: todo.title,
			priority: todo.priority,
			due: todo.due,
			hasDescription: todo.description !== null,
			version: todo.version,
			canComplete: canEditProject(project),
			recurring: todo.recurring,
			parents: parents.length > 0 ? parents.map((p) => p.title) : undefined,
		}));
}

/**
 * The projects a todo list of all projects reads: the owner's own, and with
 * includeShared the shared ones, in the order of the all-todos view.
 */
export function allListedProjects(
	projects: TodoProject[],
	includeShared: boolean,
): TodoProject[] {
	return allProjectsOrder(
		includeShared ? projects : projects.filter(isOwnProject),
	);
}

/**
 * The todos of GET /api/todos as each project's ProjectTodos, with the
 * sections their positions stand for.
 */
export function projectTodosFromAll(
	todos: AllListedTodo[],
): (projectId: string) => ProjectTodos {
	return (projectId) => {
		const own = todos.filter((t) => t.projectId === projectId);
		const sections = new Map<string, number>();
		for (const t of own) {
			if (t.sectionId) sections.set(t.sectionId, t.sectionPosition);
		}
		return {
			sections: [...sections].map(([id, position]) => ({
				id,
				projectId,
				title: "",
				position,
				todoCount: 0,
				createdAt: "",
				updatedAt: "",
			})),
			todos: own,
		};
	};
}
