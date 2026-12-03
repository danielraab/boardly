import { AlertDialog } from "@base-ui/react/alert-dialog";
import { Menu } from "@base-ui/react/menu";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import {
	Archive,
	ArchiveRestore,
	ArrowLeft,
	Ellipsis,
	Pin,
	PinOff,
	RotateCw,
	Share2,
	Trash2,
	UserPlus,
	Users,
	X,
} from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
	dangerButton,
	secondaryButton,
	secondaryIconButton,
} from "#/components/buttonStyles";
import { dialogBackdrop, dialogPopup } from "#/components/dialogStyles";
import { type IconChoice, IconChooser } from "#/components/IconChooser";
import { menuItem, menuPopup } from "#/components/menuStyles";
import { narrowPage } from "#/components/pageWidths";
import type { NoteAttachment } from "#/features/attachments/api";
import { useImageViewer } from "#/features/attachments/ImageViewer";
import { ShareDialog } from "#/features/sharing/ShareDialog";
import { usePageTitle } from "#/lib/usePageTitle";
import { AttachmentsButton } from "./AttachmentsButton";
import {
	canChangeNoteCategory,
	canEditNote,
	deleteNote,
	isOwnCategory,
	isOwnNote,
	type Note,
	type NoteFields,
	noteCategoriesWithSharedQueryOptions,
	noteQueryOptions,
	notesQueryKey,
	personName,
} from "./api";
import { ColourButton } from "./ColourPicker";
import { NoteCategoryBadge } from "./categories/CategoryBadge";
import { noteBackground } from "./colours";
import { displayTitle } from "./document/text";
import { attachmentIds, emptyDoc } from "./document/types";
import { NoteEditor } from "./editor/NoteEditor";
import type { Replacement } from "./editor/ReplaceContentPlugin";
import { NoteMarks } from "./NoteMarks";
import { iconChoice, noteIcon } from "./noteIcon";
import { SaveIndicator } from "./SaveIndicator";
import { useAutosave } from "./useAutosave";
import { usePresence } from "./usePresence";

/**
 * The editor page of a note, or of a new one (note null) that is created on
 * the first change, starting in initialCategory. onCreated gets the new note;
 * onReload loads the note again after a conflict. With onClose, it is the
 * content of a dialog: it has a close button instead of the way back to the
 * notes, sets no page title, and calls onDeleted instead of going to the notes.
 */
