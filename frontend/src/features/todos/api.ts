import { queryOptions } from "@tanstack/react-query";
import type { NoteColour } from "#/features/notes/colours";
import type { NoteDoc } from "#/features/notes/document/types";
import { api } from "#/lib/api";

/** How deeply projects nest: a top-level project is level 1. */
export const maxProjectDepth = 3;
/** How deeply todos nest: a top-level todo is level 1. */
export const maxTodoDepth = 5;

export type TodoView = "list" | "board";

export type TodoProjectPrefs = { showCompleted: boolean; view: TodoView };

export type TodoProject = {
	id: string;
	parentId: string | null;
	title: string;
	color: NoteColour | null;
	position: number;
	/** Open todos in the project itself, subtasks included. */
	openCount: number;
	/** All todos in the project itself, subtasks included. */
	todoCount: number;
	prefs: TodoProjectPrefs;
	createdAt: string;
	updatedAt: string;
};

export type TodoSection = {
	id: string;
	projectId: string;
	title: string;
	position: number;
	/** Its todos, done ones and subtasks included. */
	todoCount: number;
	createdAt: string;
	updatedAt: string;
};

export const priorities = ["urgent", "high", "normal", "low"] as const;
export type Priority = (typeof priorities)[number];

/**
 * A due date: a date (YYYY-MM-DD), an optional wall-clock time (HH:MM) and an
 * optional IANA zone; a time without a zone is floating.
 */
export type Due = {
	date: string;
	time: string | null;
	timeZone: string | null;
};

export type Todo = {
	id: string;
	projectId: string;
	sectionId: string | null;
	parentId: string | null;
	position: number;
	title: string;
	description: NoteDoc | null;
	priority: Priority;
	due: Due | null;
	done: boolean;
	completedAt: string | null;
	version: number;
	createdAt: string;
	updatedAt: string;
};

export type ProjectTodos = { sections: TodoSection[]; todos: Todo[] };

export const todoProjectsQueryKey = ["todo-projects"] as const;

export const todoProjectsQueryOptions = queryOptions({
	queryKey: todoProjectsQueryKey,
	queryFn: () => api<TodoProject[]>("/api/todo-projects"),
});

export const projectTodosQueryKey = (projectId: string) =>
	["todo-projects", projectId, "todos"] as const;

/** A project's sections and todos, done ones included. */
export const projectTodosQueryOptions = (projectId: string) =>
	queryOptions({
		queryKey: projectTodosQueryKey(projectId),
		queryFn: () =>
			api<ProjectTodos>(
				`/api/todo-projects/${encodeURIComponent(projectId)}/todos?done=all`,
			),
	});

export const todoQueryOptions = (id: string) =>
	queryOptions({
		queryKey: ["todos", id] as const,
		queryFn: () => api<Todo>(`/api/todos/${encodeURIComponent(id)}`),
	});

export function createProject(fields: {
	title: string;
	color?: NoteColour | null;
	parentId?: string | null;
}) {
	return api<TodoProject>("/api/todo-projects", {
		method: "POST",
		json: fields,
	});
}

export function updateProject(
	id: string,
	fields: Partial<{
		title: string;
		color: NoteColour | null;
		parentId: string | null;
		position: number;
	}>,
) {
	return api<TodoProject>(`/api/todo-projects/${encodeURIComponent(id)}`, {
		method: "PATCH",
		json: fields,
	});
}

export function deleteProject(id: string) {
	return api<void>(`/api/todo-projects/${encodeURIComponent(id)}`, {
		method: "DELETE",
	});
}

/** Saves the given preferences and keeps the others. */
export function saveProjectPrefs(id: string, prefs: Partial<TodoProjectPrefs>) {
	return api<TodoProjectPrefs>(
		`/api/todo-projects/${encodeURIComponent(id)}/prefs`,
		{ method: "PUT", json: prefs },
	);
}

export function createSection(fields: {
	projectId: string;
	title: string;
	position?: number;
}) {
	return api<TodoSection>("/api/todo-sections", {
		method: "POST",
		json: fields,
	});
}

export function updateSection(
	id: string,
	fields: Partial<{ title: string; position: number }>,
) {
	return api<TodoSection>(`/api/todo-sections/${encodeURIComponent(id)}`, {
		method: "PATCH",
		json: fields,
	});
}

export function deleteSection(id: string) {
	return api<void>(`/api/todo-sections/${encodeURIComponent(id)}`, {
		method: "DELETE",
	});
}

export type NewTodo = {
	projectId: string;
	title: string;
	sectionId?: string | null;
	parentId?: string | null;
	position?: number;
	priority?: Priority;
	due?: Due | null;
};

export function createTodo(fields: NewTodo) {
	return api<Todo>("/api/todos", { method: "POST", json: fields });
}

export type TodoPatch = Partial<{
	title: string;
	description: NoteDoc | null;
	priority: Priority;
	due: Due | null;
	done: boolean;
	projectId: string;
	sectionId: string | null;
	parentId: string | null;
	position: number;
}>;

/** The answer to a change: the todo and the others the server changed with it. */
export type SavedTodo = { todo: Todo; changed: Todo[] };

export function updateTodo(id: string, version: number, fields: TodoPatch) {
	return api<SavedTodo>(`/api/todos/${encodeURIComponent(id)}`, {
		method: "PATCH",
		json: { version, ...fields },
	});
}

export function deleteTodo(id: string) {
	return api<void>(`/api/todos/${encodeURIComponent(id)}`, {
		method: "DELETE",
	});
}
