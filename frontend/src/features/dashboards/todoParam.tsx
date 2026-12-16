import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
	type HistoryState,
	useLocation,
	useNavigate,
	useRouter,
} from "@tanstack/react-router";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Toast, type ToastMessage } from "#/components/Toast";
import {
	canEditProject,
	type TodoProject,
	todoProjectsQueryOptions,
	todoQueryOptions,
} from "#/features/todos/api";
import { TodoDialog } from "#/features/todos/TodoDialog";
import {
	type SaveFailure,
	useTodoActions,
} from "#/features/todos/useTodoActions";
import { dashboardViewQueryKey } from "./api";
import type { DashboardSearch } from "./DashboardView";

/** Marks the history entry that opening a todo pushed. */
type TodoHistoryState = HistoryState & { todoOpened?: boolean };

/**
 * Opens a todo's dialog on the current dashboard by adding `todo` to its
 * address as a new history entry, so back closes it.
 */
export function useOpenTodo() {
	const navigate = useNavigate();
	return (todoId: string) =>
		void navigate({
			to: ".",
			search: (prev: DashboardSearch) => ({ ...prev, todo: todoId }),
			state: (prev) => ({ ...prev, todoOpened: true }) as TodoHistoryState,
		});
}

/** Removes `todo` from the address without a new history entry. */
export function useDropTodo() {
	const navigate = useNavigate();
	return useCallback(
		() =>
			void navigate({
				to: ".",
				search: (prev: DashboardSearch) => ({ ...prev, todo: undefined }),
				replace: true,
			}),
		[navigate],
	);
}

/**
 * The dialog of the todo in the address, as the todos page shows it. Closing
 * goes back when opening pushed the entry and replaces the address
 * otherwise, and loads the dashboard again so its widgets show the changes.
 * A todo that doesn't exist or isn't accessible drops the parameter.
 */
export function DashboardTodoDialog({ todoId }: { todoId?: string }) {
	const router = useRouter();
	const location = useLocation();
	const queryClient = useQueryClient();
	const dropTodo = useDropTodo();
	// The dialog closes once per opened todo: deleting a todo closes it, and
	// then finds the todo missing.
	const closed = useRef<string | null>(null);
	if (todoId === undefined) closed.current = null;
	const todo = useQuery({
		...todoQueryOptions(todoId ?? ""),
		enabled: todoId !== undefined,
		retry: false,
	});
	const projects = useQuery({
		...todoProjectsQueryOptions,
		enabled: todoId !== undefined,
	});
	const project = projects.data?.find((p) => p.id === todo.data?.projectId);
	const missing =
		todoId !== undefined &&
		(todo.isError || (projects.isSuccess && todo.isSuccess && !project));
	useEffect(() => {
		if (missing) dropTodo();
	}, [missing, dropTodo]);

	if (todoId === undefined || !project) return null;
	const close = () => {
		if (closed.current === todoId) return;
		closed.current = todoId;
		if ((location.state as TodoHistoryState).todoOpened) router.history.back();
		else dropTodo();
		void queryClient.invalidateQueries({ queryKey: dashboardViewQueryKey });
	};
	const navigate = (id: string) =>
		void router.navigate({
			to: ".",
			search: (prev: DashboardSearch) => ({ ...prev, todo: id }),
			replace: true,
		});
	return (
		<ProjectTodoDialog
			key={project.id}
			todoId={todoId}
			project={project}
			onOpen={navigate}
			onClose={close}
		/>
	);
}

/** The todo dialog with the actions of the todo's project. */
export function ProjectTodoDialog({
	todoId,
	project,
	onOpen,
	onClose,
}: {
	todoId: string;
	project: TodoProject;
	onOpen: (id: string) => void;
	onClose: () => void;
}) {
	const { t } = useTranslation();
	const [toast, setToast] = useState<ToastMessage | null>(null);
	const toastId = useRef(0);
	const actions = useTodoActions(project.id, (failure: SaveFailure) =>
		setToast({
			id: ++toastId.current,
			text:
				failure === "conflict"
					? t("todos.errors.conflict")
					: t("todos.errors.saveFailed"),
		}),
	);
	return (
		<>
			<TodoDialog
				todoId={todoId}
				project={project}
				canEdit={canEditProject(project)}
				actions={actions}
				onOpen={onOpen}
				onClose={onClose}
			/>
			<Toast toast={toast} onClose={() => setToast(null)} duration={5000} />
		</>
	);
}
