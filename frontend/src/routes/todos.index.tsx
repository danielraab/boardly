import { createFileRoute } from "@tanstack/react-router";
import { TodosHome } from "#/features/todos/TodosLayout";

export const Route = createFileRoute("/todos/")({
	component: TodosHome,
});
