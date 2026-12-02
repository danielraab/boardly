import { useDroppable } from "@dnd-kit/core";
import {
	rectSortingStrategy,
	SortableContext,
	useSortable,
} from "@dnd-kit/sortable";
import {
	ChevronDown,
	ChevronRight,
	CircleSlash,
	EyeOff,
	GripVertical,
	LayoutGrid,
	Plus,
	Settings2,
} from "lucide-react";
import {
	type CSSProperties,
	createContext,
	type ReactNode,
	useContext,
	useMemo,
} from "react";
import { useTranslation } from "react-i18next";
import { useStoredIdSet } from "#/lib/useStoredIdSet";
import {
	type ContentWidget,
	isSection,
	ownerName,
	type Section,
	type Widget,
} from "../api";
import { useOwnsWidget } from "../currentDashboard";
import { findKind, widgetKinds, widgetLabel } from "../widgets/registry";
import { containerId, useEditor } from "./editor";
import { maxDepth } from "./layoutTree";

/** One row unit and the gap between grid cells; S/M/L can change them later. */
const gridVars = {
	"--dashboard-row": "4rem",
	"--dashboard-gap": "1rem",
} as CSSProperties;

/** The sections the viewer collapsed, remembered in this browser. */
const collapsedKey = "boardly.collapsedSections";

const CollapsedContext = createContext<{
	ids: ReadonlySet<string>;
	toggle: (id: string) => void;
}>({ ids: new Set(), toggle: () => {} });

/**
 * The top level of a dashboard: a grid with `columns` columns. Each widget is
 * at most as wide as its parent, and a section lays out its children on a
 * grid with as many columns as it is wide.
 */
export function DashboardGrid({
	sections,
	columns,
}: {
	sections: Widget[];
	columns: number;
}) {
	const [ids, setIds] = useStoredIdSet(collapsedKey);
	const collapsed = useMemo(
		() => ({
			ids,
			toggle: (id: string) => {
				const next = new Set(ids);
				if (!next.delete(id)) next.add(id);
				setIds(next);
			},
		}),
		[ids, setIds],
	);
	return (
		<CollapsedContext.Provider value={collapsed}>
			<div style={gridVars}>
				<SectionList
					sections={sections}
					columns={columns}
					parentId={null}
					level={1}
				/>
			</div>
		</CollapsedContext.Provider>
	);
}

/** Content widgets can be added inside sections when any kind exists. */
const canAddWidgets = (parentId: string | null) =>
	parentId !== null && widgetKinds.length > 0;

function SectionList({
	sections,
	columns,
	parentId,
	level,
	fill = false,
}: {
	sections: Widget[];
	columns: number;
	parentId: string | null;
	level: number;
	fill?: boolean;
}) {
	const { t } = useTranslation();
	const editor = useEditor();
	const addSection = level <= maxDepth;
	const addWidget = canAddWidgets(parentId);
	const grid = (
		<Grid columns={columns} parentId={parentId} fill={fill}>
			{sections.map((widget) =>
				isSection(widget) ? (
					<SectionBlock
						key={widget.id}
						section={widget}
						parentColumns={columns}
						level={level}
					/>
				) : (
					<ContentBlock
						key={widget.id}
						widget={widget}
						parentColumns={columns}
						level={level}
					/>
				),
			)}
			{editor && (addSection || addWidget) && (
				<div
					className="col-span-full flex flex-wrap gap-2"
					data-parent={parentId ?? "root"}
				>
					{addSection && (
						<AddButton
							label={t("dashboards.editor.addSection")}
							onClick={() => editor.onAdd(parentId)}
						/>
					)}
					{addWidget && parentId !== null && (
						<AddButton
							label={t("dashboards.editor.addWidget")}
							onClick={() => editor.onAddWidget(parentId)}
						/>
					)}
				</div>
			)}
		</Grid>
	);
	if (!editor) return grid;
	return (
		<SortableContext
			id={containerId(parentId)}
			items={sections.map((s) => s.id)}
			strategy={rectSortingStrategy}
		>
			{grid}
		</SortableContext>
	);
}

