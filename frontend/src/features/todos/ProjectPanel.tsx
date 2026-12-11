import { Dialog } from "@base-ui/react/dialog";
import { Menu } from "@base-ui/react/menu";
import { DndContext, useDraggable, useDroppable } from "@dnd-kit/core";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import {
	ChevronRight,
	Ellipsis,
	FolderPlus,
	GripVertical,
	ListTodo,
	Palette,
	Pencil,
	Plus,
	Trash2,
	X,
} from "lucide-react";
import { type KeyboardEvent, type ReactNode, useState } from "react";
import { useTranslation } from "react-i18next";
import { iconButton, secondaryButton } from "#/components/buttonStyles";
import { menuItem, menuPopup } from "#/components/menuStyles";
import { noteBackground } from "#/features/notes/colours";
import { useStoredIdSet } from "#/lib/useStoredIdSet";
import {
	deleteProject,
	maxProjectDepth,
	type TodoProject,
	todoProjectsQueryKey,
	updateProject,
} from "./api";
import {
	ConfirmDelete,
	ProjectDialog,
	type ProjectDialogTarget,
} from "./dialogs";
import {
	buildProjectTree,
	type DragRow,
	flattenProjects,
	type ProjectNode,
	subprojects,
	subtreeHeight,
} from "./tree";
import { type DropLine, useTreeDrag } from "./useTreeDrag";

const headerId = "projects:";
/** Pixels per level of the tree, for dragging sideways. */
const indent = 16;

/** A project's colour as a small dot, or an empty ring without one. */
export function ProjectDot({ project }: { project: TodoProject }) {
	return (
		<span
			aria-hidden
			className={`size-2.5 shrink-0 rounded-full ${project.color ? "ring-1 ring-ink/25" : "ring-1 ring-line"}`}
			style={{ background: noteBackground(project.color) }}
		/>
	);
}

/** The actions on a project: dialogs for editing, adding below and deleting. */
export function useProjectActions(projects: TodoProject[]) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const navigate = useNavigate();
	const [dialog, setDialog] = useState<ProjectDialogTarget | null>(null);
	const [deleting, setDeleting] = useState<TodoProject | null>(null);
	const subs = deleting ? subprojects(projects, deleting.id) : [];
	const todos = deleting
		? [deleting, ...subs].reduce((n, p) => n + p.todoCount, 0)
		: 0;
	const dialogs = (
		<>
			<ProjectDialog
				target={dialog}
				onClose={() => setDialog(null)}
				onCreated={(p) =>
					void navigate({
						to: "/todos/$projectId",
						params: { projectId: p.id },
					})
				}
			/>
			<ConfirmDelete
				open={deleting !== null}
				title={t("todos.deleteProject.title", { title: deleting?.title ?? "" })}
				onClose={() => setDeleting(null)}
				onConfirm={async () => {
					if (!deleting) return;
					await deleteProject(deleting.id);
					await queryClient.invalidateQueries({
						queryKey: todoProjectsQueryKey,
					});
					void navigate({ to: "/todos" });
				}}
			>
				{subs.length === 0 && todos === 0
					? t("todos.deleteProject.empty")
					: t("todos.deleteProject.text", {
							subprojects: t("todos.subprojectCount", { count: subs.length }),
							todos: t("todos.todoCount", { count: todos }),
						})}
			</ConfirmDelete>
		</>
	);
	return {
		dialogs,
		create: (parent: TodoProject | null) => setDialog({ parent }),
		edit: (project: TodoProject) => setDialog({ project }),
		remove: (project: TodoProject) => setDeleting(project),
	};
}

export type ProjectActions = ReturnType<typeof useProjectActions>;

