import { AlignLeft } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { groupByDue } from "#/features/todos/allTodos";
import { DueText, RepeatsIcon, TodoCheckbox } from "#/features/todos/parts";
import { sizeStyles, type WidgetSize } from "../sizes";
import type { ListedTodo, TodoListData } from "./list";

/** The checkbox of each size, on the scale of the rows' text. */
const checkboxSizes: Record<WidgetSize, { box: string; check: string }> = {
	S: { box: "size-3.5", check: "size-2" },
	M: { box: "size-4", check: "size-2.5" },
	L: { box: "size-5", check: "size-3" },
};

/**
 * The rows of a todo list below its title, as a heading of headingLevel
 * when it has one, or that its project is gone. isDone tells which rows
 * were ticked off since the data was loaded. With onCheck, rows whose todo
 * can be completed have a working checkbox; with onOpen, each row is a button
 * that calls it with the todo.
 */
export function TodoListView({
	data,
	size,
	title = null,
	headingLevel = 2,
	isDone = () => false,
	onCheck,
	onOpen,
	message,
	grouped = false,
	footer,
}: {
	/** Grouped by due date: overdue, today, tomorrow, upcoming, no date. */
	grouped?: boolean;
	/** Below the rows, such as the owner's "Add todo". */
	footer?: ReactNode;
	data: TodoListData;
	size: WidgetSize;
	title?: string | null;
	headingLevel?: number;
	isDone?: (todo: ListedTodo) => boolean;
	onCheck?: (todo: ListedTodo, done: boolean) => void;
	onOpen?: (todo: ListedTodo) => void;
	message?: string | null;
}) {
	const { t } = useTranslation();
	const style = sizeStyles[size];
	const checkbox = checkboxSizes[size];

	let body: ReactNode;
	if ("missing" in data) {
		body = (
			<p className="text-muted">{t("dashboards.widgets.todoList.missing")}</p>
		);
	} else if (data.todos.length === 0) {
		body = (
			<p className="text-muted">{t("dashboards.widgets.todoList.empty")}</p>
		);
	} else {
		const list = (todos: ListedTodo[]) => (
			<ul>
				{todos.map((todo, i) => {
					const done = isDone(todo);
					const canCheck = Boolean(
						onCheck && todo.canComplete && !todo.recurring,
					);
					const content = (
						<>
							<span
								className={`break-words ${done ? "text-muted line-through decoration-muted/70" : ""}`}
							>
								{todo.parents && (
									<span className="text-muted">
										{todo.parents.join(" › ")} ›{" "}
									</span>
								)}
								{todo.title}
								{todo.recurring && <RepeatsIcon className="ml-1.5" />}
							</span>
							{todo.projectTitle && (
								<span className="truncate text-xs text-muted">
									{todo.projectTitle}
								</span>
							)}
							{todo.due && (
								<DueText due={todo.due} done={done} className="text-xs" />
							)}
							{todo.hasDescription && (
								<span className="inline-flex items-center self-center text-muted">
									<AlignLeft className="size-3.5" aria-hidden />
									<span className="sr-only">
										{t("todos.row.hasDescription")}
									</span>
								</span>
							)}
						</>
					);
					const meta =
						"flex min-w-0 flex-1 flex-wrap items-baseline gap-x-2 gap-y-0.5";
					return (
						<li
							// Rows have no ID for visitors; their order doesn't change.
							key={todo.id ?? i}
							className={`flex items-start gap-2 ${style.row}`}
							style={{ paddingLeft: `${todo.depth * style.indent}px` }}
						>
							<span className="flex h-[1lh] shrink-0 items-center">
								<TodoCheckbox
									checked={done}
									priority={todo.priority}
									label={t("todos.row.checkbox", {
										title: todo.title,
										priority: t(`todos.priority.${todo.priority}`),
									})}
									onChange={(next) => onCheck?.(todo, next)}
									disabled={!canCheck}
									title={
										onCheck && !todo.canComplete
											? t("todos.readOnly")
											: onCheck && todo.recurring
												? t("todos.repeatsTooltip")
												: undefined
									}
									boxClass={checkbox.box}
									checkClass={checkbox.check}
								/>
							</span>
							{onOpen && todo.id ? (
								<button
									type="button"
									onClick={() => onOpen(todo)}
									className={`${meta} rounded-sm text-left outline-offset-2 hover:text-accent`}
								>
									{content}
								</button>
							) : (
								<span className={meta}>{content}</span>
							)}
						</li>
					);
				})}
			</ul>
		);
		body = grouped
			? groupByDue(data.todos, (todo) => todo).map((group) => (
					<section key={group.group} className="mt-1 first:mt-0">
						<p
							className={`text-xs font-medium ${group.group === "overdue" ? "text-danger" : "text-muted"}`}
						>
							{t(`todos.groups.${group.group}`)}
						</p>
						{list(group.rows)}
					</section>
				))
			: list(data.todos);
	}

	const Heading = `h${headingLevel}` as "h2";
	return (
		<div className={style.text}>
			{title && <Heading className="truncate font-medium">{title}</Heading>}
			{body}
			{footer}
			{message && (
				<p role="alert" className="mt-2 text-sm text-red-700">
					{message}
				</p>
			)}
		</div>
	);
}
