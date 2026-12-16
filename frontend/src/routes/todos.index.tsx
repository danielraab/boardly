import { createFileRoute } from "@tanstack/react-router";
import { TodosHome } from "#/features/todos/AllTodosView";

/** The search params of /todos: todo is the ID of the open todo. */
export type TodosSearch = { todo?: string };

export const Route = createFileRoute("/todos/")({
	validateSearch: (search: Record<string, unknown>): TodosSearch => ({
		todo:
			typeof search.todo === "string" && search.todo !== ""
				? search.todo
				: undefined,
	}),
	component: function TodosIndexRoute() {
		const { todo } = Route.useSearch();
		return <TodosHome openTodo={todo ?? null} />;
	},
});