/** The menu items of a project, for the side panel and the list's header. */
export function ProjectMenuItems({
	project,
	depth,
	actions,
}: {
	project: TodoProject;
	depth: number;
	actions: ProjectActions;
}) {
	const { t } = useTranslation();
	return (
		<>
			<Menu.Item className={menuItem} onClick={() => actions.edit(project)}>
				<Pencil className="size-4" aria-hidden />
				{t("todos.projects.rename")}
			</Menu.Item>
			<Menu.Item className={menuItem} onClick={() => actions.edit(project)}>
				<Palette className="size-4" aria-hidden />
				{t("todos.projects.colour")}
			</Menu.Item>
			{depth < maxProjectDepth - 1 && (
				<Menu.Item className={menuItem} onClick={() => actions.create(project)}>
					<FolderPlus className="size-4" aria-hidden />
					{t("todos.projects.addSub")}
				</Menu.Item>
			)}
			<Menu.Item className={menuItem} onClick={() => actions.remove(project)}>
				<Trash2 className="size-4" aria-hidden />
				{t("todos.projects.delete")}
			</Menu.Item>
		</>
	);
}

/**
 * The project side panel of /todos: the tree of the user's projects with
 * their open counts, to open, arrange and manage them. At phone width it is
 * a drawer that opens from a button.
 */
export function ProjectPanel({
	projects,
	currentId,
	actions,
}: {
	projects: TodoProject[];
	currentId: string | null;
	actions: ProjectActions;
}) {
	const { t } = useTranslation();
	const [drawerOpen, setDrawerOpen] = useState(false);
	return (
		<>
			<aside
				aria-label={t("todos.projects.heading")}
				className="hidden w-64 shrink-0 md:block"
			>
				<Panel projects={projects} currentId={currentId} actions={actions} />
			</aside>
			<Dialog.Root open={drawerOpen} onOpenChange={setDrawerOpen}>
				<Dialog.Trigger className={`${secondaryButton} self-start md:hidden`}>
					<ListTodo className="size-4" aria-hidden />
					{t("todos.projects.open")}
				</Dialog.Trigger>
				<Dialog.Portal>
					<Dialog.Backdrop className="fixed inset-0 z-40 bg-ink/30 md:hidden" />
					<Dialog.Popup className="fixed inset-y-0 left-0 z-40 w-[min(20rem,85vw)] overflow-auto border-r border-line bg-paper p-4 text-ink shadow-[0_8px_24px_-12px_var(--color-shadow)] md:hidden">
						<div className="mb-2 flex items-center justify-between">
							<Dialog.Title className="text-base font-semibold">
								{t("todos.projects.heading")}
							</Dialog.Title>
							<Dialog.Close
								className={iconButton}
								aria-label={t("todos.projects.close")}
							>
								<X className="size-4" aria-hidden />
							</Dialog.Close>
						</div>
						<Panel
							projects={projects}
							currentId={currentId}
							actions={actions}
							onChosen={() => setDrawerOpen(false)}
						/>
					</Dialog.Popup>
				</Dialog.Portal>
			</Dialog.Root>
		</>
	);
}

