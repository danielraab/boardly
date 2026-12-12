import { Menu } from "@base-ui/react/menu";
import { useDraggable, useDroppable } from "@dnd-kit/core";
import {
	AlignLeft,
	ChevronRight,
	Ellipsis,
	FolderInput,
	GripVertical,
	ListPlus,
	PanelRightOpen,
	Trash2,
} from "lucide-react";
import type { KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { iconButton } from "#/components/buttonStyles";
import { menuItem, menuPopup } from "#/components/menuStyles";
import { maxTodoDepth } from "./api";
import { LineMark } from "./ProjectPanel";
import { DueText, RepeatsIcon, TodoCheckbox } from "./parts";
import type { TodoRow as Row } from "./tree";
import type { DropLine } from "./useTreeDrag";

/** Pixels per level of subtasks. */
export const todoIndent = 28;

export function TodoRow({
	row,
	open,
	onToggleOpen,
	onCheck,
	onOpen,
	onAddSubtask,
	onMove,
	onDelete,
	onRowKeyDown,
	fading,
	line,
	dimmed,
	picked,
	onHandleKeyDown,
	onHandleBlur,
	canEdit = true,
}: {
	/** Without it, the row only opens the todo: no handle, ticking or menu. */
	canEdit?: boolean;
	row: Row;
	open: boolean;
	onToggleOpen: () => void;
	onCheck: (done: boolean) => void;
	onOpen: () => void;
	onAddSubtask: () => void;
	onMove: () => void;
	onDelete: () => void;
	onRowKeyDown: (event: KeyboardEvent) => void;
	fading: boolean;
	line: DropLine | null;
	dimmed: boolean;
	picked: boolean;
	onHandleKeyDown: (event: KeyboardEvent) => void;
	onHandleBlur: () => void;
}) {
	const { t } = useTranslation();
	const { todo, depth } = row;
	const { setNodeRef: setDropRef } = useDroppable({ id: todo.id });
	const {
		setNodeRef: setDragRef,
		setActivatorNodeRef,
		attributes,
		listeners,
	} = useDraggable({ id: todo.id, disabled: !canEdit });
	const hasMeta = todo.due || todo.description || row.subtasks > 0;
	return (
		<li
			ref={(el) => {
				setDropRef(el);
				setDragRef(el);
			}}
			data-todo={todo.id}
			className={`group relative flex items-start gap-1 border-b border-line/70 py-1.5 pr-1 transition-opacity duration-700 motion-reduce:transition-none ${fading ? "opacity-0" : ""} ${dimmed ? "opacity-40" : ""} ${picked ? "rounded-md ring-2 ring-accent" : ""}`}
			style={{ paddingLeft: `${depth * todoIndent}px` }}
		>
			{canEdit ? (
				<button
					type="button"
					ref={setActivatorNodeRef}
					{...attributes}
					{...listeners}
					onKeyDown={onHandleKeyDown}
					onBlur={onHandleBlur}
					aria-roledescription={undefined}
					aria-label={t("todos.row.move", { title: todo.title })}
					className="mt-0.5 inline-flex h-6 w-4 shrink-0 cursor-grab touch-none items-center justify-center rounded text-muted opacity-100 focus-visible:opacity-100 group-hover:opacity-100 [@media(hover:hover)]:opacity-0"
				>
					<GripVertical className="size-3.5" aria-hidden />
				</button>
			) : (
				<span className="w-4 shrink-0" />
			)}
			<span className="mt-0.5 flex w-5 shrink-0 justify-center">
				{row.subtasks > 0 && (
					<button
						type="button"
						className="inline-flex size-6 items-center justify-center rounded text-muted hover:bg-surface hover:text-ink"
						aria-expanded={open}
						aria-label={t(open ? "todos.row.collapse" : "todos.row.expand", {
							title: todo.title,
						})}
						onClick={onToggleOpen}
					>
						<ChevronRight
							className={`size-3.5 transition-transform motion-reduce:transition-none ${open ? "rotate-90" : ""}`}
							aria-hidden
						/>
					</button>
				)}
			</span>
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
			<button
				type="button"
				data-row-open
				onClick={onOpen}
				onKeyDown={onRowKeyDown}
				className="min-w-0 flex-1 rounded-md px-1.5 text-left outline-offset-2"
			>
				<span
					className={`block text-sm leading-6 break-words ${todo.done ? "text-muted line-through decoration-muted/70" : ""}`}
				>
					{todo.title}
					{todo.recurring && <RepeatsIcon className="ml-1.5" />}
				</span>
				{hasMeta && (
					<span className="flex flex-wrap items-center gap-x-3 gap-y-0.5 pb-0.5 text-xs text-muted">
						{todo.due && <DueText due={todo.due} done={todo.done} />}
						{todo.description && (
							<span className="inline-flex items-center">
								<AlignLeft className="size-3.5" aria-hidden />
								<span className="sr-only">{t("todos.row.hasDescription")}</span>
							</span>
						)}
						{row.subtasks > 0 && (
							<span
								className="inline-flex items-center gap-1 tabular-nums"
								title={t("todos.row.subtasks", {
									done: row.doneSubtasks,
									count: row.subtasks,
								})}
							>
								<ListPlus className="size-3.5" aria-hidden />
								<span aria-hidden>
									{row.doneSubtasks}/{row.subtasks}
								</span>
								<span className="sr-only">
									{t("todos.row.subtasks", {
										done: row.doneSubtasks,
										count: row.subtasks,
									})}
								</span>
							</span>
						)}
					</span>
				)}
			</button>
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
								{depth < maxTodoDepth - 1 && (
									<Menu.Item className={menuItem} onClick={onAddSubtask}>
										<ListPlus className="size-4" aria-hidden />
										{t("todos.row.addSubtask")}
									</Menu.Item>
								)}
								<Menu.Item className={menuItem} onClick={onMove}>
									<FolderInput className="size-4" aria-hidden />
									{t("todos.row.moveTo")}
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
			<LineMark line={line} indent={todoIndent} offset={0} />
		</li>
	);
}
