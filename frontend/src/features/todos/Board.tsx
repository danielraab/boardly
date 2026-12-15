import { Menu } from "@base-ui/react/menu";
import {
	type Announcements,
	type CollisionDetection,
	closestCenter,
	DndContext,
	type DragEndEvent,
	type DragMoveEvent,
	DragOverlay,
	type DragStartEvent,
	MouseSensor,
	pointerWithin,
	TouchSensor,
	useDraggable,
	useDroppable,
	useSensor,
	useSensors,
} from "@dnd-kit/core";
import { useQueryClient } from "@tanstack/react-query";
import {
	AlignLeft,
	Ellipsis,
	GripVertical,
	ListChecks,
	Pencil,
	Plus,
	Trash2,
} from "lucide-react";
import {
	type FormEvent,
	Fragment,
	type KeyboardEvent,
	type ReactNode,
	useEffect,
	useRef,
	useState,
} from "react";
import { useTranslation } from "react-i18next";
import {
	iconButton,
	primaryButton,
	secondaryButton,
} from "#/components/buttonStyles";
import { menuItem, menuPopup } from "#/components/menuStyles";
import {
	createSection,
	type Due,
	type Priority,
	type ProjectTodos,
	projectTodosQueryKey,
	type Todo,
	type TodoPatch,
	type TodoSection,
	updateSection,
} from "./api";
import {
	type BoardCard,
	type BoardColumn,
	boardColumns,
	type CardTarget,
	currentTarget,
	moveSection,
	stepTarget,
	targetPosition,
} from "./board";
import { maxTitle } from "./dialogs";
import { DueText, RepeatsIcon, TodoCheckbox } from "./parts";
import { AddTodo } from "./QuickAdd";
import type { TodoActions } from "./useTodoActions";

type NewFields = { title: string; due: Due | null; priority: Priority };

/** How long a touch must rest on a card before it drags. */
const touchDelayMs = 250;

const cardDragId = (id: string) => id;
const cardDropId = (id: string) => `card:${id}`;
const columnDropId = (key: string) => `column:${key}`;
const laneDragId = (id: string) => `lane:${id}`;
const laneDropId = (id: string) => `lane-drop:${id}`;

type DragData =
	| { type: "card"; id: string; column: string }
	| { type: "column"; column: string }
	| { type: "lane"; id: string };

const dataOf = (x: { data: { current?: unknown } } | null | undefined) =>
	x?.data.current as DragData | undefined;

/** The pointer's place: where the drag started plus how far it went. */
function pointerOf(event: DragMoveEvent | DragEndEvent) {
	const e = event.activatorEvent;
	let start: { x: number; y: number } | null = null;
	if ("clientX" in e && typeof e.clientX === "number") {
		start = { x: e.clientX, y: (e as MouseEvent).clientY };
	} else if ("touches" in e) {
		const touch = (e as TouchEvent).touches[0];
		if (touch) start = { x: touch.clientX, y: touch.clientY };
	}
	if (!start) return null;
	return { x: start.x + event.delta.x, y: start.y + event.delta.y };
}

/**
 * Cards drop on cards and columns; columns on the section columns. The
 * droppable under the pointer wins, a card before its column; otherwise the
 * nearest one.
 */
const collision: CollisionDetection = (args) => {
	const type = dataOf(args.active)?.type;
	const droppableContainers = args.droppableContainers.filter((c) => {
		const t = dataOf(c)?.type;
		return type === "lane" ? t === "lane" : t === "card" || t === "column";
	});
	const within = pointerWithin({ ...args, droppableContainers });
	if (within.length > 0) {
		const card = within.find(
			(c) =>
				dataOf(droppableContainers.find((d) => d.id === c.id))?.type === "card",
		);
		return card ? [card] : within;
	}
	return closestCenter({ ...args, droppableContainers });
};

/**
 * The board view of a project: a column per section, cards for the
 * top-level todos, dragging of cards and section columns.
 */
