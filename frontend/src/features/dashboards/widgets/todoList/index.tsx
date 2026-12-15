import { useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { ListTodo } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { textInput } from "#/components/dialogStyles";
import { dashboardViewQueryKey } from "#/features/dashboards/api";
import { useOwnsWidget } from "#/features/dashboards/currentDashboard";
import { useOpenTodo } from "#/features/dashboards/todoParam";
import {
	projectTodosQueryOptions,
	todoProjectsQueryKey,
	todoProjectsQueryOptions,
	updateTodo,
} from "#/features/todos/api";
import { ApiError } from "#/lib/api";
import { parseCount } from "../recentFavourites/recent";
import type {
	WidgetKind,
	WidgetSettingsProps,
	WidgetViewProps,
} from "../registry";
import { type WidgetSize, widgetSizes } from "../sizes";
import { maxWidgetTitle, WidgetSettingsForm } from "../WidgetSettingsForm";
import {
	type ListedTodo,
	listedProjects,
	maxTodoCount,
	type TodoListData,
	type TodoListSort,
	todoListRows,
	todoListSorts,
} from "./list";
import { ProjectPicker } from "./ProjectPicker";
import { TodoListView } from "./TodoListView";

export type TodoListConfig = {
	projectId: string;
	includeSubprojects: boolean;
	sort: TodoListSort;
	count: number;
	title: string | null;
	size: WidgetSize;
	showIfPublic: boolean;
};

/** A new todo list's config, before a project is chosen. */
type DraftTodoListConfig = Omit<TodoListConfig, "projectId"> & {
	projectId: string | null;
};

/**
 * In view mode the server's data, where the owner ticks todos off and opens
 * their dialog on the dashboard; in edit mode the owner's current todos, since a
 * draft widget has no data yet and its settings may have changed.
 */
function View({ widget, editing, headingLevel }: WidgetViewProps) {
	const config = widget.config as TodoListConfig;
	const isOwner = useOwnsWidget(widget);
	if (editing && isOwner) {
		return <DraftView config={config} headingLevel={headingLevel} />;
	}
	const data = widget.data as TodoListData | undefined;
	if (!data) return null;
	if (!isOwner || editing || "missing" in data) {
		return (
			<TodoListView
				data={data}
				size={config.size}
				title={config.title}
				headingLevel={headingLevel}
			/>
		);
	}
	return (
		<OwnerTodoList data={data} config={config} headingLevel={headingLevel} />
	);
}

/** The list as the draft's settings show it, without ticking or links. */
function DraftView({
	config,
	headingLevel,
}: {
	config: TodoListConfig;
	headingLevel: number;
}) {
	const projects = useQuery(todoProjectsQueryOptions);
	const listed = listedProjects(
		projects.data ?? [],
		config.projectId,
		config.includeSubprojects,
	);
	const todos = useQueries({
		queries: listed.map((p) => projectTodosQueryOptions(p.id)),
	});
	if (!projects.data || todos.some((q) => !q.data)) return null;
	const data: TodoListData =
		listed.length === 0
			? { missing: true }
			: {
					todos: todoListRows(
						listed,
						(id) => todos[listed.findIndex((p) => p.id === id)]?.data,
						config,
					),
				};
	return (
		<TodoListView
			data={data}
			size={config.size}
			title={config.title}
			headingLevel={headingLevel}
		/>
	);
}

/** Why a tick wasn't saved. */
type SaveError = "conflict" | "failed";

/** What changed about a listed todo since the data was loaded. */
type Changed = { done: boolean; version: number };

/**
 * The owner's list. Ticked rows stay where they are, checked and struck
 * through, and can be unticked, until the dashboard's data is loaded again.
 */
function OwnerTodoList({
	data,
	config,
	headingLevel,
}: {
	data: { todos: ListedTodo[] };
	config: TodoListConfig;
	headingLevel: number;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const openTodo = useOpenTodo();
	const [loaded, setLoaded] = useState(data);
	const [changed, setChanged] = useState<Record<string, Changed>>({});
	const [error, setError] = useState<SaveError | null>(null);
	if (loaded !== data) {
		// New data from the server starts over.
		setLoaded(data);
		setChanged({});
		setError(null);
	}

	const stateOf = (todo: ListedTodo): Changed =>
		(todo.id && changed[todo.id]) || {
			done: false,
			version: todo.version ?? 0,
		};

	const check = async (todo: ListedTodo, done: boolean) => {
		const id = todo.id;
		if (!id) return;
		const before = stateOf(todo);
		setError(null);
		setChanged((c) => ({ ...c, [id]: { ...before, done } }));
		try {
			const saved = await updateTodo(id, before.version, { done });
			setChanged((c) => {
				const next = { ...c };
				for (const s of [saved.todo, ...saved.changed]) {
					next[s.id] = { done: s.done, version: s.version };
				}
				return next;
			});
			void queryClient.invalidateQueries({ queryKey: todoProjectsQueryKey });
			void queryClient.invalidateQueries({ queryKey: ["todos"] });
		} catch (err) {
			setChanged((c) => ({ ...c, [id]: before }));
			if (err instanceof ApiError && err.code === "version_conflict") {
				setError("conflict");
				// Reloads the dashboard, which lists the todos as they are now.
				void queryClient.invalidateQueries({
					queryKey: dashboardViewQueryKey,
				});
			} else {
				setError("failed");
			}
		}
	};

	return (
		<TodoListView
			data={data}
			size={config.size}
			title={config.title}
			headingLevel={headingLevel}
			isDone={(todo) => stateOf(todo).done}
			onCheck={(todo, done) => void check(todo, done)}
			onOpen={(todo) => {
				if (todo.id) openTodo(todo.id);
			}}
			message={
				error &&
				t(
					error === "conflict"
						? "dashboards.widgets.todoList.changedElsewhere"
						: "dashboards.widgets.todoList.changeFailed",
				)
			}
		/>
	);
}

function Settings(props: WidgetSettingsProps) {
	const { t } = useTranslation();
	const config = props.widget.config as DraftTodoListConfig;
	const [projectId, setProjectId] = useState(config.projectId);
	const [includeSubprojects, setIncludeSubprojects] = useState(
		config.includeSubprojects,
	);
	const [sort, setSort] = useState(config.sort);
	const [title, setTitle] = useState(config.title ?? "");
	const [count, setCount] = useState(String(config.count));
	const [size, setSize] = useState(config.size);
	const [showIfPublic, setShowIfPublic] = useState(config.showIfPublic);
	const countValue = parseCount(count, maxTodoCount);

	return (
		<WidgetSettingsForm
			title={t(
				props.isNew
					? "dashboards.widgets.todoList.addTitle"
					: "dashboards.widgets.todoList.editTitle",
			)}
			widget={props.widget}
			isNew={props.isNew}
			desktopColumns={props.desktopColumns}
			valid={projectId !== null && countValue !== null}
			onApply={(dims) =>
				props.onApply({
					...props.widget,
					...dims,
					config: {
						projectId: projectId ?? "",
						includeSubprojects,
						sort,
						count: countValue ?? config.count,
						title: title.trim() || null,
						size,
						showIfPublic,
					} satisfies TodoListConfig,
				})
			}
			onDelete={props.onDelete}
		>
			<ProjectPicker
				id="todo-list-project"
				label={t("dashboards.widgets.todoList.projectLabel")}
				value={projectId}
				onChange={setProjectId}
			/>
			<div className="flex items-start gap-3">
				<input
					id="todo-list-subprojects"
					type="checkbox"
					checked={includeSubprojects}
					onChange={(e) => setIncludeSubprojects(e.target.checked)}
					className="mt-1 size-4 accent-ink"
				/>
				<label htmlFor="todo-list-subprojects" className="text-sm font-medium">
					{t("dashboards.widgets.todoList.subprojectsLabel")}
				</label>
			</div>
			<div>
				<label htmlFor="todo-list-title" className="block text-sm font-medium">
					{t("dashboards.widgets.todoList.titleLabel")}
				</label>
				<input
					id="todo-list-title"
					value={title}
					maxLength={maxWidgetTitle}
					onChange={(e) => setTitle(e.target.value)}
					aria-describedby="todo-list-title-hint"
					className={textInput}
				/>
				<p id="todo-list-title-hint" className="mt-1 text-sm text-muted">
					{t("dashboards.widgets.todoList.titleHint")}
				</p>
			</div>
			<div className="grid grid-cols-2 gap-3">
				<div>
					<label htmlFor="todo-list-sort" className="block text-sm font-medium">
						{t("dashboards.widgets.todoList.sortLabel")}
					</label>
					<select
						id="todo-list-sort"
						value={sort}
						onChange={(e) => setSort(e.target.value as TodoListSort)}
						className={textInput}
					>
						{todoListSorts.map((s) => (
							<option key={s} value={s}>
								{t(`dashboards.widgets.todoList.sort.${s}`)}
							</option>
						))}
					</select>
				</div>
				<div>
					<label
						htmlFor="todo-list-count"
						className="block text-sm font-medium"
					>
						{t("dashboards.widgets.todoList.countLabel")}
					</label>
					<input
						id="todo-list-count"
						type="number"
						inputMode="numeric"
						min={1}
						max={maxTodoCount}
						step={1}
						required
						value={count}
						onChange={(e) => setCount(e.target.value)}
						aria-invalid={countValue === null || undefined}
						aria-describedby="todo-list-count-hint"
						className={textInput}
					/>
					<p id="todo-list-count-hint" className="mt-1 text-sm text-muted">
						{t("dashboards.widgets.todoList.countHint", { max: maxTodoCount })}
					</p>
				</div>
			</div>
			<div>
				<label htmlFor="todo-list-size" className="block text-sm font-medium">
					{t("dashboards.widgets.sizeLabel")}
				</label>
				<select
					id="todo-list-size"
					value={size}
					onChange={(e) => setSize(e.target.value as WidgetSize)}
					className={textInput}
				>
					{widgetSizes.map((s) => (
						<option key={s} value={s}>
							{t(`dashboards.widgets.size.${s}`)}
						</option>
					))}
				</select>
			</div>
			<div className="flex items-start gap-3">
				<input
					id="todo-list-public"
					type="checkbox"
					checked={showIfPublic}
					onChange={(e) => setShowIfPublic(e.target.checked)}
					aria-describedby="todo-list-public-hint"
					className="mt-1 size-4 accent-ink"
				/>
				<div>
					<label htmlFor="todo-list-public" className="text-sm font-medium">
						{t("dashboards.widgets.todoList.publicLabel")}
					</label>
					<p id="todo-list-public-hint" className="text-sm text-muted">
						{t("dashboards.widgets.todoList.publicHint")}
					</p>
				</div>
			</div>
		</WidgetSettingsForm>
	);
}

export const todoListKind: WidgetKind = {
	kind: "todo_list",
	icon: ListTodo,
	group: "todos",
	labelKey: "dashboards.widgets.todoList.name",
	descriptionKey: "dashboards.widgets.todoList.description",
	defaultConfig: (): DraftTodoListConfig => ({
		projectId: null,
		includeSubprojects: true,
		sort: "manual",
		count: 10,
		title: null,
		size: "M",
		showIfPublic: false,
	}),
	View,
	Settings,
};
