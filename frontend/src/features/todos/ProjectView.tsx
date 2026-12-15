import { Menu } from "@base-ui/react/menu";
import { Switch } from "@base-ui/react/switch";
import { DndContext, useDroppable } from "@dnd-kit/core";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import {
	ChevronRight,
	Columns3,
	Ellipsis,
	List,
	ListPlus,
	Pencil,
	Trash2,
} from "lucide-react";
import {
	type KeyboardEvent,
	type ReactNode,
	useEffect,
	useRef,
	useState,
} from "react";
import { useTranslation } from "react-i18next";
import { iconButton } from "#/components/buttonStyles";
import { menuItem, menuPopup } from "#/components/menuStyles";
import { NotFound } from "#/components/NotFound";
import { Toast, type ToastMessage } from "#/components/Toast";
import { personName } from "#/features/notes/api";
import { usePageTitle } from "#/lib/usePageTitle";
import { useStoredIdSet } from "#/lib/useStoredIdSet";
import {
	canEditProject,
	createSection,
	type Due,
	deleteSection,
	isOwnProject,
	maxTodoDepth,
	type Priority,
	projectTodosQueryKey,
	projectTodosQueryOptions,
	saveProjectPrefs,
	type Todo,
	type TodoPatch,
	type TodoProject,
	type TodoProjectPrefs,
	type TodoSection,
	type TodoView,
	todoProjectsQueryKey,
	todoProjectsQueryOptions,
	updateSection,
} from "./api";
import { Board } from "./Board";
import { ConfirmDelete, NameDialog } from "./dialogs";
import { MoveDialog, type Place } from "./MoveDialog";
import {
	ProjectDot,
	ProjectMenuItems,
	projectMenuEntries,
} from "./ProjectPanel";
import { AddTodo, QuickAddForm } from "./QuickAdd";
import { TodoDialog } from "./TodoDialog";
import { TodoRow, todoIndent } from "./TodoRow";
import { useActions } from "./TodosLayout";
import {
	type DragRow,
	groupTodos,
	indentTarget,
	outdentTarget,
	projectDepth,
	subtasksOf,
	subtreeHeight,
	type Target,
	type TodoGroup,
} from "./tree";
import {
	type SaveFailure,
	type TodoActions,
	useTodoActions,
} from "./useTodoActions";
import { type DropLine, endId, useTreeDrag } from "./useTreeDrag";

/** How long a todo completed with "Show completed" off stays in sight. */
export const completedVisibleMs = 2000;
const fadeMs = 700;

const sectionKey = (section: TodoSection | null) => section?.id ?? "";
const headerOf = (group: string) => `section:${group}`;

/** /todos/<projectId>: the project's list, or "not found". */
export function ProjectRoute({
	projectId,
	openTodo,
}: {
	projectId: string;
	openTodo: string | null;
}) {
	const projects = useQuery(todoProjectsQueryOptions);
	const project = projects.data?.find((p) => p.id === projectId);
	usePageTitle(project?.title);
	if (projects.isPending || projects.isError) return null;
	if (!project) return <NotFound />;
	return (
		<ProjectView
			key={project.id}
			project={project}
			depth={projectDepth(projects.data, project.id)}
			openTodo={openTodo}
		/>
	);
}

