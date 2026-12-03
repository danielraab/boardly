import { useQuery, useQueryClient } from "@tanstack/react-query";
import { StickyNote } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { textInput } from "#/components/dialogStyles";
import { dashboardViewQueryKey } from "#/features/dashboards/api";
import { useOwnsWidget } from "#/features/dashboards/currentDashboard";
import { useOpenNote } from "#/features/dashboards/noteParam";
import {
	canEditNote,
	isVersionConflict,
	type Note,
	noteCategoriesWithSharedQueryOptions,
	notesWithSharedQueryOptions,
} from "#/features/notes/api";
import { categoryPath } from "#/features/notes/categories/tree";
import { setTaskChecked } from "#/features/notes/document/types";
import { useAutosave } from "#/features/notes/useAutosave";
import type {
	WidgetKind,
	WidgetSettingsProps,
	WidgetViewProps,
} from "../registry";
import { widgetOwner } from "../sharedNotes";
import { type WidgetSize, widgetSizes } from "../sizes";
import { SharedNotesHint, WidgetSettingsForm } from "../WidgetSettingsForm";
import { NotePicker } from "./NotePicker";
import {
	type NoteData,
	NoteWidgetView,
	type ShownNote,
} from "./NoteWidgetView";

export type NoteConfig = {
	noteId: string;
	size: WidgetSize;
	showIfPublic: boolean;
};

/** Why a toggled checkbox wasn't saved. */
type SaveError = "conflict" | "failed";

/**
 * In view mode the server's data, with the note's editor in a modal for the
 * owner and toggling checkboxes when they may edit the note; in edit mode
 * the note from the owner's notes and those shared with them, since a draft
 * widget has no data yet and its note may have changed.
 */
function View({ widget, editing, headingLevel }: WidgetViewProps) {
	const { t } = useTranslation();
	const config = widget.config as NoteConfig;
	const isOwner = useOwnsWidget(widget);
	const [error, setError] = useState<SaveError | null>(null);
	const openNote = useOpenNote();
	const notes = useQuery({ ...notesWithSharedQueryOptions, enabled: editing });
	const categories = useQuery({
		...noteCategoriesWithSharedQueryOptions,
		enabled: editing,
	});

	if (editing) {
		if (!notes.data || !categories.data) return null;
		const note = notes.data.find((n) => n.id === config.noteId);
		const category =
			note?.categoryId && categories.data.find((c) => c.id === note.categoryId);
		const data: NoteData = note
			? {
					...note,
					owner: widgetOwner(note),
					category: category
						? {
								...category,
								path: categoryPath(categories.data, category.id),
							}
						: note.categoryTitle
							? { title: note.categoryTitle, icon: null, color: null }
							: null,
				}
			: { missing: true };
		return (
			<NoteWidgetView
				data={data}
				size={config.size}
				headingLevel={headingLevel}
			/>
		);
	}

	const data = widget.data as NoteData | undefined;
	if (!data) return null;
	if (!isOwner || "missing" in data || !data.id) {
		return (
			<NoteWidgetView
				data={data}
				size={config.size}
				headingLevel={headingLevel}
			/>
		);
	}
	const message =
		error &&
		t(
			error === "conflict"
				? "dashboards.widgets.note.changedElsewhere"
				: "dashboards.widgets.note.changeFailed",
		);
	const noteId = data.id;
	if (!canEditNote(data)) {
		// A note shared with the owner at the level read: its tasks don't toggle.
		return (
			<NoteWidgetView
				data={data}
				size={config.size}
				headingLevel={headingLevel}
				onOpen={() => openNote(noteId)}
			/>
		);
	}
	// A newer version from the server starts over with a new saver.
	return (
		<OwnerNote
			key={data.version}
			data={{ ...data, id: noteId }}
			size={config.size}
			headingLevel={headingLevel}
			message={message}
			onOpen={() => openNote(noteId)}
			onToggled={() => setError(null)}
			onError={setError}
		/>
	);
}

