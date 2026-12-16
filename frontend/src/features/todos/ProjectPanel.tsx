import { Dialog } from "@base-ui/react/dialog";
import { Menu } from "@base-ui/react/menu";
import { DndContext, useDraggable, useDroppable } from "@dnd-kit/core";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import {
	ChevronRight,
	Ellipsis,
	FolderPlus,
	GripVertical,
	Inbox,
	ListChecks,
	ListTodo,
	Palette,
	Pencil,
	Plus,
	Share2,
	Trash2,
	X,
} from "lucide-react";
import { type KeyboardEvent, type ReactNode, useState } from "react";
import { useTranslation } from "react-i18next";
import { iconButton, secondaryButton } from "#/components/buttonStyles";
import { menuItem, menuPopup } from "#/components/menuStyles";
import { meQueryKey, useMe } from "#/features/auth/session";
import { personName } from "#/features/notes/api";
import { noteBackground } from "#/features/notes/colours";
import { sharedWithMeQueryKey } from "#/features/sharing/api";
import { ShareDialog, type ShareTarget } from "#/features/sharing/ShareDialog";
import { ApiError } from "#/lib/api";
import { useStoredIdSet } from "#/lib/useStoredIdSet";
import {
	allTodosQueryOptions,
	canChangeProject,
	deleteProject,
	isOwnProject,
	maxProjectDepth,
	setInbox,
	type TodoPerson,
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

/**
 * A project's colour as a small dot, or an empty ring without one; the
 * user's inbox shows an inbox icon instead.
 */
export function ProjectDot({ project }: { project: TodoProject }) {
	const { t } = useTranslation();
	const me = useMe();
	if (me.data?.inboxProjectId === project.id) {
		return (
			<Inbox
				className="size-3.5 shrink-0 text-accent"
				role="img"
				aria-label={t("todos.inbox.label")}
			/>
		);
	}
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
	const [sharing, setSharing] = useState<ShareTarget | null>(null);
	const me = useMe();
	const inbox = useMutation({
		mutationFn: (projectId: string | null) => setInbox(projectId),
		onSuccess: (user) => queryClient.setQueryData(meQueryKey, user),
	});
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
					void queryClient.invalidateQueries({
						queryKey: sharedWithMeQueryKey,
					});
					void navigate({ to: "/todos" });
				}}
				errorText={(error) =>
					error instanceof ApiError && error.code === "project_in_use"
						? t("todos.deleteProject.inUse")
						: null
				}
			>
				{subs.length === 0 && todos === 0
					? t("todos.deleteProject.empty")
					: t("todos.deleteProject.text", {
							subprojects: t("todos.subprojectCount", { count: subs.length }),
							todos: t("todos.todoCount", { count: todos }),
						})}
			</ConfirmDelete>
			<ShareDialog target={sharing} onClose={() => setSharing(null)} />
		</>
	);
	return {
		dialogs,
		/** All projects: the user's own and the shared ones. */
		projects,
		create: (parent: TodoProject | null) => setDialog({ parent }),
		edit: (project: TodoProject) => setDialog({ project }),
		remove: (project: TodoProject) => setDeleting(project),
		share: (project: TodoProject) =>
			setSharing({ kind: "project", id: project.id, title: project.title }),
		/** The user's inbox project, or null. */
		inboxId: me.data?.inboxProjectId ?? null,
		/** Makes the project the inbox, or with null clears the inbox. */
		setInbox: (project: TodoProject | null) =>
			inbox.mutate(project?.id ?? null),
		inboxFailed: inbox.isError,
	};
}

export type ProjectActions = ReturnType<typeof useProjectActions>;

type MenuEntry = "rename" | "colour" | "addSub" | "inbox" | "share" | "delete";

/**
 * What the menu of a project offers the user: everything for their own
 * projects; for shared ones only what their level allows. Sharing stays with
 * the owner, and the project a share is on can't be renamed, recoloured or
 * deleted by others.
 */