export function NoteEditorPage({
	note,
	initialCategory = null,
	onCreated,
	onReload,
	onSaved,
	onClose,
	onDeleted,
}: {
	note: Note | null;
	initialCategory?: string | null;
	onCreated: (note: Note) => void;
	onReload: () => void;
	onSaved?: (note: Note) => void;
	onClose?: () => void;
	onDeleted?: () => void;
}) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const categories = useQuery(noteCategoriesWithSharedQueryOptions);
	const allCategories = categories.data ?? [];
	const [draft, setDraft] = useState<NoteFields>(() => ({
		title: note?.title ?? null,
		icon: note?.icon ?? null,
		color: note?.color ?? null,
		categoryId: note ? note.categoryId : initialCategory,
		content: note?.content ?? emptyDoc(),
		pinned: note?.pinned ?? false,
		archived: note?.archived ?? false,
	}));
	const [titleText, setTitleText] = useState(note?.title ?? "");
	const [icon, setIcon] = useState<IconChoice>(iconChoice(draft.icon));
	const [noteId, setNoteId] = useState(note?.id ?? null);
	const [deleting, setDeleting] = useState(false);
	const [sharing, setSharing] = useState(false);
	// A note shared with the user: they change only their own flags, and the
	// note's fields only with the level edit. A new note started in a category
	// shared with the user becomes the category owner's.
	const startCategory = note
		? undefined
		: allCategories.find((c) => c.id === initialCategory);
	const own = note
		? isOwnNote(note)
		: !startCategory || isOwnCategory(startCategory);
	// The note's attachments and those added since it was opened.
	const [known, setKnown] = useState<NoteAttachment[]>(
		() => note?.attachments ?? [],
	);
	const byId = Object.fromEntries(known.map((a) => [a.id, a]));
	const attachments = attachmentIds(draft.content)
		.map((id) => byId[id])
		.filter((a) => a !== undefined);
	const images = useImageViewer();
	const queryClient = useQueryClient();
	const [replacement, setReplacement] = useState<Replacement>();

	// Shows a note changed elsewhere, once nothing is pending here.
	const show = (next: Note) => {
		setDraft({
			title: next.title,
			icon: next.icon,
			color: next.color,
			categoryId: next.categoryId,
			content: next.content,
			pinned: next.pinned,
			archived: next.archived,
		});
		setTitleText(next.title ?? "");
		setIcon(iconChoice(next.icon));
		setKnown((list) => [
			...list,
			...next.attachments.filter((a) => !list.some((k) => k.id === a.id)),
		]);
		setReplacement({ doc: next.content });
	};

	const {
		status,
		change,
		saveNow,
		retry,
		discard,
		idle,
		takeOver,
		conflictsKept,
		dismissConflicts,
	} = useAutosave({
		note,
		draft,
		onCreated: (created) => {
			setNoteId(created.id);
			onCreated(created);
		},
		onSaved,
		onTakeOver: show,
	});
	const conflict = status === "conflict";
	const readOnly = conflict || (note !== null && !canEditNote(note));

	// A newer version reported by presence is loaded while nothing is pending.
	const others = usePresence(noteId, (version) => {
		if (!noteId || version <= (note?.version ?? 0) || !idle()) return;
		void queryClient
			.fetchQuery({ ...noteQueryOptions(noteId), staleTime: 0 })
			.then(takeOver, () => {});
	});

	const update = (fields: Partial<NoteFields>) => {
		setDraft((d) => ({ ...d, ...fields }));
		change(fields);
	};

	// Pinning and archiving are saved right away, with any other changes.
	const toggle = (fields: Pick<Partial<NoteFields>, "pinned" | "archived">) => {
		setDraft((d) => ({ ...d, ...fields }));
		saveNow(fields);
	};

	const name = displayTitle(draft) ?? t("notes.untitled");

	return (
		<section
			className={`${onClose ? "" : `${narrowPage} mt-6 mb-16`} rounded-2xl border border-line p-4 sm:p-6 ${draft.color ? "" : "bg-surface"}`}
			style={{ background: noteBackground(draft.color) }}
		>
			{!onClose && <PageTitle title={name} />}
			<div className="flex flex-wrap items-center gap-2">
				{!onClose && (
					<Link to="/notes" className={`${secondaryButton} px-3`}>
						<ArrowLeft className="size-4" aria-hidden />
						{t("notes.editor.back")}
					</Link>
				)}
				<div className="ml-auto flex items-center gap-2">
					<ColourButton
						value={draft.color}
						onChange={(color) => update({ color })}
						disabled={readOnly}
					/>
					<AttachmentsButton
						attachments={attachments}
						onOpenImage={(id) =>
							images.open(
								attachments.filter((a) => a.contentType.startsWith("image/")),
								id,
							)
						}
					/>
					<Menu.Root>
						<Menu.Trigger
							className={secondaryIconButton}
							aria-label={t("notes.editor.menu")}
						>
							<Ellipsis className="size-4" aria-hidden />
						</Menu.Trigger>
						<Menu.Portal>
							<Menu.Positioner align="end" sideOffset={6} className="z-50">
								<Menu.Popup className={menuPopup}>
									<Menu.Item
										className={menuItem}
										disabled={conflict}
										onClick={() => toggle({ pinned: !draft.pinned })}
									>
										{draft.pinned ? (
											<PinOff className="size-4" aria-hidden />
										) : (
											<Pin className="size-4" aria-hidden />
										)}
										{t(
											draft.pinned ? "notes.editor.unpin" : "notes.editor.pin",
										)}
									</Menu.Item>
									<Menu.Item
										className={menuItem}
										disabled={conflict}
										onClick={() => toggle({ archived: !draft.archived })}
									>
										{draft.archived ? (
											<ArchiveRestore className="size-4" aria-hidden />
										) : (
											<Archive className="size-4" aria-hidden />
										)}
										{t(
											draft.archived
												? "notes.editor.unarchive"
												: "notes.editor.archive",
										)}
									</Menu.Item>
									{own && noteId !== null && (
										<Menu.Item
											className={menuItem}
											onClick={() => setSharing(true)}
										>
											<Share2 className="size-4" aria-hidden />
											{t("notes.editor.share")}
										</Menu.Item>
									)}
									{(note
										? canChangeNoteCategory(note, allCategories)
										: true) && (
										<Menu.Item
											className={menuItem}
											disabled={noteId === null}
											onClick={() => setDeleting(true)}
										>
											<Trash2 className="size-4" aria-hidden />
											{t("notes.editor.delete")}
										</Menu.Item>
									)}
								</Menu.Popup>
							</Menu.Positioner>
						</Menu.Portal>
					</Menu.Root>
					{onClose && (
						<button
							type="button"
							className={secondaryIconButton}
							aria-label={t("common.close")}
							onClick={onClose}
						>
							<X className="size-4" aria-hidden />
						</button>
					)}
				</div>
			</div>

			{((!own && note?.owner) || note?.createdBy) && (
				<p className="mt-4 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted">
					{!own && note?.owner && (
						<>
							<span className="inline-flex items-center gap-1.5">
								<Share2 className="size-4 text-accent" aria-hidden />
								{t("notes.sharedBy", { name: personName(note.owner) })}
							</span>
							<span className="rounded-full border border-line px-2 py-0.5 text-xs">
								{t(
									note.level === "edit" ? "sharing.canEdit" : "sharing.canView",
								)}
							</span>
						</>
					)}
					{note?.createdBy && (
						<span className="inline-flex items-center gap-1.5">
							<UserPlus className="size-4" aria-hidden />
							{t("notes.addedBy", { name: personName(note.createdBy) })}
						</span>
					)}
				</p>
			)}

			{conflictsKept && !conflict && (
				<div
					role="status"
					className="mt-4 flex flex-wrap items-center gap-3 rounded-lg border border-accent/40 bg-accent/10 px-3 py-2 text-sm"
				>
					<span className="flex-1">{t("notes.editor.merged")}</span>
					<button
						type="button"
						className={secondaryButton}
						onClick={dismissConflicts}
					>
						{t("notes.editor.dismissMerged")}
					</button>
				</div>
			)}

			{conflict && (
				<div
					role="alert"
					className="mt-4 flex flex-wrap items-center gap-3 rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 text-sm"
				>
					<span className="flex-1">{t("notes.editor.conflict")}</span>
					<button type="button" className={secondaryButton} onClick={onReload}>
						<RotateCw className="size-4" aria-hidden />
						{t("notes.editor.reload")}
					</button>
				</div>
			)}

			<div className="mt-6 flex items-center gap-3">
				<IconChooser
					variant="button"
					symbolsOnly={!own}
					disabled={readOnly}
					value={icon}
					onChange={(choice) => {
						setIcon(choice);
						if (!readOnly) update({ icon: noteIcon(choice) });
					}}
				/>
				<input
					value={titleText}
					readOnly={readOnly}
					onChange={(e) => {
						setTitleText(e.target.value);
						update({ title: e.target.value.trim() || null });
					}}
					placeholder={t("notes.editor.title")}
					aria-label={t("notes.editor.title")}
					maxLength={200}
					className="min-w-0 flex-1 bg-transparent text-2xl font-semibold outline-none placeholder:text-muted"
				/>
			</div>
			<div className="mt-3 flex flex-wrap items-center gap-2">
				<NoteCategoryBadge
					own={own}
					categoryId={draft.categoryId}
					categoryTitle={note?.categoryTitle}
					categories={allCategories}
					onChange={(categoryId) => update({ categoryId })}
					showAdd
					disabled={readOnly}
				/>
				<NoteMarks pinned={draft.pinned} archived={draft.archived} />
			</div>
			<div className="mt-6 bg-inherit">
				<NoteEditor
					initial={draft.content}
					attachments={known}
					onAttachmentAdded={(a) => setKnown((list) => [...list, a])}
					uploadNoteId={own ? undefined : (noteId ?? undefined)}
					// Files of a note shared with the user belong to its owner, so
					// they are added once the note exists.
					uploads={own || noteId !== null}
					editable={!readOnly}
					onChange={(content) => update({ content })}
					replacement={replacement}
					toolbarEnd={
						<div className="flex items-center gap-3">
							{others.length > 0 && (
								<span
									className="flex items-center gap-1.5 text-sm text-muted"
									title={t("notes.editor.presenceBy", {
										names: [...new Set(others)].join(", "),
									})}
								>
									<Users className="size-4" aria-hidden />
									<span className="sr-only sm:not-sr-only">
										{t("notes.editor.presence")}
									</span>
								</span>
							)}
							<SaveIndicator
								status={status}
								onRetry={retry}
								onReload={onReload}
								compact
							/>
						</div>
					}
				/>
			</div>
			{images.viewer}

			<ShareDialog
				target={
					sharing && noteId ? { kind: "note", id: noteId, title: name } : null
				}
				onClose={() => setSharing(false)}
			/>

			<DeleteNoteDialog
				open={deleting}
				noteId={noteId}
				name={name}
				onClose={() => setDeleting(false)}
				onDeleted={() => {
					discard();
					if (onDeleted) onDeleted();
					else void navigate({ to: "/notes" });
				}}
			/>
		</section>
	);
}