/** The owner's note: checkboxes toggle and are saved right away. */
function OwnerNote({
	data,
	size,
	headingLevel,
	message,
	onOpen,
	onToggled,
	onError,
}: {
	data: ShownNote & { id: string };
	size: WidgetSize;
	headingLevel: number;
	message: string | null;
	onOpen: () => void;
	onToggled: () => void;
	onError: (error: SaveError) => void;
}) {
	const queryClient = useQueryClient();
	const [content, setContent] = useState(data.content);
	// The saver only uses the ID and version of the note it updates.
	const note = {
		...data,
		owner: undefined,
		version: data.version ?? 0,
		categoryId: null,
		createdAt: "",
		updatedAt: "",
	} satisfies Note;
	const saver = useAutosave({
		note,
		draft: { ...note, content },
		// Shows the note with changes made elsewhere merged in.
		onTakeOver: (next) => setContent(next.content),
		onError: (err) => {
			if (isVersionConflict(err)) {
				onError("conflict");
				// Reloads the dashboard, which shows the note as it is now.
				void queryClient.invalidateQueries({
					queryKey: dashboardViewQueryKey,
				});
			} else {
				saver.drop();
				setContent(data.content);
				onError("failed");
			}
		},
	});
	return (
		<NoteWidgetView
			data={{ ...data, content }}
			size={size}
			headingLevel={headingLevel}
			message={message}
			onOpen={onOpen}
			onToggleTask={(id, checked) => {
				const next = setTaskChecked(content, id, checked);
				setContent(next);
				onToggled();
				saver.saveNow({ content: next });
			}}
		/>
	);
}

function Settings(props: WidgetSettingsProps) {
	const { t } = useTranslation();
	const config = props.widget.config as NoteConfig;
	const notes = useQuery(notesWithSharedQueryOptions);
	const categories = useQuery(noteCategoriesWithSharedQueryOptions);
	const [noteId, setNoteId] = useState(config.noteId);
	const [size, setSize] = useState(config.size);
	const [showIfPublic, setShowIfPublic] = useState(config.showIfPublic);
	// A deleted note is no choice; another one has to be picked.
	const chosen = notes.data?.some((n) => n.id === noteId) ? noteId : "";

	return (
		<WidgetSettingsForm
			title={t(
				props.isNew
					? "dashboards.widgets.note.addTitle"
					: "dashboards.widgets.note.editTitle",
			)}
			widget={props.widget}
			isNew={props.isNew}
			desktopColumns={props.desktopColumns}
			valid={chosen !== ""}
			onApply={(dims) =>
				props.onApply({
					...props.widget,
					...dims,
					config: {
						noteId: chosen,
						size,
						showIfPublic,
					} satisfies NoteConfig,
				})
			}
			onDelete={props.onDelete}
		>
			<div>
				<label htmlFor="note-widget-note" className="block text-sm font-medium">
					{t("dashboards.widgets.note.noteLabel")}
				</label>
				{notes.data && categories.data ? (
					<NotePicker
						id="note-widget-note"
						notes={notes.data}
						categories={categories.data}
						value={chosen}
						onChange={setNoteId}
					/>
				) : (
					<input
						id="note-widget-note"
						disabled
						placeholder={t("dashboards.widgets.note.notePlaceholder")}
						className={textInput}
					/>
				)}
				{config.noteId !== "" && notes.data && chosen === "" && (
					<p className="mt-1 text-sm text-muted">
						{t("dashboards.widgets.note.missing")}
					</p>
				)}
			</div>
			<div>
				<label htmlFor="note-widget-size" className="block text-sm font-medium">
					{t("dashboards.widgets.sizeLabel")}
				</label>
				<select
					id="note-widget-size"
					value={size}
					onChange={(e) => setSize(e.target.value as WidgetSize)}
					className={textInput}
				>
					{widgetSizes.map((s) => (
						<option key={s} value={s}>
							{t(`dashboards.widgets.size.${s}`)}
						</option>
					))}
				</select>
			</div>
			<div className="flex items-start gap-3">
				<input
					id="note-widget-public"
					type="checkbox"
					checked={showIfPublic}
					onChange={(e) => setShowIfPublic(e.target.checked)}
					aria-describedby="note-widget-public-hint"
					className="mt-1 size-4 accent-ink"
				/>
				<div>
					<label htmlFor="note-widget-public" className="text-sm font-medium">
						{t("dashboards.widgets.note.publicLabel")}
					</label>
					<p id="note-widget-public-hint" className="text-sm text-muted">
						{t("dashboards.widgets.note.publicHint")} <SharedNotesHint />
					</p>
				</div>
			</div>
		</WidgetSettingsForm>
	);
}

export const noteKind: WidgetKind = {
	kind: "note",
	icon: StickyNote,
	group: "notes",
	labelKey: "dashboards.widgets.note.name",
	descriptionKey: "dashboards.widgets.note.description",
	defaultConfig: (): NoteConfig => ({
		noteId: "",
		size: "M",
		showIfPublic: false,
	}),
	View,
	Settings,
};
