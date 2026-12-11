import { useQueryClient } from "@tanstack/react-query";
import { useRef } from "react";
import { ApiError } from "#/lib/api";
import {
	createTodo,
	deleteTodo,
	type NewTodo,
	type ProjectTodos,
	projectTodosQueryKey,
	type SavedTodo,
	type Todo,
	type TodoPatch,
	todoProjectsQueryKey,
	todoQueryOptions,
	updateTodo,
} from "./api";
import { subtasksOf } from "./tree";

/** Why a change wasn't saved: it failed, or the todo was changed elsewhere. */
export type SaveFailure = "failed" | "conflict";

/**
 * The todos of data with a change applied as the server would: done goes
 * down to the subtasks, open up to the ancestors, a move takes the
 * subtasks along. Positions are approximate until the todos are reloaded.
 */
export function applyPatch(
	data: ProjectTodos,
	id: string,
	patch: TodoPatch,
): ProjectTodos {
	const todo = data.todos.find((t) => t.id === id);
	if (!todo) return data;
	const below = new Set(subtasksOf(data.todos, id).map((t) => t.id));
	const ancestors = new Set<string>();
	const byId = new Map(data.todos.map((t) => [t.id, t]));
	const parentId = "parentId" in patch ? patch.parentId : todo.parentId;
	for (let p = parentId; p && !ancestors.has(p); p = byId.get(p)?.parentId) {
		ancestors.add(p);
	}
	const sectionId =
		"sectionId" in patch
			? (patch.sectionId ?? null)
			: parentId
				? (byId.get(parentId)?.sectionId ?? null)
				: todo.sectionId;
	const leaving =
		patch.projectId !== undefined && patch.projectId !== todo.projectId;
	const moved = "parentId" in patch || "sectionId" in patch;
	const done = patch.done ?? todo.done;
	const reorder = (t: Todo) =>
		t.parentId === todo.parentId &&
		t.sectionId === todo.sectionId &&
		t.position > todo.position
			? t.position - 1
			: t.position;
	const todos = data.todos
		.filter((t) => !leaving || (t.id !== id && !below.has(t.id)))
		.map((t) => {
			if (t.id === id) {
				return {
					...t,
					...patch,
					sectionId,
					parentId: parentId ?? null,
					position:
						patch.position !== undefined ? patch.position - 0.5 : t.position,
					completedAt: done
						? (t.completedAt ?? new Date().toISOString())
						: null,
				} as Todo;
			}
			if (below.has(t.id)) {
				return {
					...t,
					sectionId: moved ? sectionId : t.sectionId,
					done: done ? true : t.done,
				};
			}
			if (ancestors.has(t.id) && !done) return { ...t, done: false };
			return moved || patch.position !== undefined
				? { ...t, position: reorder(t) }
				: t;
		});
	return { ...data, todos };
}

/** data with the server's answer merged in. */
function merge(data: ProjectTodos, saved: Todo[]): ProjectTodos {
	const byId = new Map(saved.map((t) => [t.id, t]));
	const projectId = data.todos[0]?.projectId;
	return {
		...data,
		todos: data.todos
			.map((t) => byId.get(t.id) ?? t)
			.filter((t) => !projectId || t.projectId === projectId),
	};
}

/**
 * Changing, adding and deleting the todos of a project. A change shows at
 * once; the changes to one todo are sent one after the other, each with
 * the version the previous one returned. onFailure is told about a change
 * that wasn't saved, after which the todos are loaded again.
 */
export function useTodoActions(
	projectId: string,
	onFailure: (failure: SaveFailure) => void,
) {
	const queryClient = useQueryClient();
	const key = projectTodosQueryKey(projectId);
	const queues = useRef(new Map<string, Promise<unknown>>());
	const failure = useRef(onFailure);
	failure.current = onFailure;

	const current = (id: string) =>
		queryClient.getQueryData<ProjectTodos>(key)?.todos.find((t) => t.id === id);

	const refresh = () =>
		Promise.all([
			queryClient.invalidateQueries({ queryKey: key }),
			queryClient.invalidateQueries({
				queryKey: todoProjectsQueryKey,
				exact: true,
			}),
		]);

	/** Runs task after the earlier ones for id. */
	function queued<T>(id: string, task: () => Promise<T>): Promise<T> {
		const previous = queues.current.get(id) ?? Promise.resolve();
		const next = previous.catch(() => undefined).then(task);
		queues.current.set(id, next);
		void next.finally(() => {
			if (queues.current.get(id) === next) queues.current.delete(id);
		});
		return next;
	}

	function fail(error: unknown) {
		failure.current(
			error instanceof ApiError && error.code === "version_conflict"
				? "conflict"
				: "failed",
		);
		void refresh();
	}

	/** Saves patch on the todo; resolves with the server's answer or null. */
	function patch(
		id: string,
		fields: TodoPatch,
		{ reload = false }: { reload?: boolean } = {},
	): Promise<SavedTodo | null> {
		void queryClient.cancelQueries({ queryKey: key });
		queryClient.setQueryData<ProjectTodos>(key, (data) =>
			data ? applyPatch(data, id, fields) : data,
		);
		return queued(id, async () => {
			const todo = current(id);
			const version =
				todo?.version ??
				queryClient.getQueryData<Todo>(todoQueryOptions(id).queryKey)?.version;
			if (version === undefined) return null;
			try {
				const saved = await updateTodo(id, version, fields);
				queryClient.setQueryData<ProjectTodos>(key, (data) =>
					data ? merge(data, [saved.todo, ...saved.changed]) : data,
				);
				queryClient.setQueryData(todoQueryOptions(id).queryKey, saved.todo);
				if (reload || fields.projectId !== undefined) await refresh();
				else
					void queryClient.invalidateQueries({
						queryKey: todoProjectsQueryKey,
						exact: true,
					});
				return saved;
			} catch (error) {
				fail(error);
				return null;
			}
		});
	}

	async function create(fields: Omit<NewTodo, "projectId">) {
		const todo = await createTodo({ projectId, ...fields });
		await refresh();
		return todo;
	}

	async function remove(id: string) {
		await queued(id, () => deleteTodo(id));
		queryClient.removeQueries({ queryKey: todoQueryOptions(id).queryKey });
		await refresh();
	}

	return { patch, create, remove, refresh, current };
}

export type TodoActions = ReturnType<typeof useTodoActions>;