/** Shows title in the browser tab; a component so the dialog can leave it out. */
function PageTitle({ title }: { title: string }) {
	usePageTitle(title);
	return null;
}

function DeleteNoteDialog({
	open,
	noteId,
	name,
	onClose,
	onDeleted,
}: {
	open: boolean;
	noteId: string | null;
	name: string;
	onClose: () => void;
	onDeleted: () => void;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const remove = useMutation({
		mutationFn: (id: string) => deleteNote(id),
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey: notesQueryKey });
			onDeleted();
		},
	});
	return (
		<AlertDialog.Root open={open} onOpenChange={(next) => !next && onClose()}>
			<AlertDialog.Portal>
				<AlertDialog.Backdrop className={dialogBackdrop} />
				<AlertDialog.Popup className={dialogPopup}>
					<AlertDialog.Title className="text-lg font-semibold">
						{t("notes.editor.deleteDialog.title")}
					</AlertDialog.Title>
					<AlertDialog.Description className="mt-1 text-sm text-muted">
						{t("notes.editor.deleteDialog.text", { title: name })}
					</AlertDialog.Description>
					{remove.isError && (
						<p role="alert" className="mt-3 text-sm text-danger">
							{t("common.genericError")}
						</p>
					)}
					<div className="mt-6 flex justify-end gap-3">
						<AlertDialog.Close className={secondaryButton}>
							{t("notes.editor.deleteDialog.cancel")}
						</AlertDialog.Close>
						<button
							type="button"
							className={dangerButton}
							disabled={remove.isPending || noteId === null}
							onClick={() => noteId && remove.mutate(noteId)}
						>
							{t("notes.editor.deleteDialog.confirm")}
						</button>
					</div>
				</AlertDialog.Popup>
			</AlertDialog.Portal>
		</AlertDialog.Root>
	);
}