function Panel({
	projects,
	currentId,
	actions,
	onChosen,
}: {
	projects: TodoProject[];
	currentId: string | null;
	actions: ProjectActions;
	onChosen?: () => void;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const [collapsed, setCollapsed] = useStoredIdSet("boardly.todos.collapsed");
	const visible = flattenProjects(buildProjectTree(projects), collapsed);
	const byId = new Map(projects.map((p) => [p.id, p]));

	const move = useMutation({
		mutationFn: (v: {
			id: string;
			parentId: string | null;
			position: number;
		}) => updateProject(v.id, { parentId: v.parentId, position: v.position }),
		onSettled: () =>
			queryClient.invalidateQueries({ queryKey: todoProjectsQueryKey }),
	});

	const rows: DragRow[] = [
		{ kind: "header", id: headerId, group: "" },
		...visible.map(({ project, depth, children }) => ({
			kind: "item" as const,
			id: project.id,
			depth,
			parentId: project.parentId,
			position: project.position,
			group: "",
			collapsed: children.length > 0 && collapsed.has(project.id),
		})),
	];
	const title = (id: string) => byId.get(id)?.title ?? "";
	const drag = useTreeDrag({
		rows,
		levels: maxProjectDepth,
		heightOf: (id) => subtreeHeight(projects, id),
		indent,
		onDrop: (id, target) =>
			move.mutate({ id, parentId: target.parentId, position: target.position }),
		text: {
			name: title,
			pickedUp: (name) => t("todos.dnd.pickedUp", { name }),
			place: (line) =>
				line.afterId === headerId
					? t("todos.dnd.first", { level: line.depth + 1 })
					: t("todos.dnd.after", {
							name: title(line.afterId),
							level: line.depth + 1,
						}),
			blocked: t("todos.dnd.projectBlocked"),
			dropped: (name) => t("todos.dnd.dropped", { name }),
			cancelled: (name) => t("todos.dnd.cancelled", { name }),
		},
	});

	return (
		<nav aria-label={t("todos.projects.heading")} className="space-y-1">
			<div className="flex items-center justify-between pr-1">
				<h2 className="hidden px-2 text-xs font-medium tracking-wide text-muted uppercase md:block">
					{t("todos.projects.heading")}
				</h2>
				<button
					type="button"
					className={iconButton}
					aria-label={t("todos.projects.new")}
					title={t("todos.projects.new")}
					onClick={() => actions.create(null)}
				>
					<Plus className="size-4" aria-hidden />
				</button>
			</div>
			<DndContext
				{...drag.context}
				accessibility={{
					...drag.context.accessibility,
					screenReaderInstructions: { draggable: t("todos.dnd.instructions") },
				}}
			>
				<ul className="relative space-y-0.5">
					<Edge id={headerId} line={drag.line} />
					{visible.map((node) => (
						<ProjectRow
							key={node.project.id}
							node={node}
							current={node.project.id === currentId}
							open={!collapsed.has(node.project.id)}
							onToggle={() => {
								const next = new Set(collapsed);
								if (!next.delete(node.project.id)) next.add(node.project.id);
								setCollapsed(next);
							}}
							line={drag.line?.afterId === node.project.id ? drag.line : null}
							dimmed={drag.subtree.has(node.project.id)}
							picked={drag.picked === node.project.id}
							onHandleKeyDown={(e) => drag.onHandleKeyDown(e, node.project.id)}
							onHandleBlur={() => drag.onHandleBlur(node.project.id)}
							onChosen={onChosen}
							menu={
								<ProjectMenuItems
									project={node.project}
									depth={node.depth}
									actions={actions}
								/>
							}
						/>
					))}
				</ul>
			</DndContext>
			{move.isError && (
				<p role="alert" className="px-2 text-sm text-danger">
					{t("todos.errors.moveFailed")}
				</p>
			)}
			{projects.length === 0 && (
				<p className="px-2 py-1.5 text-sm text-muted">
					{t("todos.empty.none")}
				</p>
			)}
			<output aria-live="assertive" className="sr-only">
				{drag.announcement}
			</output>
		</nav>
	);
}

/** The drop line after a row, indented to its depth; red where blocked. */
export function LineMark({
	line,
	indent: step,
	offset = 0,
}: {
	line: DropLine | null;
	indent: number;
	offset?: number;
}) {
	if (!line) return null;
	return (
		<span
			aria-hidden
			data-testid={line.blocked ? "drop-blocked" : "drop-line"}
			className={`pointer-events-none absolute right-0 -bottom-px z-10 h-0.5 rounded-full ${line.blocked ? "bg-danger" : "bg-accent"}`}
			style={{ left: `${offset + line.depth * step}px` }}
		/>
	);
}

/** The droppable start of a list, so items can go first. */
function Edge({ id, line }: { id: string; line: DropLine | null }) {
	const { setNodeRef } = useDroppable({ id });
	return (
		<li ref={setNodeRef} aria-hidden className="relative h-1">
			<LineMark line={line?.afterId === id ? line : null} indent={indent} />
		</li>
	);
}

function ProjectRow({
	node,
	current,
	open,
	onToggle,
	line,
	dimmed,
	picked,
	onHandleKeyDown,
	onHandleBlur,
	onChosen,
	menu,
}: {
	node: ProjectNode;
	current: boolean;
	open: boolean;
	onToggle: () => void;
	line: DropLine | null;
	dimmed: boolean;
	picked: boolean;
	onHandleKeyDown: (event: KeyboardEvent) => void;
	onHandleBlur: () => void;
	onChosen?: () => void;
	menu: ReactNode;
}) {
	const { t } = useTranslation();
	const { project, depth, children } = node;
	const { setNodeRef: setDropRef } = useDroppable({ id: project.id });
	const {
		setNodeRef: setDragRef,
		setActivatorNodeRef,
		attributes,
		listeners,
	} = useDraggable({ id: project.id });
	return (
		<li
			ref={(el) => {
				setDropRef(el);
				setDragRef(el);
			}}
			className={`group relative flex items-center rounded-md ${dimmed ? "opacity-40" : ""} ${picked ? "ring-2 ring-accent" : ""}`}
			style={{ paddingLeft: `${depth * indent}px` }}
		>
			<button
				type="button"
				ref={setActivatorNodeRef}
				{...attributes}
				{...listeners}
				onKeyDown={onHandleKeyDown}
				onBlur={onHandleBlur}
				aria-label={t("todos.projects.move", { title: project.title })}
				aria-roledescription={undefined}
				className="inline-flex h-7 w-4 shrink-0 cursor-grab touch-none items-center justify-center rounded text-muted opacity-100 focus-visible:opacity-100 group-hover:opacity-100 md:opacity-0"
			>
				<GripVertical className="size-3.5" aria-hidden />
			</button>
			<span className="flex w-6 shrink-0 justify-center">
				{children.length > 0 && (
					<button
						type="button"
						className={iconButton}
						aria-expanded={open}
						aria-label={t(
							open ? "todos.projects.collapse" : "todos.projects.expand",
							{ title: project.title },
						)}
						onClick={onToggle}
					>
						<ChevronRight
							className={`size-4 transition-transform motion-reduce:transition-none ${open ? "rotate-90" : ""}`}
							aria-hidden
						/>
					</button>
				)}
			</span>
			<Link
				to="/todos/$projectId"
				params={{ projectId: project.id }}
				aria-current={current ? "page" : undefined}
				onClick={onChosen}
				className="flex min-w-0 flex-1 items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-surface aria-[current=page]:bg-surface aria-[current=page]:font-medium"
			>
				<ProjectDot project={project} />
				<span className="min-w-0 flex-1 truncate">{project.title}</span>
				{project.openCount > 0 && (
					<span className="text-xs text-muted tabular-nums">
						<span className="sr-only">, </span>
						{project.openCount}
						<span className="sr-only"> {t("todos.projects.open_count")}</span>
					</span>
				)}
			</Link>
			<Menu.Root>
				<Menu.Trigger
					className={`${iconButton} opacity-100 md:opacity-0 md:group-hover:opacity-100 md:focus-visible:opacity-100 data-[popup-open]:opacity-100`}
					aria-label={t("todos.projects.actions", { title: project.title })}
				>
					<Ellipsis className="size-4" aria-hidden />
				</Menu.Trigger>
				<Menu.Portal>
					<Menu.Positioner align="end" sideOffset={4} className="z-50">
						<Menu.Popup className={menuPopup}>{menu}</Menu.Popup>
					</Menu.Positioner>
				</Menu.Portal>
			</Menu.Root>
			<LineMark line={line} indent={indent} offset={0} />
		</li>
	);
}
