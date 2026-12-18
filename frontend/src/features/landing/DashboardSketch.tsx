import { Check, ChevronDown, ChevronRight, Folder, Play } from "lucide-react";
import type { CSSProperties, ReactNode } from "react";
import { useTranslation } from "react-i18next";

// A stylised, decorative dashboard: favourites tree, links, a note, a todo
// list and a media widget. Only theme tokens are used, so it follows every theme.

const panel =
	"min-h-0 overflow-hidden rounded-lg border border-line bg-surface p-2 shadow-[0_6px_18px_-14px_var(--color-shadow)] sm:p-3 lg:p-5 motion-safe:animate-sketch-in";

/** Panels rise in one after another. */
function delay(step: number): CSSProperties {
	return { animationDelay: `${step * 90}ms` };
}

function Bar({ className = "" }: { className?: string }) {
	return (
		<span className={`block h-1.5 rounded-full sm:h-2 lg:h-2.5 ${className}`} />
	);
}

function Favicon({ colour }: { colour: string }) {
	return (
		<span
			className="size-2.5 shrink-0 rounded-[3px] sm:size-3.5 lg:size-5 lg:rounded"
			style={{ background: `var(--color-note-${colour})` }}
		/>
	);
}

function PanelTitle({ className }: { className: string }) {
	return <Bar className={`mb-2 bg-ink/70 sm:mb-3 lg:mb-5 ${className}`} />;
}

function TreeRow({
	depth = 0,
	children,
}: {
	depth?: number;
	children: ReactNode;
}) {
	return (
		<div
			className={`flex items-center gap-1.5 py-0.5 sm:py-1 lg:gap-2.5 lg:py-2 ${
				depth ? "pl-3 lg:pl-7" : ""
			}`}
		>
			{children}
		</div>
	);
}

function FavouritesPanel() {
	const folder = "size-3 shrink-0 text-muted sm:size-3.5 lg:size-5";
	return (
		<div className={`${panel} sm:col-span-4`} style={delay(0)}>
			<PanelTitle className="w-1/2" />
			<TreeRow>
				<ChevronDown className={folder} />
				<Folder className={folder} />
				<Bar className="w-16 bg-ink/45" />
			</TreeRow>
			<TreeRow depth={1}>
				<Favicon colour="blue" />
				<Bar className="w-20 bg-muted/40" />
			</TreeRow>
			<TreeRow depth={1}>
				<Favicon colour="green" />
				<Bar className="w-14 bg-muted/40" />
			</TreeRow>
			<TreeRow depth={1}>
				<Favicon colour="orange" />
				<Bar className="w-16 bg-muted/40" />
			</TreeRow>
			<TreeRow>
				<ChevronRight className={folder} />
				<Folder className={folder} />
				<Bar className="w-12 bg-ink/45" />
			</TreeRow>
			<TreeRow>
				<ChevronDown className={folder} />
				<Folder className={folder} />
				<Bar className="w-20 bg-ink/45" />
			</TreeRow>
			<TreeRow depth={1}>
				<Favicon colour="purple" />
				<Bar className="w-14 bg-muted/40" />
			</TreeRow>
			<TreeRow depth={1}>
				<Favicon colour="pink" />
				<Bar className="w-10 bg-muted/40" />
			</TreeRow>
			<TreeRow>
				<ChevronDown className={folder} />
				<Folder className={folder} />
				<Bar className="w-14 bg-ink/45" />
			</TreeRow>
			<TreeRow depth={1}>
				<Favicon colour="teal" />
				<Bar className="w-16 bg-muted/40" />
			</TreeRow>
			<TreeRow depth={1}>
				<Favicon colour="yellow" />
				<Bar className="w-12 bg-muted/40" />
			</TreeRow>
			<TreeRow>
				<ChevronRight className={folder} />
				<Folder className={folder} />
				<Bar className="w-16 bg-ink/45" />
			</TreeRow>
		</div>
	);
}

const linkTiles = [
	{ colour: "blue", width: "w-3/4", accent: false },
	{ colour: "red", width: "w-1/2", accent: true },
	{ colour: "teal", width: "w-2/3", accent: false },
	{ colour: "yellow", width: "w-1/2", accent: false },
	{ colour: "purple", width: "w-3/5", accent: false },
	{ colour: "green", width: "w-2/3", accent: false },
	{ colour: "orange", width: "w-1/2", accent: false },
	{ colour: "pink", width: "w-3/4", accent: false },
	{ colour: "grey", width: "w-3/5", accent: false },
];

function LinksPanel() {
	return (
		<div className={panel} style={delay(1)}>
			<PanelTitle className="w-1/4" />
			<div className="grid grid-cols-2 gap-1.5 sm:grid-cols-3 sm:gap-2 lg:gap-3">
				{linkTiles.map(({ colour, width, accent }, index) => (
					<div
						key={colour}
						className={`flex items-center gap-1.5 rounded-md border bg-paper px-1.5 py-1 sm:gap-2 sm:px-2 sm:py-1.5 lg:gap-2.5 lg:px-3 lg:py-3 ${
							accent
								? "border-accent/70 motion-safe:animate-sketch-accent"
								: "border-line"
						} ${index >= 6 ? "max-md:hidden" : index >= 4 ? "max-sm:hidden" : ""}`}
					>
						<Favicon colour={colour} />
						<Bar className={`${width} bg-ink/40`} />
					</div>
				))}
			</div>
		</div>
	);
}

