import { Dialog } from "@base-ui/react/dialog";
import { Menu } from "@base-ui/react/menu";
import { useQuery } from "@tanstack/react-query";
import { ChevronRight, Ellipsis, Trash2, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { iconButton } from "#/components/buttonStyles";
import { dialogBackdrop } from "#/components/dialogStyles";
import { menuItem, menuPopup } from "#/components/menuStyles";
import { personName } from "#/features/notes/api";
import { emptyDoc, type NoteDoc } from "#/features/notes/document/types";
import { NoteEditor } from "#/features/notes/editor/NoteEditor";
import type { Replacement } from "#/features/notes/editor/ReplaceContentPlugin";
import {
	maxTodoDepth,
	projectTodosQueryOptions,
	type Todo,
	type TodoProject,
} from "./api";
import { toDescription } from "./description";
import { ConfirmDelete } from "./dialogs";
import { PlacePicker } from "./MoveDialog";
import { ProjectDot } from "./ProjectPanel";
import { moveTo } from "./ProjectView";
import { DuePicker, PriorityPicker, RepeatsIcon, TodoCheckbox } from "./parts";
import { AddTodo } from "./QuickAdd";
import { subtasksOf, todoDepth } from "./tree";
import type { TodoActions } from "./useTodoActions";

/** Title and description are saved this long after the last change. */
export const autosaveMs = 1000;

const property =
	"flex w-full items-center gap-2 rounded-md border border-transparent px-2 py-1.5 text-left text-sm hover:border-line hover:bg-paper";

/**
 * The dialog of a todo, open while the URL has ?todo=<id>. A todo that
 * doesn't exist or isn't in the project closes it.
 */
export function TodoDialog({
	todoId,
	project,
	canEdit = true,
	actions,
	onOpen,
	onClose,
}: {
	todoId: string;
	project: TodoProject;
	/** Without it, the dialog only shows the todo. */
	canEdit?: boolean;
	actions: TodoActions;
	onOpen: (id: string) => void;
	onClose: () => void;
}) {
	const data = useQuery(projectTodosQueryOptions(project.id));
	const todos = data.data?.todos ?? [];
	const todo = todos.find((t) => t.id === todoId);
	const missing = data.isSuccess && !todo;
	const close = useRef(onClose);
	close.current = onClose;
	useEffect(() => {
		if (missing) close.current();
	}, [missing]);
	// The editor's save on close, set by the form.
	const flush = useRef<() => void>(() => undefined);
	return (
		<Dialog.Root
			open={todo !== undefined}
			onOpenChange={(open) => {
				if (!open) {
					flush.current();
					onClose();
				}
			}}
		>
			<Dialog.Portal>
				<Dialog.Backdrop className={dialogBackdrop} />
				<Dialog.Popup className="fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-2rem)] w-[calc(100vw-2rem)] max-w-3xl -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-xl border border-line bg-surface text-ink shadow-[0_24px_48px_-24px_var(--color-shadow)]">
					{todo && (
						<TodoForm
							key={todo.id}
							todo={todo}
							todos={todos}
							project={project}
							canEdit={canEdit}
							actions={actions}
							onOpen={(id) => {
								flush.current();
								onOpen(id);
							}}
							flush={flush}
						/>
					)}
				</Dialog.Popup>
			</Dialog.Portal>
		</Dialog.Root>
	);
}

function TodoForm({
	todo,
	todos,
	project,
	canEdit,
	actions,
	onOpen,
	flush,
}: {
	todo: Todo;
	todos: Todo[];
	project: TodoProject;
	canEdit: boolean;
	actions: TodoActions;
	onOpen: (id: string) => void;
	flush: { current: () => void };
}) {
	const { t } = useTranslation();
	const parent = todo.parentId
		? todos.find((x) => x.id === todo.parentId)
		: undefined;
	const depth = todoDepth(todos, todo.id);
	const subtasks = todos
		.filter((x) => x.parentId === todo.id)
		.sort((a, b) => a.position - b.position);
	const below = subtasksOf(todos, todo.id).length;
	const [deleting, setDeleting] = useState(false);

	// Drafts of the title and description, saved after a pause.
	const [title, setTitle] = useState(todo.title);
	const [replacement, setReplacement] = useState<Replacement>();
	const pending = useRef<{ title?: string; description?: NoteDoc | null }>({});
	const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
	const saved = useRef({ title: todo.title, description: todo.description });

	function save() {
		clearTimeout(timer.current);
		const fields = pending.current;
		pending.current = {};
		if (Object.keys(fields).length === 0) return;
		void actions.patch(todo.id, fields).then((result) => {
			if (result) {
				saved.current = {
					title: result.todo.title,
					description: result.todo.description,
				};
			}
		});
	}
	flush.current = save;
	// Saves what is left when the dialog closes or shows another todo.
	// biome-ignore lint/correctness/useExhaustiveDependencies: runs on unmount
	useEffect(() => () => flush.current(), []);

	function schedule(fields: { title?: string; description?: NoteDoc | null }) {
		pending.current = { ...pending.current, ...fields };
		clearTimeout(timer.current);
		timer.current = setTimeout(save, autosaveMs);
	}

	// Changes made elsewhere, such as after a conflict, replace the drafts
	// unless a draft is waiting to be saved.
	// biome-ignore lint/correctness/useExhaustiveDependencies: runs per change of the todo
	useEffect(() => {
		if (pending.current.title === undefined && todo.title !== title) {
			setTitle(todo.title);
		}
		if (
			pending.current.description === undefined &&
			JSON.stringify(todo.description) !==
				JSON.stringify(saved.current.description)
		) {
			setReplacement({ doc: todo.description ?? emptyDoc() });
		}
		saved.current = { title: todo.title, description: todo.description };
	}, [todo.title, todo.description]);

	const titleError = title.trim() === "";
	const readOnly = canEdit ? undefined : t("todos.readOnly");

	return (
		<>
			<div className="flex items-center gap-2 border-b border-line px-4 py-2.5 text-sm text-muted">
				<nav
					aria-label={t("todos.dialog.path")}
					className="flex min-w-0 flex-1 items-center gap-1.5"
				>
					<ProjectDot project={project} />
					<span className="truncate">{project.title}</span>
					{parent && (
						<>
							<ChevronRight className="size-3.5 shrink-0" aria-hidden />
							<button
								type="button"
								className="truncate rounded underline-offset-2 hover:text-ink hover:underline"
								onClick={() => onOpen(parent.id)}
							>
								{parent.title}
							</button>
						</>
					)}
				</nav>
				{canEdit && (
					<Menu.Root>
						<Menu.Trigger
							className={iconButton}
							aria-label={t("todos.dialog.actions")}
						>
							<Ellipsis className="size-4" aria-hidden />
						</Menu.Trigger>
						<Menu.Portal>
							<Menu.Positioner align="end" sideOffset={4} className="z-50">
								<Menu.Popup className={menuPopup}>
									<Menu.Item
										className={menuItem}
										onClick={() =>
											below > 0
												? setDeleting(true)
												: void actions.remove(todo.id).catch(() => undefined)
										}
									>
										<Trash2 className="size-4" aria-hidden />
										{t("todos.delete")}
									</Menu.Item>
								</Menu.Popup>
							</Menu.Positioner>
						</Menu.Portal>
					</Menu.Root>
				)}
				<Dialog.Close className={iconButton} aria-label={t("common.close")}>
					<X className="size-4" aria-hidden />
				</Dialog.Close>
			</div>
			<div className="grid min-h-0 flex-1 overflow-y-auto md:grid-cols-[minmax(0,1fr)_14rem]">
				<div className="min-w-0 px-5 pt-4 pb-6">
					<div className="flex items-start gap-3">
						<span className="mt-1.5">
							<TodoCheckbox
								checked={todo.done}
								priority={todo.priority}
								label={t("todos.row.checkbox", {
									title: todo.title,
									priority: t(`todos.priority.${todo.priority}`),
								})}
								onChange={(done) => void actions.patch(todo.id, { done })}
								disabled={!canEdit || todo.recurring}
								title={
									readOnly ??
									(todo.recurring ? t("todos.repeatsTooltip") : undefined)
								}
							/>
						</span>
						<div className="min-w-0 flex-1">
							<Dialog.Title
								render={
									<textarea
										value={title}
										readOnly={!canEdit}
										rows={1}
										maxLength={500}
										aria-label={t("todos.dialog.title")}
										aria-invalid={titleError}
										onChange={(e) => {
											const value = e.target.value.replace(/\n/g, " ");
											setTitle(value);
											if (value.trim()) schedule({ title: value.trim() });
											else delete pending.current.title;
										}}
										onBlur={() => {
											if (titleError) setTitle(todo.title);
											else save();
										}}
										onKeyDown={(e) => {
											if (e.key === "Enter") {
												e.preventDefault();
												e.currentTarget.blur();
											}
										}}
										className={`field-sizing-content w-full resize-none bg-transparent text-xl leading-snug font-semibold outline-none ${todo.done ? "text-muted line-through" : ""}`}
									/>
								}
							/>
							{todo.createdBy && (
								<p className="text-sm text-muted">
									{t("todos.dialog.addedBy", {
										name: personName(todo.createdBy),
									})}
								</p>
							)}
						</div>
						{todo.recurring && <RepeatsIcon className="mt-2" />}
					</div>
					<div className="mt-4 rounded-lg border border-line bg-paper/40 px-3 pb-3 focus-within:border-ink/40">
						<NoteEditor
							variant="description"
							label={t("todos.dialog.description")}
							initial={todo.description ?? emptyDoc()}
							replacement={replacement}
							uploads={false}
							editable={canEdit}
							toolbar={canEdit}
							onChange={(doc) => {
								const description = toDescription(doc);
								if (
									JSON.stringify(description) ===
									JSON.stringify(saved.current.description)
								) {
									delete pending.current.description;
									return;
								}
								schedule({ description });
							}}
						/>
					</div>
					<section className="mt-6" aria-labelledby="todo-subtasks">
						<h3 id="todo-subtasks" className="text-sm font-semibold">
							{t("todos.dialog.subtasks")}
							{subtasks.length > 0 && (
								<span className="ml-2 font-normal text-muted tabular-nums">
									{subtasks.filter((s) => s.done).length}/{subtasks.length}
								</span>
							)}
						</h3>
						<ul className="mt-1">
							{subtasks.map((s) => (
								<li
									key={s.id}
									className="flex items-center gap-2 border-b border-line/70 py-1.5"
								>
									<TodoCheckbox
										checked={s.done}
										priority={s.priority}
										label={t("todos.row.checkbox", {
											title: s.title,
											priority: t(`todos.priority.${s.priority}`),
										})}
										onChange={(done) => void actions.patch(s.id, { done })}
										disabled={!canEdit || s.recurring}
										title={
											readOnly ??
											(s.recurring ? t("todos.repeatsTooltip") : undefined)
										}
									/>
									<button
										type="button"
										className={`min-w-0 flex-1 truncate rounded px-1 text-left text-sm ${s.done ? "text-muted line-through" : ""}`}
										onClick={() => onOpen(s.id)}
									>
										{s.title}
										{s.recurring && <RepeatsIcon className="ml-1.5" />}
									</button>
								</li>
							))}
						</ul>
						{canEdit && depth < maxTodoDepth - 1 && (
							<AddTodo
								label={t("todos.row.addSubtask")}
								onAdd={(fields) =>
									actions.create({
										...fields,
										sectionId: todo.sectionId,
										parentId: todo.id,
									})
								}
							/>
						)}
					</section>
				</div>
				<aside
					aria-label={t("todos.dialog.properties")}
					className="space-y-4 border-t border-line bg-paper/30 px-4 py-4 md:border-t-0 md:border-l"
				>
					<PlacePicker
						idPrefix="todo-place"
						fromProjectId={todo.projectId}
						disabled={!canEdit}
						value={{ projectId: todo.projectId, sectionId: todo.sectionId }}
						onChange={(place) => void moveTo(actions, todo, place)}
					/>
					<div>
						<p className="text-sm font-medium">{t("todos.due.label")}</p>
						<div className="mt-1 -mx-2">
							<DuePicker
								value={todo.due}
								onChange={(due) => void actions.patch(todo.id, { due })}
								triggerClassName={property}
								disabled={!canEdit}
							/>
						</div>
					</div>
					<div>
						<p className="text-sm font-medium">{t("todos.priority.label")}</p>
						<div className="mt-1 -mx-2">
							<PriorityPicker
								value={todo.priority}
								onChange={(priority) =>
									void actions.patch(todo.id, { priority })
								}
								triggerClassName={property}
								disabled={!canEdit}
							/>
						</div>
					</div>
				</aside>
			</div>
			<ConfirmDelete
				open={deleting}
				title={t("todos.deleteTodo.title", { title: todo.title })}
				onClose={() => setDeleting(false)}
				onConfirm={() => actions.remove(todo.id)}
			>
				{t("todos.deleteTodo.text", {
					subtasks: t("todos.subtaskCount", { count: below }),
				})}
			</ConfirmDelete>
		</>
	);
}
