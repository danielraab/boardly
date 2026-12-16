import { Menu } from "@base-ui/react/menu";
import { Switch } from "@base-ui/react/switch";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import {
	AlignLeft,
	Ellipsis,
	FolderInput,
	ListPlus,
	ListTodo,
	PanelRightOpen,
	Plus,
} from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { iconButton, primaryButton } from "#/components/buttonStyles";
import { menuItem, menuPopup } from "#/components/menuStyles";
import { Toast, type ToastMessage } from "#/components/Toast";
import { meQueryKey, type TodoPrefs, useMe } from "#/features/auth/session";
import { ProjectTodoDialog } from "#/features/dashboards/todoParam";
import { ApiError } from "#/lib/api";
import { usePageTitle } from "#/lib/usePageTitle";
import {
	allProjectsOrder,
	type DueGroup,
	type FlatRow,
	flatTodos,
	groupByDue,
} from "./allTodos";
import {
	allTodosQueryKey,
	allTodosQueryOptions,
	canEditProject,
	createTodo,
	type ListedTodo,
	saveTodoPrefs,
	type Todo,
	type TodoPatch,
	type TodoProject,
	todoProjectsQueryKey,
	todoProjectsQueryOptions,
	todoQueryOptions,
	updateTodo,
} from "./api";
import { MoveDialog, type Place } from "./MoveDialog";
import { ProjectDot } from "./ProjectPanel";
import { completedVisibleMs } from "./ProjectView";
import { DueText, RepeatsIcon, TodoCheckbox } from "./parts";
import { QuickAddForm } from "./QuickAdd";
import { addTargets, TargetProjectSelect } from "./TargetProjectSelect";
import { useActions } from "./TodosLayout";

const fadeMs = 700;

const chip =
	"inline-flex max-w-48 items-center gap-1.5 rounded-md border border-line bg-paper px-2 py-1 text-xs text-ink";

/**
 * /todos: the todos of every project the user can open, flat and grouped
 * into overdue, scheduled and without a date; or, without any project, an
 * invitation to create one.
 */
export function TodosHome({ openTodo }: { openTodo: string | null }) {
	const { t } = useTranslation();
	usePageTitle(t("todos.title"));
	const projects = useQuery(todoProjectsQueryOptions);
	const me = useMe();
	if (!projects.data || !me.data) return null;
	if (projects.data.length === 0) return <NoProjects />;
	return (
		<AllTodosView
			projects={projects.data}
			saved={me.data.todoPrefs}
			inboxId={me.data.inboxProjectId}
			openTodo={openTodo}
		/>
	);
}

function NoProjects() {
	const { t } = useTranslation();
	const actions = useActions();
	return (
		<div className="flex max-w-[52ch] flex-col items-start gap-4 rounded-lg border border-dashed border-line px-6 py-10 md:mt-6">
			<ListTodo className="size-6 text-muted" aria-hidden />
			<div>
				<h2 className="text-xl font-semibold tracking-tight">
					{t("todos.empty.firstTitle")}
				</h2>
				<p className="mt-2 text-muted">{t("todos.empty.firstText")}</p>
			</div>
			<button
				type="button"
				className={primaryButton}
				onClick={() => actions.create(null)}
			>
				<Plus className="size-4" aria-hidden />
				{t("todos.projects.new")}
			</button>
		</div>
	);
}