const noteLines = [
	{ width: "w-11/12", tone: "bg-ink/45", gap: false },
	{ width: "w-4/5", tone: "bg-ink/45", gap: false },
	{ width: "w-5/6", tone: "bg-ink/45", gap: false },
	{ width: "w-2/5", tone: "bg-ink/45", gap: false },
	{ width: "w-3/4", tone: "bg-ink/30", gap: true },
	{ width: "w-1/2", tone: "bg-ink/30", gap: false },
];

/** A note with plain text lines, so it reads differently from the todo list. */
function NotePanel() {
	return (
		<div
			className={`${panel} border-transparent`}
			style={{ ...delay(2), background: "var(--color-note-yellow)" }}
		>
			<PanelTitle className="w-1/2" />
			<div className="flex flex-col gap-1.5 sm:gap-2 lg:gap-3.5">
				{noteLines.map(({ width, tone, gap }, index) => (
					<Bar
						// biome-ignore lint/suspicious/noArrayIndexKey: static decorative rows
						key={index}
						className={`${width} ${tone} ${gap ? "mt-1 lg:mt-2" : ""} ${
							index >= 4 ? "max-sm:hidden" : ""
						}`}
					/>
				))}
			</div>
		</div>
	);
}

const todos = [
	{
		ring: "border-priority-high",
		width: "w-3/4",
		date: "bg-priority-high/55",
		done: false,
	},
	{ ring: "border-accent", width: "w-3/5", date: "bg-muted/35", done: false },
	{ ring: "border-ink/45", width: "w-4/5", date: "", done: false },
	{ ring: "border-ink/45", width: "w-1/2", date: "bg-muted/35", done: false },
	{ ring: "border-ink/30", width: "w-2/3", date: "", done: true },
];

/** A todo list: round checkboxes in priority colours, due date chips, one done todo. */
function TodoPanel() {
	return (
		<div className={panel} style={delay(3)}>
			<PanelTitle className="w-2/5" />
			{todos.map(({ ring, width, date, done }, index) => (
				<div
					// biome-ignore lint/suspicious/noArrayIndexKey: static decorative rows
					key={index}
					className={`flex items-center gap-1.5 py-0.5 sm:py-1 lg:gap-2.5 lg:py-2 ${
						done ? "opacity-50" : ""
					} ${index >= 3 ? "max-sm:hidden" : ""}`}
				>
					<span
						className={`flex size-2.5 shrink-0 items-center justify-center rounded-full border-[1.5px] sm:size-3.5 lg:size-5 lg:border-2 ${ring}`}
					>
						{done && (
							<Check className="size-2 text-ink sm:size-2.5 lg:size-3.5" />
						)}
					</span>
					<Bar className={`${width} ${done ? "bg-ink/25" : "bg-ink/50"}`} />
					{date && <Bar className={`ml-auto w-1/5 shrink-0 ${date}`} />}
				</div>
			))}
		</div>
	);
}

const stations = [
	{ colour: "teal", width: "w-3/4", playing: true },
	{ colour: "pink", width: "w-1/2", playing: false },
	{ colour: "grey", width: "w-2/3", playing: false },
	{ colour: "blue", width: "w-3/5", playing: false },
	{ colour: "orange", width: "w-1/2", playing: false },
];

function MediaPanel() {
	return (
		<div className={`${panel} max-sm:hidden`} style={delay(4)}>
			<PanelTitle className="w-1/3" />
			{stations.map(({ colour, width, playing }, index) => (
				<div
					key={colour}
					className={`flex items-center gap-1.5 rounded-md px-1 py-0.5 sm:py-1 lg:gap-2.5 lg:px-2 lg:py-2 ${
						playing ? "bg-accent/15" : ""
					} ${index >= 3 ? "max-sm:hidden" : ""}`}
				>
					<span
						className="flex size-3 shrink-0 items-center justify-center rounded sm:size-4 lg:size-6"
						style={{ background: `var(--color-note-${colour})` }}
					>
						{playing && (
							<Play className="size-2 fill-ink text-ink sm:size-2.5 lg:size-3" />
						)}
					</span>
					<Bar className={`${width} bg-ink/40`} />
				</div>
			))}
		</div>
	);
}

/** Theme-aware illustration of a Boardly dashboard for the landing page. */
export function DashboardSketch() {
	const { t } = useTranslation();
	return (
		<figure
			aria-label={t("landing.sketch")}
			className="aspect-[4/3] overflow-hidden rounded-xl border border-line bg-paper p-2 sm:aspect-video sm:p-4"
		>
			<div
				aria-hidden
				className="grid h-full grid-cols-2 grid-rows-2 gap-2 sm:grid-cols-12 sm:grid-rows-1 sm:gap-3 lg:gap-4"
			>
				<FavouritesPanel />
				{/* On phones these wrappers dissolve, so the panels form a 2×2 grid. */}
				<div className="contents sm:col-span-8 sm:grid sm:min-h-0 sm:grid-rows-[2fr_3fr] sm:gap-3 lg:gap-4">
					<LinksPanel />
					<div className="contents sm:grid sm:min-h-0 sm:grid-cols-3 sm:gap-3 lg:gap-4">
						<NotePanel />
						<TodoPanel />
						<MediaPanel />
					</div>
				</div>
			</div>
		</figure>
	);
}