function ProjectView({
	project,
	depth,
	openTodo,
}: {
	project: TodoProject;
	depth: number;
	openTodo: string | null;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const navigate = useNavigate();
	const projectActions = useActions();
	const data = useQuery(projectTodosQueryOptions(project.id));
	const [toast, setToast] = useState<ToastMessage | null>(null);
	const toastId = useRef(0);
	const say = (text: string, action?: ToastMessage["action"]) =>
		setToast({ id: ++toastId.current, text, action });
	const lastFailure = useRef<SaveFailure | null>(null);
	const onFailure = (failure: SaveFailure) => {
		lastFailure.current = failure;
		say(
			failure === "conflict"
				? t("todos.errors.conflict")
				: t("todos.errors.saveFailed"),
		);
	};
	const actions = useTodoActions(project.id, onFailure);
	const canEdit = canEditProject(project);
	const hasMenu =
		projectMenuEntries(project, depth, projectActions.projects).length > 0;

	const [collapsedSections, setCollapsedSections] = useStoredIdSet(
		"boardly.todos.collapsedSections",
	);
	const [collapsedTodos, setCollapsedTodos] = useStoredIdSet(
		"boardly.todos.collapsedTodos",
	);
	const [shown, setShown] = useState<ReadonlySet<string>>(new Set());
	const [fading, setFading] = useState<ReadonlySet<string>>(new Set());
	const timers = useRef<ReturnType<typeof setTimeout>[]>([]);
	useEffect(() => () => timers.current.forEach(clearTimeout), []);

	const [addingUnder, setAddingUnder] = useState<string | null>(null);
	const [moving, setMoving] = useState<Todo | null>(null);
	const [deleting, setDeleting] = useState<Todo | null>(null);
	const [sectionDialog, setSectionDialog] = useState<{
		section: TodoSection | null;
	} | null>(null);
	const [deletingSection, setDeletingSection] = useState<TodoSection | null>(
		null,
	);

	const showCompleted = project.prefs.showCompleted;
	const updatePrefs = (prefs: Partial<TodoProjectPrefs>) =>
		queryClient.setQueryData<TodoProject[]>(todoProjectsQueryKey, (list) =>
			list?.map((p) =>
				p.id === project.id ? { ...p, prefs: { ...p.prefs, ...prefs } } : p,
			),
		);
	function setShowCompleted(value: boolean) {
		updatePrefs({ showCompleted: value });
		saveProjectPrefs(project.id, { showCompleted: value }).catch(() => {
			updatePrefs({ showCompleted: !value });
			say(t("todos.errors.saveFailed"));
		});
	}

	// The chosen view stays for the page's lifetime even when saving fails.
	const [view, setViewState] = useState<TodoView>(project.prefs.view ?? "list");
	function setView(value: TodoView) {
		if (value === view) return;
		setViewState(value);
		updatePrefs({ view: value });
		saveProjectPrefs(project.id, { view: value }).catch(() =>
			say(t("todos.errors.saveFailed")),
		);
	}

	async function moveCard(id: string, fields: TodoPatch) {
		lastFailure.current = null;
		const saved = await actions.patch(id, fields, { reload: true });
		if (!saved && lastFailure.current !== "conflict") {
			say(t("todos.board.moveFailed"));
		}
	}

	const toggle = (
		set: ReadonlySet<string>,
		save: (next: ReadonlySet<string>) => void,
		id: string,
	) => {
		const next = new Set(set);
		if (!next.delete(id)) next.add(id);
		save(next);
	};

	const todos = data.data?.todos ?? [];
	const sections = data.data?.sections ?? [];
	const groups = groupTodos(sections, todos, {
		showCompleted,
		shown,
		collapsed: collapsedTodos,
	});
	const visibleGroups = groups.map((g) =>
		g.section && collapsedSections.has(g.section.id) ? { ...g, rows: [] } : g,
	);
	const dragRows: DragRow[] = visibleGroups.flatMap((g) => {
		const group = sectionKey(g.section);
		return [
			{ kind: "header" as const, id: headerOf(group), group },
			...g.rows.map((r) => ({
				kind: "item" as const,
				id: r.todo.id,
				depth: r.depth,
				parentId: r.todo.parentId,
				position: r.todo.position,
				group,
				collapsed: r.subtasks > 0 && collapsedTodos.has(r.todo.id),
			})),
		];
	});
	const byId = new Map(todos.map((td) => [td.id, td]));
	const heightOf = (id: string) => subtreeHeight(todos, id);

	function move(id: string, target: Target) {
		void actions.patch(
			id,
			{
				sectionId: target.group || null,
				parentId: target.parentId,
				position: target.position,
			},
			{ reload: true },
		);
	}

	const drag = useTreeDrag({
		rows: dragRows,
		levels: maxTodoDepth,
		heightOf,
		indent: todoIndent,
		onDrop: move,
		text: {
			name: (id) => byId.get(id)?.title ?? "",
			pickedUp: (name) => t("todos.dnd.pickedUp", { name }),
			place: (line, rest) => {
				const after = rest.find((r) => r.id === line.afterId);
				if (!after || after.kind === "header") {
					const section = sections.find((s) => headerOf(s.id) === line.afterId);
					return t("todos.dnd.sectionStart", {
						section: section?.title ?? t("todos.noSection"),
					});
				}
				return t("todos.dnd.after", {
					name: byId.get(after.id)?.title ?? "",
					level: line.depth + 1,
				});
			},
			blocked: t("todos.dnd.todoBlocked"),
			dropped: (name) => t("todos.dnd.dropped", { name }),
			cancelled: (name) => t("todos.dnd.cancelled", { name }),
		},
	});

	function onRowKeyDown(event: KeyboardEvent, id: string) {
		if (event.key !== "Tab" || !canEdit) return;
		const target = event.shiftKey
			? outdentTarget(dragRows, id)
			: indentTarget(dragRows, id, maxTodoDepth, heightOf(id));
		if (!target) return;
		event.preventDefault();
		if (target.parentId) {
			const next = new Set(collapsedTodos);
			if (next.delete(target.parentId)) setCollapsedTodos(next);
		}
		void actions
			.patch(
				id,
				{
					sectionId: target.group || null,
					parentId: target.parentId,
					position: target.position,
				},
				{ reload: true },
			)
			.then(() => focusRow(id));
		requestAnimationFrame(() => focusRow(id));
	}

	async function check(todo: Todo, done: boolean) {
		const hide = done && !showCompleted;
		const ids = [todo.id, ...subtasksOf(todos, todo.id).map((s) => s.id)];
		if (hide) {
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
		const saved = await actions.patch(todo.id, { done });
		if (!saved) {
			setShown((s) => new Set([...s].filter((id) => !ids.includes(id))));
			return;
		}
		if (!done) return;
		const alsoDone = saved.changed.filter((c) => c.done).map((c) => c.id);
		say(t("todos.completed", { title: todo.title }), {
			label: t("todos.undo"),
			onClick: () => {
				setToast(null);
				void actions.patch(todo.id, { done: false }).then(() => {
					for (const id of alsoDone) void actions.patch(id, { done: false });
				});
			},
		});
	}

	const openTodoDialog = (id: string) =>
		void navigate({
			to: "/todos/$projectId",
			params: { projectId: project.id },
			search: { todo: id },
		});

	const addTo =
		(group: string, parentId: string | null = null) =>
		(fields: { title: string; due: Due | null; priority: Priority }) =>
			actions.create({ ...fields, sectionId: group || null, parentId });

	const empty = data.isSuccess && todos.length === 0 && sections.length === 0;

	return (
		<div className={view === "board" ? "" : "max-w-3xl"}>
			<header className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-line pb-4">
				<div className="flex min-w-0 flex-1 items-center gap-3">
					<ProjectDot project={project} />
					<div className="min-w-0">
						<h2 className="truncate text-2xl font-semibold tracking-tight">
							{project.title}
						</h2>
						{!isOwnProject(project) && project.owner && (
							<p className="truncate text-sm text-muted">
								{t("todos.sharedBy", { name: personName(project.owner) })}
							</p>
						)}
					</div>
					{hasMenu && (
						<Menu.Root>
							<Menu.Trigger
								className={iconButton}
								aria-label={t("todos.projects.actions", {
									title: project.title,
								})}
							>
								<Ellipsis className="size-4" aria-hidden />
							</Menu.Trigger>
							<Menu.Portal>
								<Menu.Positioner align="start" sideOffset={4} className="z-50">
									<Menu.Popup className={menuPopup}>
										<ProjectMenuItems
											project={project}
											depth={depth}
											actions={projectActions}
										/>
									</Menu.Popup>
								</Menu.Positioner>
							</Menu.Portal>
						</Menu.Root>
					)}
				</div>
				<ViewSwitch view={view} onChange={setView} />
				{/* biome-ignore lint/a11y/noLabelWithoutControl: the switch renders its own input */}
				<label className="flex cursor-pointer items-center gap-2 text-sm text-muted">
					<Switch.Root
						checked={showCompleted}
						onCheckedChange={setShowCompleted}
						className="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border border-line bg-surface transition-colors data-[checked]:border-ink data-[checked]:bg-ink motion-reduce:transition-none"
					>
						<Switch.Thumb className="block size-3.5 translate-x-0.5 rounded-full bg-muted transition-transform data-[checked]:translate-x-[1.125rem] data-[checked]:bg-paper motion-reduce:transition-none" />
					</Switch.Root>
					{t("todos.showCompleted")}
				</label>
			</header>

			{data.isPending && (
				<p className="mt-6 text-sm text-muted">{t("shell.loading")}</p>
			)}
			{data.isError && (
				<p role="alert" className="mt-6 text-sm text-danger">
					{t("todos.errors.loadTodos")}
				</p>
			)}
			{data.isSuccess && view === "board" && (
				<Board
					projectId={project.id}
					todos={todos}
					sections={sections}
					showCompleted={showCompleted}
					shown={shown}
					fading={fading}
					onCheck={(todo, done) => void check(todo, done)}
					onOpen={openTodoDialog}
					onAdd={(column) => addTo(column)}
					onMoveCard={(id, fields) => void moveCard(id, fields)}
					onRenameSection={(section) => setSectionDialog({ section })}
					onDeleteSection={setDeletingSection}
					canEdit={canEdit}
					actions={actions}
					say={(text) => say(text)}
				/>
			)}
			{data.isSuccess && view === "list" && (
				<DndContext
					{...drag.context}
					accessibility={{
						...drag.context.accessibility,
						screenReaderInstructions: {
							draggable: t("todos.dnd.instructions"),
						},
					}}
				>
					{empty && (
						<p className="mt-6 text-sm text-muted">
							{t("todos.empty.noTodos")}
						</p>
					)}
					{visibleGroups.map((group) => (
						<Group
							key={sectionKey(group.section)}
							group={group}
							open={!group.section || !collapsedSections.has(group.section.id)}
							onToggle={() =>
								group.section &&
								toggle(
									collapsedSections,
									setCollapsedSections,
									group.section.id,
								)
							}
							onRename={() => setSectionDialog({ section: group.section })}
							onDelete={() => setDeletingSection(group.section)}
							line={drag.line}
							onAdd={addTo(sectionKey(group.section))}
							canEdit={canEdit}
						>
							{group.rows.map((row) => (
								<RowWithForm
									key={row.todo.id}
									formDepth={formDepthAfter(group, row.todo.id, addingUnder)}
									onCloseAdding={() => setAddingUnder(null)}
									onAddSubtask={
										addingUnder
											? addTo(sectionKey(group.section), addingUnder)
											: undefined
									}
								>
									<TodoRow
										row={row}
										open={!collapsedTodos.has(row.todo.id)}
										onToggleOpen={() =>
											toggle(collapsedTodos, setCollapsedTodos, row.todo.id)
										}
										onCheck={(done) => void check(row.todo, done)}
										onOpen={() => openTodoDialog(row.todo.id)}
										onAddSubtask={() => {
											const next = new Set(collapsedTodos);
											if (next.delete(row.todo.id)) setCollapsedTodos(next);
											setAddingUnder(row.todo.id);
										}}
										onMove={() => setMoving(row.todo)}
										onDelete={() => {
											if (subtasksOf(todos, row.todo.id).length > 0) {
												setDeleting(row.todo);
											} else {
												actions
													.remove(row.todo.id)
													.catch(() => say(t("todos.errors.deleteFailed")));
											}
										}}
										onRowKeyDown={(e) => onRowKeyDown(e, row.todo.id)}
										fading={fading.has(row.todo.id)}
										line={drag.line?.afterId === row.todo.id ? drag.line : null}
										dimmed={drag.subtree.has(row.todo.id)}
										picked={drag.picked === row.todo.id}
										onHandleKeyDown={(e) =>
											drag.onHandleKeyDown(e, row.todo.id)
										}
										onHandleBlur={() => drag.onHandleBlur(row.todo.id)}
										canEdit={canEdit}
									/>
								</RowWithForm>
							))}
						</Group>
					))}
					{canEdit && (
						<button
							type="button"
							onClick={() => setSectionDialog({ section: null })}
							className="mt-6 flex w-full items-center gap-3 text-sm text-muted hover:text-ink"
						>
							<span className="h-px flex-1 bg-line" aria-hidden />
							<span className="inline-flex items-center gap-1.5">
								<ListPlus className="size-4" aria-hidden />
								{t("todos.sections.add")}
							</span>
							<span className="h-px flex-1 bg-line" aria-hidden />
						</button>
					)}
				</DndContext>
			)}
			<output aria-live="assertive" className="sr-only">
				{drag.announcement}
			</output>

			<NameDialog
				open={sectionDialog !== null}
				title={
					sectionDialog?.section
						? t("todos.sections.renameTitle")
						: t("todos.sections.addTitle")
				}
				label={t("todos.sections.name")}
				initial={sectionDialog?.section?.title ?? ""}
				submit={
					sectionDialog?.section ? t("todos.save") : t("todos.sections.create")
				}
				onClose={() => setSectionDialog(null)}
				onSubmit={async (title) => {
					const section = sectionDialog?.section;
					if (section) await updateSection(section.id, { title });
					else await createSection({ projectId: project.id, title });
					await queryClient.invalidateQueries({
						queryKey: projectTodosQueryKey(project.id),
					});
				}}
			/>
			<ConfirmDelete
				open={deletingSection !== null}
				title={t("todos.sections.deleteTitle", {
					title: deletingSection?.title ?? "",
				})}
				onClose={() => setDeletingSection(null)}
				onConfirm={async () => {
					if (!deletingSection) return;
					await deleteSection(deletingSection.id);
					await actions.refresh();
				}}
			>
				{deletingSection?.todoCount
					? t("todos.sections.deleteText", {
							todos: t("todos.todoCount", { count: deletingSection.todoCount }),
						})
					: t("todos.sections.deleteEmpty")}
			</ConfirmDelete>
			<DeleteTodo
				todo={deleting}
				subtasks={deleting ? subtasksOf(todos, deleting.id).length : 0}
				actions={actions}
				onClose={() => setDeleting(null)}
			/>
			<MoveDialog
				todo={moving}
				onClose={() => setMoving(null)}
				onMove={(todo, place) => void moveTo(actions, todo, place)}
			/>
			{openTodo && (
				<TodoDialog
					todoId={openTodo}
					project={project}
					canEdit={canEdit}
					actions={actions}
					onOpen={openTodoDialog}
					onClose={() =>
						void navigate({
							to: "/todos/$projectId",
							params: { projectId: project.id },
							search: {},
						})
					}
				/>
			)}
			<Toast toast={toast} onClose={() => setToast(null)} duration={5000} />
		</div>
	);
}

/** The choice between the list and the board. */
function ViewSwitch({
	view,
	onChange,
}: {
	view: TodoView;
	onChange: (view: TodoView) => void;
}) {
	const { t } = useTranslation();
	const options = [
		{ value: "list", label: t("todos.board.list"), icon: List },
		{ value: "board", label: t("todos.board.board"), icon: Columns3 },
	] as const;
	return (
		<fieldset className="inline-flex rounded-md border border-line bg-surface p-0.5">
			<legend className="sr-only">{t("todos.board.view")}</legend>
			{options.map(({ value, label, icon: Icon }) => (
				<button
					key={value}
					type="button"
					aria-pressed={view === value}
					onClick={() => onChange(value)}
					className="inline-flex items-center gap-1.5 rounded px-2.5 py-1 text-sm text-muted hover:text-ink aria-pressed:bg-ink aria-pressed:text-paper"
				>
					<Icon className="size-4" aria-hidden />
					{label}
				</button>
			))}
		</fieldset>
	);
}

/** Moves todo to place, at the top level of its end. */
export function moveTo(actions: TodoActions, todo: Todo, place: Place) {
	return actions.patch(
		todo.id,
		place.projectId === todo.projectId
			? { sectionId: place.sectionId, parentId: null }
			: { projectId: place.projectId, sectionId: place.sectionId },
		{ reload: true },
	);
}

function focusRow(id: string) {
	const button = document.querySelector<HTMLElement>(
		`[data-todo="${CSS.escape(id)}"] [data-row-open]`,
	);
	if (button && document.activeElement !== button) button.focus();
}

/**
 * The depth of the todo the "Add subtask" form is open for, when rowId is
 * the last row of its shown subtree in group; otherwise null.
 */
function formDepthAfter(
	group: TodoGroup,
	rowId: string,
	addingUnder: string | null,
): number | null {
	if (!addingUnder) return null;
	const i = group.rows.findIndex((r) => r.todo.id === addingUnder);
	if (i < 0) return null;
	let end = i;
	while (
		end + 1 < group.rows.length &&
		group.rows[end + 1].depth > group.rows[i].depth
	) {
		end++;
	}
	return group.rows[end].todo.id === rowId ? group.rows[i].depth : null;
}

/**
 * A row, and the "Add subtask" form after the row's subtree when it is
 * open. The form is rendered by the row at the end of the subtree.
 */
function RowWithForm({
	children,
	formDepth,
	onCloseAdding,
	onAddSubtask,
}: {
	children: ReactNode;
	formDepth: number | null;
	onCloseAdding: () => void;
	onAddSubtask?: (fields: {
		title: string;
		due: Due | null;
		priority: Priority;
	}) => Promise<unknown>;
}) {
	return (
		<>
			{children}
			{formDepth !== null && onAddSubtask && (
				<li className="list-none">
					<QuickAddForm
						onAdd={onAddSubtask}
						onClose={onCloseAdding}
						indent={(formDepth + 1) * todoIndent + 20}
					/>
				</li>
			)}
		</>
	);
}

function Group({
	group,
	open,
	onToggle,
	onRename,
	onDelete,
	line,
	onAdd,
	canEdit,
	children,
}: {
	canEdit: boolean;
	group: TodoGroup;
	open: boolean;
	onToggle: () => void;
	onRename: () => void;
	onDelete: () => void;
	line: DropLine | null;
	onAdd: (fields: {
		title: string;
		due: Due | null;
		priority: Priority;
	}) => Promise<unknown>;
	children: ReactNode;
}) {
	const { t } = useTranslation();
	const key = sectionKey(group.section);
	const { setNodeRef: setHeaderRef } = useDroppable({ id: headerOf(key) });
	const { setNodeRef: setEndRef } = useDroppable({ id: endId(key) });
	const headerLine = line?.afterId === headerOf(key) ? line : null;
	const section = group.section;
	const openCount = group.rows.filter((r) => !r.todo.done).length;
	return (
		<section
			aria-label={section?.title ?? t("todos.noSection")}
			className={section ? "mt-8" : "mt-2"}
		>
			{section ? (
				<div
					ref={setHeaderRef}
					className="group/section relative flex items-center gap-1 border-b border-ink/60 pb-1.5"
				>
					<button
						type="button"
						className="inline-flex size-6 items-center justify-center rounded text-muted hover:bg-surface hover:text-ink"
						aria-expanded={open}
						aria-label={t(
							open ? "todos.sections.collapse" : "todos.sections.expand",
							{
								title: section.title,
							},
						)}
						onClick={onToggle}
					>
						<ChevronRight
							className={`size-4 transition-transform motion-reduce:transition-none ${open ? "rotate-90" : ""}`}
							aria-hidden
						/>
					</button>
					<h3 className="min-w-0 truncate text-sm font-semibold">
						{section.title}
					</h3>
					<span className="flex-1 text-sm text-muted tabular-nums">
						{openCount > 0 && open ? openCount : ""}
					</span>
					{canEdit && (
						<Menu.Root>
							<Menu.Trigger
								className={`${iconButton} !size-7`}
								aria-label={t("todos.sections.actions", {
									title: section.title,
								})}
							>
								<Ellipsis className="size-4" aria-hidden />
							</Menu.Trigger>
							<Menu.Portal>
								<Menu.Positioner align="end" sideOffset={4} className="z-50">
									<Menu.Popup className={menuPopup}>
										<Menu.Item className={menuItem} onClick={onRename}>
											<Pencil className="size-4" aria-hidden />
											{t("todos.sections.rename")}
										</Menu.Item>
										<Menu.Item className={menuItem} onClick={onDelete}>
											<Trash2 className="size-4" aria-hidden />
											{t("todos.delete")}
										</Menu.Item>
									</Menu.Popup>
								</Menu.Positioner>
							</Menu.Portal>
						</Menu.Root>
					)}
					<LineAt line={headerLine} />
				</div>
			) : (
				<div ref={setHeaderRef} aria-hidden className="relative h-1">
					<LineAt line={headerLine} />
				</div>
			)}
			{open && (
				<>
					<ul>{children}</ul>
					<div ref={setEndRef}>{canEdit && <AddTodo onAdd={onAdd} />}</div>
				</>
			)}
		</section>
	);
}

function LineAt({ line }: { line: DropLine | null }) {
	if (!line) return null;
	return (
		<span
			aria-hidden
			data-testid={line.blocked ? "drop-blocked" : "drop-line"}
			className={`pointer-events-none absolute right-0 -bottom-px left-0 z-10 h-0.5 rounded-full ${line.blocked ? "bg-danger" : "bg-accent"}`}
		/>
	);
}

/** Deletes a todo, asking first when it has subtasks. */
function DeleteTodo({
	todo,
	subtasks,
	actions,
	onClose,
}: {
	todo: Todo | null;
	subtasks: number;
	actions: TodoActions;
	onClose: () => void;
}) {
	const { t } = useTranslation();
	return (
		<ConfirmDelete
			open={todo !== null}
			title={t("todos.deleteTodo.title", { title: todo?.title ?? "" })}
			onClose={onClose}
			onConfirm={() => (todo ? actions.remove(todo.id) : Promise.resolve())}
		>
			{t("todos.deleteTodo.text", {
				subtasks: t("todos.subtaskCount", { count: subtasks }),
			})}
		</ConfirmDelete>
	);
}