function Grid({
	columns,
	parentId,
	fill,
	children,
}: {
	columns: number;
	parentId: string | null;
	fill: boolean;
	children: ReactNode;
}) {
	const editor = useEditor();
	const style: CSSProperties = {
		gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))`,
		gap: "var(--dashboard-gap)",
		// The first row takes the free height but never shrinks below its
		// content, so a child that is too tall makes the section scroll.
		...(fill && { flexGrow: 1, gridTemplateRows: "minmax(min-content, 1fr)" }),
	};
	if (!editor) {
		return (
			<div className="grid" style={style}>
				{children}
			</div>
		);
	}
	const target = editor.dropTarget;
	const highlight =
		target?.parentId === parentId
			? target.blocked
				? "dashboard-drop-blocked"
				: "dashboard-drop"
			: undefined;
	return (
		<DroppableGrid
			id={containerId(parentId)}
			style={style}
			highlight={highlight}
		>
			{children}
		</DroppableGrid>
	);
}

/** Outline classes of a grid that is the target of a drag from another grid. */
const highlights = {
	"dashboard-drop": "rounded-lg outline-2 outline-offset-4 outline-ink",
	"dashboard-drop-blocked":
		"rounded-lg outline-2 outline-offset-4 outline-red-700",
};

/** In edit mode every grid is a drop target, so empty sections accept drops. */
function DroppableGrid({
	id,
	style,
	highlight,
	children,
}: {
	id: string;
	style: CSSProperties;
	highlight?: keyof typeof highlights;
	children: ReactNode;
}) {
	const { setNodeRef } = useDroppable({ id });
	return (
		<div
			ref={setNodeRef}
			className={`grid ${highlight ? highlights[highlight] : ""}`}
			style={style}
			data-drop={highlight}
		>
			{children}
		</div>
	);
}

function SectionBlock(props: {
	section: Section;
	parentColumns: number;
	level: number;
}) {
	return useEditor() ? (
		<SortableSection {...props} />
	) : (
		<SectionFrame {...props} />
	);
}

function SortableSection(props: {
	section: Section;
	parentColumns: number;
	level: number;
}) {
	const editor = useEditor();
	const {
		setNodeRef,
		setActivatorNodeRef,
		listeners,
		transform,
		transition,
		isDragging,
	} = useSortable({ id: props.section.id });
	return (
		<SectionFrame
			{...props}
			frameRef={setNodeRef}
			dragStyle={{
				transform: transform
					? `translate3d(${transform.x}px, ${transform.y}px, 0)`
					: undefined,
				transition,
				opacity: isDragging ? 0.4 : undefined,
			}}
			handle={
				<DragHandle
					widget={props.section}
					picked={editor?.pickedId === props.section.id}
					activatorRef={(el) => {
						setActivatorNodeRef(el);
						editor?.registerHandle(props.section.id, el);
					}}
					listeners={listeners}
				/>
			}
		/>
	);
}

/**
 * A section's box: title, border, height and its children's grid. Outside
 * edit mode a titled section can be collapsed to its heading.
 */
function SectionFrame({
	section,
	parentColumns,
	level,
	frameRef,
	dragStyle,
	handle,
}: {
	section: Section;
	parentColumns: number;
	level: number;
	frameRef?: (el: HTMLElement | null) => void;
	dragStyle?: CSSProperties;
	handle?: ReactNode;
}) {
	const { t } = useTranslation();
	const editor = useEditor();
	const { ids, toggle } = useContext(CollapsedContext);
	const collapsible = !editor && !!section.title;
	const collapsed = collapsible && ids.has(section.id);
	const span = Math.min(section.width, parentColumns);
	const rows = section.height === "auto" || collapsed ? null : section.height;
	// A content widget that is the only child fills a fixed-height section.
	const fill =
		rows !== null &&
		section.children.length === 1 &&
		!isSection(section.children[0]);
	const Heading = `h${Math.min(level + 1, 6)}` as "h2";
	const title = section.title ?? t("dashboards.editor.untitled");

	const box = section.border
		? "rounded-xl border border-line bg-surface p-4"
		: editor
			? "rounded-xl p-2"
			: "";
	// In edit mode a borderless section gets a dashed outline so it stays
	// visible. A drop in front of the section colors the outline.
	const dropBefore = editor?.dropTarget?.overId === section.id;
	const dropColor = editor?.dropTarget?.blocked
		? "outline-red-700"
		: "outline-ink";
	const outline = !editor
		? ""
		: dropBefore
			? `outline-2 -outline-offset-2 ${dropColor} ${section.border ? "" : "outline-dashed"}`
			: section.border
				? ""
				: "outline-2 outline-dashed -outline-offset-2 outline-line";

	return (
		<section
			ref={frameRef}
			aria-label={section.title ?? undefined}
			data-testid={`section-${section.id}`}
			data-span={span}
			className={`flex min-w-0 flex-col gap-3 ${box} ${outline} ${rows ? "overflow-y-auto" : ""}`}
			style={{
				gridColumn: `span ${span} / span ${span}`,
				height: rows
					? `calc(${rows} * var(--dashboard-row) + ${rows - 1} * var(--dashboard-gap))`
					: undefined,
				...dragStyle,
			}}
		>
			{(section.title || editor) && (
				// A line under the title shows where the section's content starts
				// and how wide the section is, also without a border.
				<div
					data-section-heading={section.id}
					className={`flex min-w-0 items-center gap-2 ${section.title && !collapsed ? "border-b border-line pb-2" : ""}`}
				>
					{handle}
					{collapsible && (
						<button
							type="button"
							onClick={() => toggle(section.id)}
							aria-expanded={!collapsed}
							aria-label={t(
								collapsed
									? "dashboards.section.expand"
									: "dashboards.section.collapse",
								{ title },
							)}
							className="rounded-md p-1 text-muted hover:bg-paper hover:text-ink"
						>
							{collapsed ? (
								<ChevronRight className="size-4" aria-hidden />
							) : (
								<ChevronDown className="size-4" aria-hidden />
							)}
						</button>
					)}
					{section.title ? (
						<Heading className="min-w-0 flex-1 truncate font-semibold">
							{section.title}
						</Heading>
					) : (
						<span className="min-w-0 flex-1 truncate text-sm text-muted">
							{title}
						</span>
					)}
					{editor && (
						<button
							type="button"
							onClick={() => editor.onEdit(section.id)}
							aria-label={t("dashboards.editor.editSection", { title })}
							className="rounded-md p-1 text-muted hover:bg-paper hover:text-ink"
						>
							<Settings2 className="size-4" aria-hidden />
						</button>
					)}
				</div>
			)}
			{!collapsed &&
				(section.children.length > 0 ||
					(editor && (level < maxDepth || canAddWidgets(section.id)))) && (
					<SectionList
						sections={section.children}
						columns={span}
						parentId={section.id}
						level={level + 1}
						fill={fill}
					/>
				)}
		</section>
	);
}

function DragHandle({
	widget,
	picked,
	activatorRef,
	listeners,
}: {
	widget: Widget;
	picked: boolean;
	activatorRef: (el: HTMLButtonElement | null) => void;
	listeners: ReturnType<typeof useSortable>["listeners"];
}) {
	const { t } = useTranslation();
	const editor = useEditor();
	const title = widgetLabel(widget, t);
	return (
		<button
			type="button"
			ref={activatorRef}
			{...listeners}
			// The keyboard is handled by the editor, not by a dnd-kit sensor.
			onKeyDown={(event) => editor?.onHandleKeyDown(event, widget)}
			onBlur={(event) => editor?.onHandleBlur(event, widget)}
			aria-label={t("dashboards.editor.moveSection", { title })}
			aria-pressed={picked}
			className={`cursor-grab touch-none rounded-md p-1 text-muted hover:bg-paper hover:text-ink ${picked ? "bg-paper text-ink ring-2 ring-ink" : ""}`}
		>
			<GripVertical className="size-4" aria-hidden />
		</button>
	);
}

function AddButton({ label, onClick }: { label: string; onClick: () => void }) {
	return (
		<button
			type="button"
			onClick={onClick}
			className="inline-flex min-w-0 flex-1 items-center justify-center gap-2 rounded-xl border border-dashed border-line px-4 py-3 text-sm text-muted hover:border-ink hover:text-ink"
		>
			<Plus className="size-4 shrink-0" aria-hidden />
			<span className="truncate">{label}</span>
		</button>
	);
}

/** level is that of the sections beside the widget. */
function ContentBlock(props: {
	widget: ContentWidget;
	parentColumns: number;
	level: number;
}) {
	return useEditor() ? (
		<SortableContent {...props} />
	) : (
		<WidgetFrame {...props} />
	);
}

function SortableContent(props: {
	widget: ContentWidget;
	parentColumns: number;
	level: number;
}) {
	const editor = useEditor();
	const {
		setNodeRef,
		setActivatorNodeRef,
		listeners,
		transform,
		transition,
		isDragging,
	} = useSortable({ id: props.widget.id });
	return (
		<WidgetFrame
			{...props}
			frameRef={setNodeRef}
			dragStyle={{
				transform: transform
					? `translate3d(${transform.x}px, ${transform.y}px, 0)`
					: undefined,
				transition,
				opacity: isDragging ? 0.4 : undefined,
			}}
			handle={
				<DragHandle
					widget={props.widget}
					picked={editor?.pickedId === props.widget.id}
					activatorRef={(el) => {
						setActivatorNodeRef(el);
						editor?.registerHandle(props.widget.id, el);
					}}
					listeners={listeners}
				/>
			}
		/>
	);
}

/**
 * A content widget's cell: it fills its grid cell and scrolls horizontally
 * when its content is too wide. Vertically only its section scrolls. In edit
 * mode it gets a dashed outline and a bar with the drag handle and the edit
 * button.
 */
function WidgetFrame({
	widget,
	parentColumns,
	level,
	frameRef,
	dragStyle,
	handle,
}: {
	widget: ContentWidget;
	parentColumns: number;
	level: number;
	frameRef?: (el: HTMLElement | null) => void;
	dragStyle?: CSSProperties;
	handle?: ReactNode;
}) {
	const { t } = useTranslation();
	const editor = useEditor();
	const kind = findKind(widget.kind);
	const span = Math.min(widget.width, parentColumns);
	const label = widgetLabel(widget, t);
	const dropBefore = editor?.dropTarget?.overId === widget.id;
	const outline = !editor
		? ""
		: dropBefore
			? `rounded-xl p-2 outline-2 -outline-offset-2 outline-dashed ${editor.dropTarget?.blocked ? "outline-red-700" : "outline-ink"}`
			: "rounded-xl p-2 outline-2 outline-dashed -outline-offset-2 outline-line";
	const Icon = kind?.icon ?? LayoutGrid;
	const mine = useOwnsWidget(widget);
	// Someone else's widget shows its saved data in edit mode too, and can't
	// be used there: only its owner gets the live preview.
	const editingOther = editor !== null && !mine;

	return (
		<div
			ref={frameRef}
			data-testid={`widget-${widget.id}`}
			data-span={span}
			className={`flex min-w-0 flex-col gap-2 ${outline}`}
			style={{
				gridColumn: `span ${span} / span ${span}`,
				...dragStyle,
			}}
		>
			{editor && (
				<div className="flex min-w-0 items-center gap-2">
					{handle}
					<Icon className="size-4 shrink-0 text-muted" aria-hidden />
					<span className="min-w-0 flex-1 truncate text-sm text-muted">
						{label}
					</span>
					<button
						type="button"
						onClick={() => editor.onEdit(widget.id)}
						aria-label={t("dashboards.editor.editWidget", { title: label })}
						className="rounded-md p-1 text-muted hover:bg-paper hover:text-ink"
					>
						<Settings2 className="size-4" aria-hidden />
					</button>
				</div>
			)}
			<div
				className="min-w-0 flex-1 overflow-x-auto"
				inert={editingOther || undefined}
			>
				{widget.state === "hidden" || widget.state === "unavailable" ? (
					<WidgetPlaceholder widget={widget} />
				) : (
					kind && (
						<kind.View
							widget={widget}
							editing={editor !== null && mine}
							headingLevel={Math.min(level + 1, 6)}
						/>
					)
				)}
			</div>
		</div>
	);
}

/**
 * What stands in for a widget the viewer may not see: a placeholder naming
 * its owner, for people who can edit, or a widget whose owner lost access.
 */
function WidgetPlaceholder({ widget }: { widget: ContentWidget }) {
	const { t } = useTranslation();
	const name = ownerName(widget.owner);
	const hidden = widget.state === "hidden";
	const Icon = hidden ? EyeOff : CircleSlash;
	return (
		<div className="flex items-start gap-2 rounded-lg border border-dashed border-line px-3 py-3 text-sm text-muted">
			<Icon className="mt-0.5 size-4 shrink-0" aria-hidden />
			<p className="min-w-0">
				{hidden ? (
					t("dashboards.widgets.onlyVisibleTo", { name })
				) : (
					<>
						{t("dashboards.widgets.unavailable")}
						{name && (
							<span className="block">
								{t("dashboards.widgets.noAccess", { name })}
							</span>
						)}
					</>
				)}
			</p>
		</div>
	);
}