function AllTodosView({
	projects,
	saved,
	inboxId,
	openTodo,
}: {
	projects: TodoProject[];
	saved: TodoPrefs;
	inboxId: string | null;
	openTodo: string | null;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const navigate = useNavigate();
	const [prefs, setPrefs] = useState(saved);
	const [toast, setToast] = useState<ToastMessage | null>(null);
	const toastId = useRef(0);
	const say = (text: string, action?: ToastMessage["action"]) =>
		setToast({ id: ++toastId.current, text, action });

	const options = { shared: prefs.includeShared, done: prefs.showCompleted };
	const key = allTodosQueryOptions(options).queryKey;
	const data = useQuery(allTodosQueryOptions(options));
	const todos = data.data ?? [];

	const [shown, setShown] = useState<ReadonlySet<string>>(new Set());
	const [fading, setFading] = useState<ReadonlySet<string>>(new Set());
	const timers = useRef<ReturnType<typeof setTimeout>[]>([]);
	useEffect(() => () => timers.current.forEach(clearTimeout), []);
	const [moving, setMoving] = useState<Todo | null>(null);
	const [adding, setAdding] = useState(false);
	const inbox = addTargets(projects).some((p) => p.id === inboxId)
		? inboxId
		: null;
	const [target, setTarget] = useState<string | null>(inbox);

	const order = allProjectsOrder(projects);
	const rows = flatTodos(order, todos, {
		showSubtasks: prefs.showSubtasks,
	}).filter((r) => !r.todo.done || prefs.showCompleted || shown.has(r.todo.id));
	const groups = groupByDue(rows, (r) => r.todo);

	function changePrefs(change: Partial<TodoPrefs>) {
		setPrefs((p) => ({ ...p, ...change }));
		saveTodoPrefs(change)
			.then((user) => queryClient.setQueryData(meQueryKey, user))
			.catch(() => say(t("todos.all.prefsFailed")));
	}

	/** Puts the server's todos into the list, keeping their counts. */
	const merge = (changed: Todo[]) =>
		queryClient.setQueryData<ListedTodo[]>(key, (list) =>
			list?.map((item) => {
				const c = changed.find((x) => x.id === item.id);
				return c ? { ...item, ...c } : item;
			}),
		);

	const refresh = () =>
		Promise.all([
			queryClient.invalidateQueries({ queryKey: allTodosQueryKey }),
			queryClient.invalidateQueries({
				queryKey: todoProjectsQueryKey,
				exact: true,
			}),
		]);

	async function save(todo: Todo, patch: TodoPatch) {
		const current =
			queryClient
				.getQueryData<ListedTodo[]>(key)
				?.find((x) => x.id === todo.id) ?? todo;
		try {
			const result = await updateTodo(todo.id, current.version, patch);
			merge([result.todo, ...result.changed]);
			queryClient.setQueryData(todoQueryOptions(todo.id).queryKey, result.todo);
			void queryClient.invalidateQueries({
				queryKey: todoProjectsQueryKey,
				exact: true,
			});
			return result;
		} catch (error) {
			say(
				error instanceof ApiError && error.code === "version_conflict"
					? t("todos.errors.conflict")
					: t("todos.errors.saveFailed"),
			);
			await refresh();
			return null;
		}
	}

	async function check(todo: Todo, done: boolean) {
		const below = todos.filter((x) => isBelow(todos, x, todo.id));
		const ids = [todo.id, ...below.map((x) => x.id)];
		if (done && !prefs.showCompleted) {
			setShown((s) => new Set([...s, ...ids]));
			timers.current.push(
				setTimeout(
					() => setFading((s) => new Set([...s, ...ids])),
					completedVisibleMs - fadeMs,
				),
				setTimeout(() => {
					const drop = (s: ReadonlySet<string>) =>
						new Set([...s].filter((id) => !ids.includes(id)));
					setShown(drop);
					setFading(drop);
				}, completedVisibleMs),
			);
		}
		queryClient.setQueryData<ListedTodo[]>(key, (list) =>
			list?.map((x) =>
				x.id === todo.id || (done && ids.includes(x.id)) ? { ...x, done } : x,
			),
		);
		const result = await save(todo, { done });
		if (!result) {
			setShown((s) => new Set([...s].filter((id) => !ids.includes(id))));
			return;
		}
		if (!done) return;
		const alsoDone = result.changed.filter((c) => c.done);
		say(t("todos.completed", { title: todo.title }), {
			label: t("todos.undo"),
			onClick: () => {
				setToast(null);
				void (async () => {
					const reopened = await save(result.todo, { done: false });
					if (!reopened) return;
					for (const c of alsoDone) await save(c, { done: false });
					await refresh();
				})();
			},
		});
	}

	async function move(todo: Todo, place: Place) {
		await save(
			todo,
			place.projectId === todo.projectId
				? { sectionId: place.sectionId, parentId: null }
				: { projectId: place.projectId, sectionId: place.sectionId },
		);
		await refresh();
	}

	const open = (id: string) =>
		void navigate({ to: "/todos", search: { todo: id } });

	return (
		<div className="max-w-3xl">
			<header className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-line pb-4">
				<h2 className="min-w-0 flex-1 truncate text-2xl font-semibold tracking-tight">
					{t("todos.all.title")}
				</h2>
				<PrefSwitch
					checked={prefs.includeShared}
					onChange={(includeShared) => changePrefs({ includeShared })}
					label={t("todos.all.includeShared")}
				/>
				<PrefSwitch
					checked={prefs.showSubtasks}
					onChange={(showSubtasks) => changePrefs({ showSubtasks })}
					label={t("todos.all.showSubtasks")}
				/>
				<PrefSwitch
					checked={prefs.showCompleted}
					onChange={(showCompleted) => changePrefs({ showCompleted })}
					label={t("todos.showCompleted")}
				/>
			</header>

			<div className="mt-3">
				{adding ? (
					<QuickAddForm
						ready={target !== null}
						onClose={() => setAdding(false)}
						onAdd={async (fields) => {
							if (!target) return;
							await createTodo({ projectId: target, ...fields });
							await refresh();
						}}
						extra={
							<TargetProjectSelect
								projects={projects}
								value={target}
								onChange={setTarget}
								label={t("todos.all.project")}
								placeholder={t("todos.all.chooseProject")}
								className={chip}
							/>
						}
					/>
				) : addTargets(projects).length > 0 ? (
					<button
						type="button"
						onClick={() => setAdding(true)}
						className="group/add flex w-full items-center gap-2.5 rounded-md py-1.5 pl-5 text-sm text-muted hover:text-ink"
					>
						<span className="inline-flex size-[1.375rem] items-center justify-center rounded-full text-accent group-hover/add:bg-accent group-hover/add:text-paper">
							<Plus className="size-4" aria-hidden />
						</span>
						{t("todos.quickAdd.open")}
					</button>
				) : (
					<p className="py-1.5 pl-5 text-sm text-muted">
						{t("todos.all.needProject")}
					</p>
				)}
			</div>

			{data.isPending && (
				<p className="mt-6 text-sm text-muted">{t("shell.loading")}</p>
			)}
			{data.isError && (
				<p role="alert" className="mt-6 text-sm text-danger">
					{t("todos.errors.loadTodos")}
				</p>
			)}
			{data.isSuccess && groups.length === 0 && (
				<p className="mt-6 text-sm text-muted">{t("todos.all.empty")}</p>
			)}
			{groups.map((group) => (
				<GroupList
					key={group.group}
					group={group.group}
					rows={group.rows}
					fading={fading}
					onCheck={(todo, done) => void check(todo, done)}
					onOpen={open}
					onMove={setMoving}
				/>
			))}

			<MoveDialog
				todo={moving}
				onClose={() => setMoving(null)}
				onMove={(todo, place) => void move(todo, place)}
			/>
			{openTodo && (
				<OpenTodo
					todoId={openTodo}
					projects={projects}
					onClose={() => void refresh()}
				/>
			)}
			<Toast toast={toast} onClose={() => setToast(null)} duration={5000} />
		</div>
	);
}

/** Whether todo is below the todo with the ID ancestor. */
function isBelow(todos: Todo[], todo: Todo, ancestor: string): boolean {
	const byId = new Map(todos.map((x) => [x.id, x]));
	for (let p = todo.parentId; p; p = byId.get(p)?.parentId ?? null) {
		if (p === ancestor) return true;
	}
	return false;
}

/**
 * The dialog of the todo in the address, with the actions of its project.
 * Closing goes back to /todos; a todo that doesn't exist or isn't accessible
 * leaves the address.
 */
function OpenTodo({
	todoId,
	projects,
	onClose,
}: {
	todoId: string;
	projects: TodoProject[];
	onClose: () => void;
}) {
	const navigate = useNavigate();
	const todo = useQuery({ ...todoQueryOptions(todoId), retry: false });
	const project = projects.find((p) => p.id === todo.data?.projectId);
	const missing = todo.isError || (todo.isSuccess && !project);
	useEffect(() => {
		if (missing) void navigate({ to: "/todos", search: {}, replace: true });
	}, [missing, navigate]);
	if (!project) return null;
	return (
		<ProjectTodoDialog
			key={project.id}
			todoId={todoId}
			project={project}
			onOpen={(id) =>
				void navigate({ to: "/todos", search: { todo: id }, replace: true })
			}
			onClose={() => {
				void navigate({ to: "/todos", search: {} });
				onClose();
			}}
		/>
	);
}

function PrefSwitch({
	checked,
	onChange,
	label,
}: {
	checked: boolean;
	onChange: (checked: boolean) => void;
	label: string;
}) {
	return (
		// biome-ignore lint/a11y/noLabelWithoutControl: the switch renders its own input
		<label className="flex cursor-pointer items-center gap-2 text-sm text-muted">
			<Switch.Root
				checked={checked}
				onCheckedChange={onChange}
				className="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border border-line bg-surface transition-colors data-[checked]:border-ink data-[checked]:bg-ink motion-reduce:transition-none"
			>
				<Switch.Thumb className="block size-3.5 translate-x-0.5 rounded-full bg-muted transition-transform data-[checked]:translate-x-[1.125rem] data-[checked]:bg-paper motion-reduce:transition-none" />
			</Switch.Root>
			{label}
		</label>
	);
}

/** One group of the view: its heading and its rows. */
function GroupList({
	group,
	rows,
	fading,
	onCheck,
	onOpen,
	onMove,
}: {
	group: DueGroup;
	rows: FlatRow<ListedTodo>[];
	fading: ReadonlySet<string>;
	onCheck: (todo: Todo, done: boolean) => void;
	onOpen: (id: string) => void;
	onMove: (todo: Todo) => void;
}) {
	const { t } = useTranslation();
	const id = `todos-group-${group}`;
	return (
		<section aria-labelledby={id} className="mt-6">
			<h3
				id={id}
				className={`border-b border-line pb-1.5 text-sm font-semibold ${group === "overdue" ? "text-danger" : ""}`}
			>
				{t(`todos.groups.${group}`)}
				<span className="ml-2 font-normal text-muted tabular-nums">
					{rows.length}
				</span>
			</h3>
			<ul>
				{rows.map((row) => (
					<AllTodoRow
						key={row.todo.id}
						row={row}
						fading={fading.has(row.todo.id)}
						onCheck={(done) => onCheck(row.todo, done)}
						onOpen={() => onOpen(row.todo.id)}
						onMove={() => onMove(row.todo)}
					/>
				))}
			</ul>
		</section>
	);
}

/**
 * A row of the all-todos view: like a row of the list view, without
 * dragging, with its parents in front of the title and its project after it.
 */
function AllTodoRow({
	row,
	fading,
	onCheck,
	onOpen,
	onMove,
}: {
	row: FlatRow<ListedTodo>;
	fading: boolean;
	onCheck: (done: boolean) => void;
	onOpen: () => void;
	onMove: () => void;
}) {
	const { t } = useTranslation();
	const { todo, parents, project } = row;
	const canEdit = canEditProject(project);
	const subtasks = todo.subtaskCount;
	return (
		<li
			data-todo={todo.id}
			className={`group relative flex items-start gap-1 border-b border-line/70 py-1.5 pr-1 pl-5 transition-opacity duration-700 motion-reduce:transition-none ${fading ? "opacity-0" : ""}`}
		>
			<span className="mt-px">
				<TodoCheckbox
					checked={todo.done}
					priority={todo.priority}
					label={t("todos.row.checkbox", {
						title: todo.title,
						priority: t(`todos.priority.${todo.priority}`),
					})}
					onChange={onCheck}
					disabled={!canEdit || todo.recurring}
					title={
						!canEdit
							? t("todos.readOnly")
							: todo.recurring
								? t("todos.repeatsTooltip")
								: undefined
					}
				/>
			</span>
			<div className="min-w-0 flex-1">
				<button
					type="button"
					data-row-open
					onClick={onOpen}
					className="block w-full rounded-md px-1.5 text-left outline-offset-2"
				>
					<span
						className={`block text-sm leading-6 break-words ${todo.done ? "text-muted line-through decoration-muted/70" : ""}`}
					>
						{parents.length > 0 && (
							<span className="text-muted">
								{parents.map((p) => p.title).join(" › ")} ›{" "}
							</span>
						)}
						{todo.title}
						{todo.recurring && <RepeatsIcon className="ml-1.5" />}
					</span>
				</button>
				<span className="flex flex-wrap items-center gap-x-3 gap-y-0.5 px-1.5 pb-0.5 text-xs text-muted">
					{todo.due && <DueText due={todo.due} done={todo.done} />}
					{todo.description && (
						<span className="inline-flex items-center">
							<AlignLeft className="size-3.5" aria-hidden />
							<span className="sr-only">{t("todos.row.hasDescription")}</span>
						</span>
					)}
					{subtasks > 0 && (
						<span
							className="inline-flex items-center gap-1 tabular-nums"
							title={t("todos.row.subtasks", {
								done: todo.subtaskDoneCount,
								count: subtasks,
							})}
						>
							<ListPlus className="size-3.5" aria-hidden />
							<span aria-hidden>
								{todo.subtaskDoneCount}/{subtasks}
							</span>
							<span className="sr-only">
								{t("todos.row.subtasks", {
									done: todo.subtaskDoneCount,
									count: subtasks,
								})}
							</span>
						</span>
					)}
					<Link
						to="/todos/$projectId"
						params={{ projectId: project.id }}
						aria-label={t("todos.all.openProject", { title: project.title })}
						className="inline-flex min-w-0 items-center gap-1.5 rounded hover:text-ink"
					>
						<ProjectDot project={project} />
						<span className="truncate">{project.title}</span>
					</Link>
				</span>
			</div>
			{canEdit && (
				<Menu.Root>
					<Menu.Trigger
						className={`${iconButton} !size-7 opacity-100 focus-visible:opacity-100 group-hover:opacity-100 data-[popup-open]:opacity-100 [@media(hover:hover)]:opacity-0`}
						aria-label={t("todos.row.actions", { title: todo.title })}
					>
						<Ellipsis className="size-4" aria-hidden />
					</Menu.Trigger>
					<Menu.Portal>
						<Menu.Positioner align="end" sideOffset={4} className="z-50">
							<Menu.Popup className={menuPopup}>
								<Menu.Item className={menuItem} onClick={onOpen}>
									<PanelRightOpen className="size-4" aria-hidden />
									{t("todos.row.open")}
								</Menu.Item>
								<Menu.Item className={menuItem} onClick={onMove}>
									<FolderInput className="size-4" aria-hidden />
									{t("todos.row.moveTo")}
								</Menu.Item>
							</Menu.Popup>
						</Menu.Positioner>
					</Menu.Portal>
				</Menu.Root>
			)}
		</li>
	);
}
