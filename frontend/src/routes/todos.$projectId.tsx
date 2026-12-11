import { createFileRoute } from "@tanstack/react-router";
import { ProjectRoute } from "#/features/todos/ProjectView";

/** The search params of a project: todo is the ID of the open todo. */
export type ProjectSearch = { todo?: string };

export const Route = createFileRoute("/todos/$projectId")({
	validateSearch: (search: Record<string, unknown>): ProjectSearch => ({
		todo:
			typeof search.todo === "string" && search.todo !== ""
				? search.todo
				: undefined,
	}),
	component: function TodoProjectRoute() {
		const { projectId } = Route.useParams();
		const { todo } = Route.useSearch();
		return <ProjectRoute projectId={projectId} openTodo={todo ?? null} />;
	},
});