export function projectMenuEntries(
	project: TodoProject,
	depth: number,
	projects: TodoProject[],
): MenuEntry[] {
	const own = isOwnProject(project);
	const change = canChangeProject(project, projects);
	const entries: MenuEntry[] = [];
	if (change) entries.push("rename", "colour");
	if ((own || project.level === "edit") && depth < maxProjectDepth - 1) {
		entries.push("addSub");
	}
	if (own) entries.push("inbox", "share");
	if (change) entries.push("delete");
	return entries;
}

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
	const entries = projectMenuEntries(project, depth, actions.projects);
	return (
		<>
			{entries.includes("rename") && (
				<Menu.Item className={menuItem} onClick={() => actions.edit(project)}>
					<Pencil className="size-4" aria-hidden />
					{t("todos.projects.rename")}
				</Menu.Item>
			)}
			{entries.includes("colour") && (
				<Menu.Item className={menuItem} onClick={() => actions.edit(project)}>
					<Palette className="size-4" aria-hidden />
					{t("todos.projects.colour")}
				</Menu.Item>
			)}
			{entries.includes("addSub") && (
				<Menu.Item className={menuItem} onClick={() => actions.create(project)}>
					<FolderPlus className="size-4" aria-hidden />
					{t("todos.projects.addSub")}
				</Menu.Item>
			)}
			{entries.includes("inbox") &&
				(actions.inboxId === project.id ? (
					<Menu.Item
						className={menuItem}
						onClick={() => actions.setInbox(null)}
					>
						<Inbox className="size-4" aria-hidden />
						{t("todos.inbox.remove")}
					</Menu.Item>
				) : (
					<Menu.Item
						className={menuItem}
						onClick={() => actions.setInbox(project)}
					>
						<Inbox className="size-4" aria-hidden />
						{t("todos.inbox.set")}
					</Menu.Item>
				))}
			{entries.includes("share") && (
				<Menu.Item className={menuItem} onClick={() => actions.share(project)}>
					<Share2 className="size-4" aria-hidden />
					{t("todos.projects.share")}
				</Menu.Item>
			)}
			{entries.includes("delete") && (
				<Menu.Item className={menuItem} onClick={() => actions.remove(project)}>
					<Trash2 className="size-4" aria-hidden />
					{t("todos.projects.delete")}
				</Menu.Item>
			)}
		</>
	);
}

/**
 * The owners of the projects shared with the user, by name, ignoring case,
 * then by slug.
 */
export function sharedProjectOwners(
	projects: TodoProject[],
	locale: string,
): TodoPerson[] {
	const byId = new Map<string, TodoPerson>();
	for (const p of projects) {
		if (!isOwnProject(p) && p.owner) byId.set(p.owner.id, p.owner);
	}
	const collator = new Intl.Collator(locale, { sensitivity: "base" });
	return [...byId.values()].sort(
		(a, b) =>
			collator.compare(personName(a), personName(b)) ||
			a.slug.localeCompare(b.slug),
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
	const { t, i18n } = useTranslation();
	const queryClient = useQueryClient();
	const [collapsed, setCollapsed] = useStoredIdSet("boardly.todos.collapsed");
	const own = projects.filter(isOwnProject);
	const visible = flattenProjects(buildProjectTree(own), collapsed);
	const byId = new Map(own.map((p) => [p.id, p]));
	const owners = sharedProjectOwners(projects, i18n.language);
	const toggle = (id: string) => {
		const next = new Set(collapsed);
		if (!next.delete(id)) next.add(id);
		setCollapsed(next);
	};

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
		heightOf: (id) => subtreeHeight(own, id),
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
			<AllTodosLink current={currentId === null} onChosen={onChosen} />
			<div className="flex items-center justify-between pt-3 pr-1">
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
							onToggle={() => toggle(node.project.id)}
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
			{actions.inboxFailed && (
				<p role="alert" className="px-2 text-sm text-danger">
					{t("todos.inbox.failed")}
				</p>
			)}
			{move.isError && (
				<p role="alert" className="px-2 text-sm text-danger">
					{t("todos.errors.moveFailed")}
				</p>
			)}
			{own.length === 0 && (
				<p className="px-2 py-1.5 text-sm text-muted">
					{t("todos.empty.none")}
				</p>
			)}
			{owners.length > 0 && (
				<section aria-labelledby="todos-shared-heading" className="pt-4">
					<h2
						id="todos-shared-heading"
						className="flex items-center gap-2 px-2 pb-1 text-sm font-medium text-muted"
					>
						<Share2 className="size-4 text-accent" aria-hidden />
						{t("todos.projects.sharedHeading")}
					</h2>
					<ul className="space-y-2">
						{owners.map((owner) => (
							<li key={owner.id}>
								<p className="flex items-center gap-2 px-2 py-1 text-sm">
									<span
										aria-hidden
										className="flex size-4 shrink-0 items-center justify-center rounded-full bg-accent/15 text-[0.625rem] font-semibold text-ink uppercase"
									>
										{[...personName(owner)][0]}
									</span>
									<span className="min-w-0 truncate">{personName(owner)}</span>
								</p>
								<ul className="space-y-0.5">
									{flattenProjects(
										buildProjectTree(
											projects.filter(
												(p) => !isOwnProject(p) && p.owner?.id === owner.id,
											),
										),
										collapsed,
									).map((node) => (
										<li
											key={node.project.id}
											className="group relative flex items-center rounded-md"
											style={{ paddingLeft: `${node.depth * indent}px` }}
										>
											<span className="w-4 shrink-0" />
											<RowBody
												node={node}
												current={node.project.id === currentId}
												open={!collapsed.has(node.project.id)}
												onToggle={() => toggle(node.project.id)}
												onChosen={onChosen}
												menu={
													projectMenuEntries(node.project, node.depth, projects)
														.length > 0 ? (
														<ProjectMenuItems
															project={node.project}
															depth={node.depth}
															actions={actions}
														/>
													) : null
												}
											/>
										</li>
									))}
								</ul>
							</li>
						))}
					</ul>
				</section>
			)}
			<output aria-live="assertive" className="sr-only">
				{drag.announcement}
			</output>
		</nav>
	);
}