export function Board({
	projectId,
	todos,
	sections,
	showCompleted,
	shown,
	fading,
	onCheck,
	onOpen,
	onAdd,
	onMoveCard,
	onRenameSection,
	onDeleteSection,
	actions,
	say,
	canEdit = true,
}: {
	/** Without it, the board only shows: no dragging, ticking, adding or menus. */
	canEdit?: boolean;
	projectId: string;
	todos: Todo[];
	sections: TodoSection[];
	showCompleted: boolean;
	shown: ReadonlySet<string>;
	fading: ReadonlySet<string>;
	onCheck: (todo: Todo, done: boolean) => void;
	onOpen: (id: string) => void;
	onAdd: (column: string) => (fields: NewFields) => Promise<unknown>;
	onMoveCard: (id: string, fields: TodoPatch) => void;
	onRenameSection: (section: TodoSection) => void;
	onDeleteSection: (section: TodoSection) => void;
	actions: TodoActions;
	say: (text: string) => void;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const columns = boardColumns(sections, todos, { showCompleted, shown });
	const ordered = columns.flatMap((c) => (c.section ? [c.section] : []));
	const byId = new Map(todos.map((td) => [td.id, td]));
	const columnTitle = (key: string) =>
		columns.find((c) => c.key === key)?.section?.title ??
		t("todos.board.noSection");

	// Pointer drags.
	const [active, setActive] = useState<DragData | null>(null);
	const [cardOver, setCardOver] = useState<CardTarget | null>(null);
	const [laneOver, setLaneOver] = useState<number | null>(null);
	// Keyboard drags.
	const [cardKey, setCardKey] = useState<{
		id: string;
		target: CardTarget;
	} | null>(null);
	const [laneKey, setLaneKey] = useState<{ id: string; index: number } | null>(
		null,
	);
	const [announcement, setAnnouncement] = useState("");

	const sensors = useSensors(
		useSensor(MouseSensor, { activationConstraint: { distance: 4 } }),
		useSensor(TouchSensor, {
			activationConstraint: { delay: touchDelayMs, tolerance: 8 },
		}),
	);

	const draggedCard =
		active?.type === "card" ? active.id : (cardKey?.id ?? null);
	const draggedLane =
		active?.type === "lane" ? active.id : (laneKey?.id ?? null);
	const cardTarget = active?.type === "card" ? cardOver : cardKey?.target;
	const laneTarget = active?.type === "lane" ? laneOver : laneKey?.index;
	const cardFrom = draggedCard ? currentTarget(columns, draggedCard) : null;
	const laneFrom = draggedLane
		? ordered.findIndex((s) => s.id === draggedLane)
		: -1;
	const shownCardTarget =
		cardTarget &&
		!(
			cardFrom &&
			cardFrom.column === cardTarget.column &&
			cardFrom.index === cardTarget.index
		)
			? cardTarget
			: null;
	const shownLaneTarget =
		laneTarget !== null && laneTarget !== undefined && laneTarget !== laneFrom
			? laneTarget
			: null;

	// Keep the keyboard drop place in sight.
	useEffect(() => {
		if (!cardKey && !laneKey) return;
		document
			.querySelector("[data-drop-indicator]")
			?.scrollIntoView?.({ block: "nearest", inline: "nearest" });
	}, [cardKey, laneKey]);

	function moveCard(id: string, target: CardTarget) {
		const from = currentTarget(columns, id);
		const todo = byId.get(id);
		if (!from || !todo) return;
		if (from.column === target.column && from.index === target.index) return;
		const position = targetPosition(todos, columns, id, target);
		onMoveCard(
			id,
			from.column === target.column
				? { position }
				: { sectionId: target.column || null, position },
		);
	}

	async function moveLane(id: string, index: number) {
		const from = ordered.findIndex((s) => s.id === id);
		if (from < 0 || from === index) return;
		const key = projectTodosQueryKey(projectId);
		void queryClient.cancelQueries({ queryKey: key });
		queryClient.setQueryData<ProjectTodos>(key, (data) =>
			data
				? { ...data, sections: moveSection(data.sections, id, index) }
				: data,
		);
		try {
			await updateSection(id, { position: index });
		} catch {
			say(t("todos.board.columnMoveFailed"));
		}
		await actions.refresh();
	}

	const cardText = (id: string, target: CardTarget) => {
		const count =
			(columns.find((c) => c.key === target.column)?.cards ?? []).filter(
				(c) => c.todo.id !== id,
			).length + 1;
		return t("todos.board.movedCard", {
			name: byId.get(id)?.title ?? "",
			column: columnTitle(target.column),
			position: target.index + 1,
			count,
		});
	};

	function onCardKeyDown(event: KeyboardEvent, id: string) {
		const name = byId.get(id)?.title ?? "";
		const stop = () => {
			event.preventDefault();
			event.stopPropagation();
		};
		if (cardKey?.id !== id) {
			if (event.key !== " " && event.key !== "Enter") return;
			stop();
			const from = currentTarget(columns, id);
			if (!from) return;
			setLaneKey(null);
			setCardKey({ id, target: from });
			setAnnouncement(t("todos.dnd.pickedUp", { name }));
			return;
		}
		switch (event.key) {
			case "ArrowUp":
			case "ArrowDown":
			case "ArrowLeft":
			case "ArrowRight": {
				stop();
				const next = stepTarget(columns, id, cardKey.target, event.key);
				if (!next) return;
				setCardKey({ id, target: next });
				setAnnouncement(cardText(id, next));
				return;
			}
			case " ":
			case "Enter":
				stop();
				setCardKey(null);
				moveCard(id, cardKey.target);
				setAnnouncement(t("todos.dnd.dropped", { name }));
				return;
			case "Escape":
				stop();
				setCardKey(null);
				setAnnouncement(t("todos.dnd.cancelled", { name }));
				return;
		}
	}

	function onLaneKeyDown(event: KeyboardEvent, section: TodoSection) {
		const name = section.title;
		const stop = () => {
			event.preventDefault();
			event.stopPropagation();
		};
		if (laneKey?.id !== section.id) {
			if (event.key !== " " && event.key !== "Enter") return;
			stop();
			setCardKey(null);
			setLaneKey({
				id: section.id,
				index: ordered.findIndex((s) => s.id === section.id),
			});
			setAnnouncement(t("todos.dnd.pickedUp", { name }));
			return;
		}
		switch (event.key) {
			case "ArrowLeft":
			case "ArrowRight": {
				stop();
				const index = laneKey.index + (event.key === "ArrowRight" ? 1 : -1);
				if (index < 0 || index >= ordered.length) return;
				setLaneKey({ id: section.id, index });
				setAnnouncement(
					t("todos.board.movedColumn", {
						name,
						position: index + 1,
						count: ordered.length,
					}),
				);
				return;
			}
			case "ArrowUp":
			case "ArrowDown":
				stop();
				return;
			case " ":
			case "Enter":
				stop();
				setLaneKey(null);
				void moveLane(section.id, laneKey.index);
				setAnnouncement(t("todos.dnd.dropped", { name }));
				return;
			case "Escape":
				stop();
				setLaneKey(null);
				setAnnouncement(t("todos.dnd.cancelled", { name }));
				return;
		}
	}

	function overTarget(event: DragMoveEvent | DragEndEvent) {
		const data = dataOf(event.active);
		const over = event.over;
		const overData = dataOf(over);
		const point = pointerOf(event);
		if (!data || !over || !overData) return null;
		if (data.type === "card") {
			if (overData.type === "card") {
				const column = columns.find((c) => c.key === overData.column);
				if (!column) return null;
				if (overData.id === data.id) return currentTarget(columns, data.id);
				const others = column.cards.filter((c) => c.todo.id !== data.id);
				const index = others.findIndex((c) => c.todo.id === overData.id);
				const after =
					point !== null && point.y > over.rect.top + over.rect.height / 2;
				return { column: column.key, index: index + (after ? 1 : 0) };
			}
			if (overData.type === "column") {
				const column = columns.find((c) => c.key === overData.column);
				if (!column) return null;
				return {
					column: column.key,
					index: column.cards.filter((c) => c.todo.id !== data.id).length,
				};
			}
			return null;
		}
		if (data.type === "lane" && overData.type === "lane") {
			const others = ordered.filter((s) => s.id !== data.id);
			if (overData.id === data.id) {
				return ordered.findIndex((s) => s.id === data.id);
			}
			const index = others.findIndex((s) => s.id === overData.id);
			const right =
				point !== null && point.x > over.rect.left + over.rect.width / 2;
			return index + (right ? 1 : 0);
		}
		return null;
	}

	const dragName = (data: DragData | undefined) =>
		data?.type === "card"
			? (byId.get(data.id)?.title ?? "")
			: data?.type === "lane"
				? (sections.find((s) => s.id === data.id)?.title ?? "")
				: "";
	const announcements: Announcements = {
		onDragStart: ({ active: a }) =>
			t("todos.dnd.pickedUp", { name: dragName(dataOf(a)) }),
		onDragOver: () => undefined,
		onDragEnd: ({ active: a }) =>
			t("todos.dnd.dropped", { name: dragName(dataOf(a)) }),
		onDragCancel: ({ active: a }) =>
			t("todos.dnd.cancelled", { name: dragName(dataOf(a)) }),
	};

	const reset = () => {
		setActive(null);
		setCardOver(null);
		setLaneOver(null);
	};

	const activeCard =
		active?.type === "card"
			? columns.flatMap((c) => c.cards).find((c) => c.todo.id === active.id)
			: undefined;
	const activeLane =
		active?.type === "lane"
			? sections.find((s) => s.id === active.id)
			: undefined;

	const sectionColumns = columns.filter((c) => c.section);
	const laneIndicator = (i: number) =>
		shownLaneTarget === i ? (
			<span
				data-drop-indicator
				data-testid="lane-drop"
				aria-hidden
				className="w-0.5 shrink-0 self-stretch rounded-full bg-accent"
			/>
		) : null;

	return (
		<>
			<DndContext
				sensors={sensors}
				collisionDetection={collision}
				accessibility={{
					announcements,
					screenReaderInstructions: {
						draggable: t("todos.board.instructions"),
					},
				}}
				onDragStart={(event: DragStartEvent) => {
					setCardKey(null);
					setLaneKey(null);
					setActive(dataOf(event.active) ?? null);
				}}
				onDragMove={(event: DragMoveEvent) => {
					const target = overTarget(event);
					if (target === null) return;
					if (typeof target === "number") {
						setLaneOver((prev) => (prev === target ? prev : target));
					} else {
						setCardOver((prev) =>
							prev?.column === target.column && prev.index === target.index
								? prev
								: target,
						);
					}
				}}
				onDragEnd={(event: DragEndEvent) => {
					const data = dataOf(event.active);
					const target = overTarget(event) ?? null;
					reset();
					if (!data || target === null) return;
					if (data.type === "card" && typeof target !== "number") {
						moveCard(data.id, target);
					} else if (data.type === "lane" && typeof target === "number") {
						void moveLane(data.id, target);
					}
				}}
				onDragCancel={reset}
			>
				<div
					data-board
					className="-mx-4 mt-4 flex snap-x snap-mandatory scroll-px-4 items-start gap-3 overflow-x-auto px-4 pb-6 md:mx-0 md:snap-none md:gap-4 md:px-0"
				>
					{columns.map((column) => {
						const i = column.section
							? sectionColumns.findIndex((c) => c.key === column.key)
							: -1;
						return (
							<Fragment key={column.key || "none"}>
								{i >= 0 && laneIndicator(i)}
								<Column
									column={column}
									draggedCard={draggedCard}
									target={
										shownCardTarget?.column === column.key
											? shownCardTarget.index
											: null
									}
									pickedCard={cardKey?.id ?? null}
									lanePicked={laneKey?.id === column.key}
									laneDragged={draggedLane === column.key}
									fading={fading}
									onCheck={onCheck}
									onOpen={onOpen}
									onAdd={onAdd(column.key)}
									canEdit={canEdit}
									onRename={() =>
										column.section && onRenameSection(column.section)
									}
									onDelete={() =>
										column.section && onDeleteSection(column.section)
									}
									onCardKeyDown={onCardKeyDown}
									onCardBlur={(id) => {
										if (cardKey?.id === id) setCardKey(null);
									}}
									onLaneKeyDown={(e) =>
										column.section && onLaneKeyDown(e, column.section)
									}
									onLaneBlur={() => {
										if (laneKey?.id === column.key) setLaneKey(null);
									}}
								/>
							</Fragment>
						);
					})}
					{laneIndicator(sectionColumns.length)}
					{canEdit && (
						<AddSectionColumn projectId={projectId} onAdded={actions.refresh} />
					)}
				</div>
				<DragOverlay dropAnimation={null}>
					{activeCard ? (
						<div className="w-[85vw] rotate-[1.5deg] cursor-grabbing md:w-72 motion-reduce:rotate-0">
							<CardFace card={activeCard} lifted />
						</div>
					) : activeLane ? (
						<div className="inline-flex rotate-[1.5deg] cursor-grabbing items-center gap-2 rounded-lg border border-line bg-surface px-3 py-2 text-sm font-semibold shadow-lg shadow-shadow motion-reduce:rotate-0">
							<GripVertical className="size-4 text-muted" aria-hidden />
							{activeLane.title}
						</div>
					) : null}
				</DragOverlay>
			</DndContext>
			<output aria-live="assertive" className="sr-only">
				{announcement}
			</output>
		</>
	);
}

const columnWidth = "w-[85vw] shrink-0 snap-start md:w-72";

function Column({
	column,
	draggedCard,
	target,
	pickedCard,
	lanePicked,
	laneDragged,
	fading,
	onCheck,
	onOpen,
	onAdd,
	onRename,
	onDelete,
	onCardKeyDown,
	onCardBlur,
	onLaneKeyDown,
	onLaneBlur,
	canEdit,
}: {
	canEdit: boolean;
	column: BoardColumn;
	draggedCard: string | null;
	/** The index among the other cards where the dragged card would go. */
	target: number | null;
	pickedCard: string | null;
	lanePicked: boolean;
	laneDragged: boolean;
	fading: ReadonlySet<string>;
	onCheck: (todo: Todo, done: boolean) => void;
	onOpen: (id: string) => void;
	onAdd: (fields: NewFields) => Promise<unknown>;
	onRename: () => void;
	onDelete: () => void;
	onCardKeyDown: (event: KeyboardEvent, id: string) => void;
	onCardBlur: (id: string) => void;
	onLaneKeyDown: (event: KeyboardEvent) => void;
	onLaneBlur: () => void;
}) {
	const { t } = useTranslation();
	const { section } = column;
	const title = section?.title ?? t("todos.board.noSection");
	const { setNodeRef: setColumnRef } = useDroppable({
		id: columnDropId(column.key),
		data: { type: "column", column: column.key } satisfies DragData,
	});
	const { setNodeRef: setLaneDropRef } = useDroppable({
		id: laneDropId(column.key),
		data: { type: "lane", id: column.key } satisfies DragData,
		disabled: !section,
	});
	const {
		setNodeRef: setLaneDragRef,
		setActivatorNodeRef,
		attributes,
		listeners,
	} = useDraggable({
		id: laneDragId(column.key),
		data: { type: "lane", id: column.key } satisfies DragData,
		disabled: !section || !canEdit,
	});
	const open = column.cards.filter((c) => !c.todo.done).length;

	let other = 0;
	const indicator = (
		<li
			data-drop-indicator
			data-testid="card-drop"
			aria-hidden
			className="h-0.5 rounded-full bg-accent"
		/>
	);

	return (
		<section
			ref={(el) => {
				setColumnRef(el);
				setLaneDropRef(el);
				setLaneDragRef(el);
			}}
			aria-label={title}
			data-column={column.key}
			className={`${columnWidth} flex flex-col rounded-lg transition-opacity motion-reduce:transition-none ${laneDragged ? "opacity-40" : ""} ${lanePicked ? "ring-2 ring-accent ring-offset-4 ring-offset-paper" : ""}`}
		>
			<div className="flex items-center gap-1 border-b border-ink/60 pb-1.5">
				{section && canEdit && (
					<button
						type="button"
						ref={setActivatorNodeRef}
						{...attributes}
						{...listeners}
						onKeyDown={onLaneKeyDown}
						onBlur={onLaneBlur}
						aria-roledescription={undefined}
						aria-describedby={undefined}
						aria-label={t("todos.board.moveColumn", { title })}
						className="-ml-1 inline-flex h-6 w-5 shrink-0 cursor-grab touch-none items-center justify-center rounded text-muted hover:text-ink"
					>
						<GripVertical className="size-3.5" aria-hidden />
					</button>
				)}
				<h3 className="min-w-0 truncate text-sm font-semibold">{title}</h3>
				<span className="flex-1 text-sm text-muted tabular-nums">
					<span aria-hidden>{open}</span>
					<span className="sr-only">
						{t("todos.board.openCount", { count: open })}
					</span>
				</span>
				{section && canEdit && (
					<Menu.Root>
						<Menu.Trigger
							className={`${iconButton} !size-7`}
							aria-label={t("todos.sections.actions", { title })}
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
			</div>
			<ul className="mt-2 flex min-h-2 flex-col gap-2">
				{column.cards.map((card) => {
					const isDragged = card.todo.id === draggedCard;
					const before = !isDragged && target === other ? indicator : null;
					if (!isDragged) other++;
					return (
						<Fragment key={card.todo.id}>
							{before}
							<Card
								card={card}
								column={column.key}
								dragged={isDragged}
								picked={pickedCard === card.todo.id}
								fading={fading.has(card.todo.id)}
								onCheck={(done) => onCheck(card.todo, done)}
								onOpen={() => onOpen(card.todo.id)}
								onHandleKeyDown={(e) => onCardKeyDown(e, card.todo.id)}
								onHandleBlur={() => onCardBlur(card.todo.id)}
								canEdit={canEdit}
							/>
						</Fragment>
					);
				})}
				{target !== null && target === other && indicator}
			</ul>
			{canEdit && (
				<div className="mt-1">
					<AddTodo onAdd={onAdd} />
				</div>
			)}
		</section>
	);
}

function Card({
	card,
	column,
	dragged,
	picked,
	fading,
	onCheck,
	onOpen,
	onHandleKeyDown,
	onHandleBlur,
	canEdit,
}: {
	canEdit: boolean;
	card: BoardCard;
	column: string;
	dragged: boolean;
	picked: boolean;
	fading: boolean;
	onCheck: (done: boolean) => void;
	onOpen: () => void;
	onHandleKeyDown: (event: KeyboardEvent) => void;
	onHandleBlur: () => void;
}) {
	const { t } = useTranslation();
	const { todo } = card;
	const data = { type: "card", id: todo.id, column } satisfies DragData;
	const { setNodeRef: setDropRef } = useDroppable({
		id: cardDropId(todo.id),
		data,
	});
	const {
		setNodeRef: setDragRef,
		setActivatorNodeRef,
		attributes,
		listeners,
	} = useDraggable({ id: cardDragId(todo.id), data, disabled: !canEdit });
	return (
		<li
			ref={(el) => {
				setDropRef(el);
				setDragRef(el);
			}}
			{...listeners}
			data-card={todo.id}
			className={`group list-none rounded-lg transition-opacity duration-700 motion-reduce:transition-none ${fading ? "opacity-0" : ""} ${dragged ? "opacity-40" : ""} ${picked ? "ring-2 ring-accent" : ""}`}
		>
			<CardFace
				card={card}
				onCheck={canEdit ? onCheck : undefined}
				readOnly={!canEdit}
				onOpen={onOpen}
				handle={
					canEdit && (
						<button
							type="button"
							ref={setActivatorNodeRef}
							{...attributes}
							onKeyDown={onHandleKeyDown}
							onBlur={onHandleBlur}
							aria-roledescription={undefined}
							aria-label={t("todos.row.move", { title: todo.title })}
							className="inline-flex h-6 w-4 shrink-0 cursor-grab touch-none items-center justify-center rounded text-muted opacity-100 focus-visible:opacity-100 group-hover:opacity-100 [@media(hover:hover)]:opacity-0"
						>
							<GripVertical className="size-3.5" aria-hidden />
						</button>
					)
				}
			/>
		</li>
	);
}

/** What a card shows; without handlers it is the picture under the pointer. */
function CardFace({
	card,
	onCheck,
	onOpen,
	handle,
	lifted = false,
	readOnly = false,
}: {
	card: BoardCard;
	/** The checkbox explains that the project can only be viewed. */
	readOnly?: boolean;
	onCheck?: (done: boolean) => void;
	onOpen?: () => void;
	handle?: ReactNode;
	lifted?: boolean;
}) {
	const { t } = useTranslation();
	const { todo, subtasks, doneSubtasks } = card;
	const hasMeta = todo.due || todo.description || subtasks > 0;
	const body = (
		<>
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
					{subtasks > 0 && (
						<span
							className="inline-flex items-center gap-1 tabular-nums"
							title={t("todos.row.subtasks", {
								done: doneSubtasks,
								count: subtasks,
							})}
						>
							<ListChecks className="size-3.5" aria-hidden />
							<span aria-hidden>
								{doneSubtasks}/{subtasks}
							</span>
							<span className="sr-only">
								{t("todos.row.subtasks", {
									done: doneSubtasks,
									count: subtasks,
								})}
							</span>
						</span>
					)}
				</span>
			)}
		</>
	);
	return (
		<div
			className={`flex items-start gap-1.5 rounded-lg border bg-surface py-2 pr-1.5 pl-2.5 ${lifted ? "border-ink/30 shadow-lg shadow-shadow" : "border-line hover:border-ink/30"}`}
		>
			<span className="mt-px">
				<TodoCheckbox
					checked={todo.done}
					priority={todo.priority}
					label={t("todos.row.checkbox", {
						title: todo.title,
						priority: t(`todos.priority.${todo.priority}`),
					})}
					onChange={onCheck ?? (() => undefined)}
					disabled={!onCheck || todo.recurring}
					title={
						readOnly
							? t("todos.readOnly")
							: todo.recurring
								? t("todos.repeatsTooltip")
								: undefined
					}
				/>
			</span>
			{onOpen ? (
				<button
					type="button"
					data-card-open
					onClick={onOpen}
					className="min-w-0 flex-1 rounded-md px-1 text-left outline-offset-2"
				>
					{body}
				</button>
			) : (
				<span className="min-w-0 flex-1 px-1">{body}</span>
			)}
			{handle}
		</div>
	);
}

/** The last column: opens a title field that adds a section at the end. */
function AddSectionColumn({
	projectId,
	onAdded,
}: {
	projectId: string;
	onAdded: () => Promise<unknown>;
}) {
	const { t } = useTranslation();
	const [open, setOpen] = useState(false);
	const [title, setTitle] = useState("");
	const [pending, setPending] = useState(false);
	const [failed, setFailed] = useState(false);
	const button = useRef<HTMLButtonElement>(null);
	const trimmed = title.trim();

	async function onSubmit(event: FormEvent) {
		event.preventDefault();
		if (!trimmed || pending) return;
		setPending(true);
		setFailed(false);
		try {
			await createSection({ projectId, title: trimmed });
			await onAdded();
			setTitle("");
		} catch {
			setFailed(true);
		} finally {
			setPending(false);
		}
	}

	const close = () => {
		setOpen(false);
		setTitle("");
		setFailed(false);
		requestAnimationFrame(() => button.current?.focus());
	};

	if (!open) {
		return (
			<button
				ref={button}
				type="button"
				onClick={() => setOpen(true)}
				className={`${columnWidth} flex items-center gap-2 rounded-lg border border-dashed border-line px-3 py-2.5 text-sm text-muted hover:border-ink/40 hover:text-ink`}
			>
				<Plus className="size-4" aria-hidden />
				{t("todos.sections.add")}
			</button>
		);
	}
	return (
		<form
			onSubmit={onSubmit}
			onKeyDown={(e) => {
				if (e.key === "Escape") {
					e.preventDefault();
					close();
				}
			}}
			className={`${columnWidth} rounded-lg border border-line bg-surface p-2 focus-within:border-ink/40`}
		>
			<input
				// biome-ignore lint/a11y/noAutofocus: the field opens on request
				autoFocus
				value={title}
				onChange={(e) => setTitle(e.target.value)}
				placeholder={t("todos.board.sectionName")}
				aria-label={t("todos.board.sectionName")}
				maxLength={maxTitle}
				className="w-full bg-transparent px-1 py-1 text-sm font-semibold outline-none placeholder:font-normal placeholder:text-muted"
			/>
			<div className="mt-2 flex justify-end gap-2">
				<button
					type="button"
					onClick={close}
					className={`${secondaryButton} !py-1 text-sm`}
				>
					{t("todos.cancel")}
				</button>
				<button
					type="submit"
					disabled={!trimmed || pending}
					className={`${primaryButton} !py-1 text-sm`}
				>
					{t("todos.sections.create")}
				</button>
			</div>
			{failed && (
				<p role="alert" className="mt-2 text-sm text-danger">
					{t("todos.board.addSectionFailed")}
				</p>
			)}
		</form>
	);
}
