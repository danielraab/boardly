import { useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { ListTodo, Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { textInput } from "#/components/dialogStyles";
import { useMe } from "#/features/auth/session";
import { dashboardViewQueryKey } from "#/features/dashboards/api";
import { useOwnsWidget } from "#/features/dashboards/currentDashboard";
import { useOpenTodo } from "#/features/dashboards/todoParam";
import {
	allTodosQueryOptions,
	createTodo,
	projectTodosQueryOptions,
	todoProjectsQueryKey,
	todoProjectsQueryOptions,
	updateTodo,
} from "#/features/todos/api";
import { QuickAddForm, quickAddSelect } from "#/features/todos/QuickAdd";
import {
	addTargets,
	TargetProjectSelect,
} from "#/features/todos/TargetProjectSelect";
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
	allListedProjects,
	draftRows,
	type ListedTodo,
	listedProjects,
	maxTodoCount,
	projectTodosFromAll,
	type TodoListData,
	type TodoListScope,
	type TodoListSort,
	todoListSorts,
} from "./list";
import { ProjectPicker } from "./ProjectPicker";
import { TodoListView } from "./TodoListView";

export type TodoListConfig = {
	/** Missing in configs saved before it existed: the scope project. */
	scope?: TodoListScope;
	/** Only with the scope project. */
	projectId?: string;
	includeSubprojects: boolean;
	/** With the scope all; missing means on. */
	includeShared?: boolean;
	/** Missing means on. */
	showSubtasks?: boolean;
	/** Only with the sort due. */
	groupByDue?: boolean;
	sort: TodoListSort;
	count: number;
	title: string | null;
	size: WidgetSize;
	showIfPublic: boolean;
};

/** A new todo list's config, before a project is chosen. */
type DraftTodoListConfig = Omit<TodoListConfig, "projectId"> & {
	projectId?: string | null;
};

/** A config with the defaults of the fields older configs don't have. */
function withDefaults(config: TodoListConfig) {
	return {
		...config,
		scope: config.scope ?? "project",
		includeShared: config.includeShared ?? true,
		showSubtasks: config.showSubtasks ?? true,
		groupByDue: config.groupByDue ?? false,
	} satisfies TodoListConfig;
}

/**
 * In view mode the server's data, where the owner ticks todos off and opens
 * their dialog on the dashboard; in edit mode the owner's current todos, since a
 * draft widget has no data yet and its settings may have changed.
 */
function View({ widget, editing, headingLevel }: WidgetViewProps) {
	const config = withDefaults(widget.config as TodoListConfig);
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
				grouped={config.groupByDue}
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
	config: ReturnType<typeof withDefaults>;
	headingLevel: number;
}) {
	const all = config.scope === "all";
	const projects = useQuery(todoProjectsQueryOptions);
	const listed = all
		? allListedProjects(projects.data ?? [], config.includeShared)
		: listedProjects(
				projects.data ?? [],
				config.projectId ?? "",
				config.includeSubprojects,
			);
	const allTodos = useQuery({
		...allTodosQueryOptions({ shared: config.includeShared, recent: false }),
		enabled: all,
	});
	const todos = useQueries({
		queries: (all ? [] : listed).map((p) => projectTodosQueryOptions(p.id)),
	});
	if (!projects.data) return null;
	if (all ? !allTodos.data : todos.some((q) => !q.data)) return null;
	const todosOf = all
		? projectTodosFromAll(allTodos.data ?? [])
		: (id: string) => todos[listed.findIndex((p) => p.id === id)]?.data;
	const data: TodoListData =
		!all && listed.length === 0
			? { missing: true }
			: { todos: draftRows(listed, todosOf, config) };
	return (
		<TodoListView
			data={data}
			size={config.size}
			title={config.title}
			headingLevel={headingLevel}
			grouped={config.groupByDue}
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
	data: { todos: ListedTodo[]; canAdd?: boolean };
	config: ReturnType<typeof withDefaults>;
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
			grouped={config.groupByDue}
			footer={data.canAdd ? <AddInList config={config} /> : null}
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

/**
 * "Add todo" at the end of the owner's list: adds to the list's project, or
 * with all projects to the inbox, or without one to a project they pick.
 * The dashboard's data is loaded again after each todo.
 */
function AddInList({ config }: { config: ReturnType<typeof withDefaults> }) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const me = useMe();
	const projects = useQuery(todoProjectsQueryOptions);
	const [open, setOpen] = useState(false);
	const targets = addTargets(projects.data ?? []);
	// The widget's project, or for all projects the inbox, while it can take
	// todos; a project picked in the form wins while the form is open.
	const preset =
		config.scope === "project"
			? (config.projectId ?? null)
			: (me.data?.inboxProjectId ?? null);
	const [picked, setPicked] = useState<string | null>(null);
	const target =
		picked ?? (targets.some((p) => p.id === preset) ? preset : null);
	if (!open) {
		return (
			<button
				type="button"
				onClick={() => setOpen(true)}
				className="mt-1 inline-flex items-center gap-1.5 rounded-sm text-sm text-muted outline-offset-2 hover:text-accent"
			>
				<Plus className="size-4" aria-hidden />
				{t("dashboards.widgets.todoList.add")}
			</button>
		);
	}
	return (
		<QuickAddForm
			ready={target !== null}
			failedText={t("dashboards.widgets.todoList.addFailed")}
			onClose={() => {
				setOpen(false);
				setPicked(null);
			}}
			onAdd={async (fields) => {
				if (!target) return;
				await createTodo({ projectId: target, ...fields });
				await queryClient.invalidateQueries({
					queryKey: dashboardViewQueryKey,
				});
				void queryClient.invalidateQueries({ queryKey: todoProjectsQueryKey });
			}}
			extra={
				<TargetProjectSelect
					projects={projects.data ?? []}
					value={target}
					onChange={setPicked}
					label={t("dashboards.widgets.todoList.addProject")}
					placeholder={t("dashboards.widgets.todoList.chooseProject")}
					className={quickAddSelect}
				/>
			}
		/>
	);
}

function Settings(props: WidgetSettingsProps) {
	const { t } = useTranslation();
	const config = props.widget.config as DraftTodoListConfig;
	const [scope, setScope] = useState<TodoListScope>(config.scope ?? "project");
	const [includeShared, setIncludeShared] = useState(
		config.includeShared ?? true,
	);
	const [showSubtasks, setShowSubtasks] = useState(config.showSubtasks ?? true);
	const [groupByDue, setGroupByDue] = useState(config.groupByDue ?? false);
	const [projectId, setProjectId] = useState(config.projectId ?? null);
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
			valid={(scope === "all" || projectId !== null) && countValue !== null}
			onApply={(dims) =>
				props.onApply({
					...props.widget,
					...dims,
					config: {
						scope,
						...(scope === "project" ? { projectId: projectId ?? "" } : {}),
						includeSubprojects: scope === "project" && includeSubprojects,
						includeShared,
						showSubtasks,
						groupByDue: sort === "due" && groupByDue,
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
			<div>
				<label htmlFor="todo-list-scope" className="block text-sm font-medium">
					{t("dashboards.widgets.todoList.scopeLabel")}
				</label>
				<select
					id="todo-list-scope"
					value={scope}
					onChange={(e) => setScope(e.target.value as TodoListScope)}
					className={textInput}
				>
					<option value="project">
						{t("dashboards.widgets.todoList.scope.project")}
					</option>
					<option value="all">
						{t("dashboards.widgets.todoList.scope.all")}
					</option>
				</select>
			</div>
			{scope === "project" ? (
				<>
					<ProjectPicker
						id="todo-list-project"
						label={t("dashboards.widgets.todoList.projectLabel")}
						value={projectId}
						onChange={setProjectId}
					/>
					<Checkbox
						id="todo-list-subprojects"
						checked={includeSubprojects}
						onChange={setIncludeSubprojects}
						label={t("dashboards.widgets.todoList.subprojectsLabel")}
					/>
				</>
			) : (
				<Checkbox
					id="todo-list-shared"
					checked={includeShared}
					onChange={setIncludeShared}
					label={t("dashboards.widgets.todoList.sharedLabel")}
				/>
			)}
			<Checkbox
				id="todo-list-subtasks"
				checked={showSubtasks}
				onChange={setShowSubtasks}
				label={t("dashboards.widgets.todoList.subtasksLabel")}
			/>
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
			<Checkbox
				id="todo-list-group"
				checked={sort === "due" && groupByDue}
				onChange={setGroupByDue}
				disabled={sort !== "due"}
				label={t("dashboards.widgets.todoList.groupLabel")}
				hint={t("dashboards.widgets.todoList.groupHint")}
			/>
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

/** A checkbox with its label and an optional hint below it. */
function Checkbox({
	id,
	checked,
	onChange,
	label,
	hint,
	disabled,
}: {
	id: string;
	checked: boolean;
	onChange: (checked: boolean) => void;
	label: string;
	hint?: string;
	disabled?: boolean;
}) {
	return (
		<div className="flex items-start gap-3">
			<input
				id={id}
				type="checkbox"
				checked={checked}
				disabled={disabled}
				onChange={(e) => onChange(e.target.checked)}
				aria-describedby={hint ? `${id}-hint` : undefined}
				className="mt-1 size-4 accent-ink disabled:opacity-50"
			/>
			<div>
				<label
					htmlFor={id}
					className={`text-sm font-medium ${disabled ? "text-muted" : ""}`}
				>
					{label}
				</label>
				{hint && (
					<p id={`${id}-hint`} className="text-sm text-muted">
						{hint}
					</p>
				)}
			</div>
		</div>
	);
}

export const todoListKind: WidgetKind = {
	kind: "todo_list",
	icon: ListTodo,
	group: "todos",
	labelKey: "dashboards.widgets.todoList.name",
	descriptionKey: "dashboards.widgets.todoList.description",
	defaultConfig: (): DraftTodoListConfig => ({
		scope: "project",
		projectId: null,
		includeSubprojects: true,
		includeShared: true,
		showSubtasks: true,
		groupByDue: false,
		sort: "manual",
		count: 10,
		title: null,
		size: "M",
		showIfPublic: false,
	}),
	View,
	Settings,
};