/**
 * The entry of the all-todos view at the top of the panel, with the number of
 * open todos it lists under the user's switches.
 */
function AllTodosLink({
	current,
	onChosen,
}: {
	current: boolean;
	onChosen?: () => void;
}) {
	const { t } = useTranslation();
	const me = useMe();
	const prefs = me.data?.todoPrefs;
	const open = useQuery({
		...allTodosQueryOptions({
			shared: prefs?.includeShared ?? true,
			recent: false,
		}),
		enabled: prefs !== undefined,
	});
	const count = (open.data ?? []).filter(
		(todo) => !todo.done && ((prefs?.showSubtasks ?? true) || !todo.parentId),
	).length;
	return (
		<Link
			to="/todos"
			aria-current={current ? "page" : undefined}
			onClick={onChosen}
			className="ml-6 flex items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-surface aria-[current=page]:bg-surface aria-[current=page]:font-medium md:mr-7"
		>
			<ListChecks className="size-4 shrink-0 text-muted" aria-hidden />
			<span className="min-w-0 flex-1 truncate">{t("todos.all.title")}</span>
			{count > 0 && (
				<span className="text-xs text-muted tabular-nums">
					<span className="sr-only">, </span>
					{count}
					<span className="sr-only"> {t("todos.projects.open_count")}</span>
				</span>
			)}
		</Link>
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
	const { project, depth } = node;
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
			<RowBody
				node={node}
				current={current}
				open={open}
				onToggle={onToggle}
				onChosen={onChosen}
				menu={menu}
			/>
			<LineMark line={line} indent={indent} offset={0} />
		</li>
	);
}

/** A row's chevron, link and menu; a null menu leaves its space empty. */
function RowBody({
	node,
	current,
	open,
	onToggle,
	onChosen,
	menu,
}: {
	node: ProjectNode;
	current: boolean;
	open: boolean;
	onToggle: () => void;
	onChosen?: () => void;
	menu: ReactNode | null;
}) {
	const { t } = useTranslation();
	const { project, children } = node;
	return (
		<>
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
				{isOwnProject(project) && project.shared && (
					<Share2
						className="size-3.5 shrink-0 text-accent"
						aria-label={t("todos.projects.sharedMarker")}
						role="img"
					/>
				)}
				{project.openCount > 0 && (
					<span className="text-xs text-muted tabular-nums">
						<span className="sr-only">, </span>
						{project.openCount}
						<span className="sr-only"> {t("todos.projects.open_count")}</span>
					</span>
				)}
			</Link>
			{menu === null ? (
				<span className="w-7 shrink-0" />
			) : (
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
			)}
		</>
	);
}
