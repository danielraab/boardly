import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { BookmarkCheck, ListChecks, NotebookPen, Plus } from "lucide-react";
import { type FormEvent, type ReactNode, useState } from "react";
import { useTranslation } from "react-i18next";
import { primaryButton, secondaryButton } from "#/components/buttonStyles";
import { textInput } from "#/components/dialogStyles";
import { focusPage } from "#/components/pageWidths";
import { useMe } from "#/features/auth/session";
import {
	createFavourite,
	type FavouriteNode,
	favouritesQueryKey,
	favouritesQueryOptions,
} from "#/features/favourites/api";
import { LinkFields } from "#/features/favourites/LinkFields";
import {
	NodeDialog,
	type NodeDialogTarget,
} from "#/features/favourites/NodeDialog";
import { findNode, label } from "#/features/favourites/tree";
import {
	checkLinkTitle,
	checkTag,
	checkUrl,
	type FieldError,
	fieldErrorFromCode,
} from "#/features/favourites/validate";
import {
	createNoteFromText,
	MAX_NOTE_TITLE,
	type NoteCategory,
	noteCategoriesQueryKey,
	noteCategoriesQueryOptions,
	notesQueryKey,
} from "#/features/notes/api";
import {
	CategoryDialog,
	type CategoryDialogTarget,
} from "#/features/notes/categories/CategoryDialog";
import { CategoryPicker } from "#/features/notes/categories/CategoryPicker";
import { categoryPath } from "#/features/notes/categories/tree";
import { docFromText } from "#/features/notes/document/fromText";
import {
	allTodosQueryKey,
	createTodo,
	type Due,
	MAX_TODO_TITLE,
	type Priority,
	todoProjectsQueryKey,
	todoProjectsQueryOptions,
} from "#/features/todos/api";
import { DuePicker, PriorityPicker } from "#/features/todos/parts";
import {
	addTargets,
	TargetProjectSelect,
} from "#/features/todos/TargetProjectSelect";
import { ApiError } from "#/lib/api";
import { usePageTitle } from "#/lib/usePageTitle";
import {
	type ShareMode,
	type ShareParams,
	sharedLink,
	sharedMode,
	sharedNote,
	sharedTodo,
} from "./sharedLink";

/** The user's default folder while it still exists, otherwise the root. */
function defaultFolder(root: FavouriteNode, shareFolderId: string | null) {
	const node = shareFolderId ? findNode(root, shareFolderId) : undefined;
	return node?.kind === "folder" ? node.id : root.id;
}

/** The user's default category while it still exists, otherwise none. */
function defaultCategory(
	categories: NoteCategory[] | undefined,
	noteCategoryId: string | null,
) {
	return categories?.some((c) => c.id === noteCategoryId)
		? noteCategoryId
		: null;
}

/** What was saved, for the confirmation. */
type Saved =
	| { mode: "link"; folder: string }
	| { mode: "note"; id: string; category: string | null }
	| { mode: "todo"; id: string; projectId: string; project: string };

const pageTitle = {
	link: "share.title",
	note: "share.note.title",
	todo: "share.todo.title",
} as const;
const pageIntro = {
	link: "share.intro",
	note: "share.note.intro",
	todo: "share.todo.intro",
} as const;

const chip =
	"inline-flex items-center gap-1.5 rounded-md border border-line bg-paper px-2.5 py-1.5 text-sm text-ink";

/**
 * "Save link" and "Save note": a form for a new link or note, prefilled from
 * what another app shared (the manifest's share target) or empty (the "Add
 * link" shortcut).
 */
export function SharePage({ shared }: { shared: ShareParams }) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const queryClient = useQueryClient();
	const favourites = useQuery(favouritesQueryOptions);
	const categories = useQuery(noteCategoriesQueryOptions);
	const root = favourites.data;
	const { data: me } = useMe();

	const [mode, setMode] = useState<ShareMode>(() => sharedMode(shared));
	usePageTitle(t(pageTitle[mode]));

	const [initial] = useState(() => sharedLink(shared));
	const [url, setUrl] = useState(initial.url);
	const [title, setTitle] = useState(initial.title);
	const [tags, setTags] = useState<string[]>([]);
	const [chosenFolder, setChosenFolder] = useState<string | null>(null);

	const [initialNote] = useState(() => sharedNote(shared));
	const [noteTitle, setNoteTitle] = useState(initialNote.title);
	const [noteText, setNoteText] = useState(initialNote.text);
	const [chosenCategory, setChosenCategory] = useState<{
		id: string | null;
	} | null>(null);

	const projects = useQuery({
		...todoProjectsQueryOptions,
		enabled: mode === "todo",
	});
	const [initialTodo] = useState(() => sharedTodo(shared));
	const [todoTitle, setTodoTitle] = useState(initialTodo.title);
	const [todoDescription, setTodoDescription] = useState(
		initialTodo.description,
	);
	const [todoDue, setTodoDue] = useState<Due | null>(null);
	const [todoPriority, setTodoPriority] = useState<Priority>("normal");
	const [chosenProject, setChosenProject] = useState<string | null>(null);
	const targets = addTargets(projects.data ?? []);
	const inbox = me?.inboxProjectId ?? null;
	const projectId =
		chosenProject ?? (targets.some((p) => p.id === inbox) ? inbox : null);

	// The dialogs for a new folder or category, inside the chosen one.
	const [newFolder, setNewFolder] = useState<NodeDialogTarget | null>(null);
	const [newCategory, setNewCategory] = useState<CategoryDialogTarget | null>(
		null,
	);

	const [problem, setProblem] = useState<string | null>(null);
	const [saved, setSaved] = useState<Saved | null>(null);

	const folderId =
		chosenFolder ??
		(root ? defaultFolder(root, me?.shareFolderId ?? null) : "");
	const categoryId = chosenCategory
		? chosenCategory.id
		: defaultCategory(categories.data, me?.noteCategoryId ?? null);

	const saveLink = useMutation({
		mutationFn: () =>
			createFavourite({ parentId: folderId, kind: "link", url, title, tags }),
		onSuccess: () => {
			const folder = root && findNode(root, folderId);
			setSaved({
				mode: "link",
				folder:
					!folder || folder.id === root?.id
						? t("favourites.title")
						: label(folder),
			});
			void queryClient.invalidateQueries({ queryKey: favouritesQueryKey });
			void queryClient.invalidateQueries({ queryKey: ["tags"] });
		},
		onError: (e) => {
			if (e instanceof ApiError && e.code === "not_found") {
				setChosenFolder(null);
				void queryClient.invalidateQueries({ queryKey: favouritesQueryKey });
			}
			const field = e instanceof ApiError && fieldErrorFromCode(e.code, "link");
			setProblem(
				field ? t(`favourites.errors.${field}`) : t("common.genericError"),
			);
		},
	});

	const saveNote = useMutation({
		mutationFn: () =>
			createNoteFromText({ title: noteTitle, text: noteText, categoryId }),
		onSuccess: (note) => {
			setSaved({
				mode: "note",
				id: note.id,
				category: note.categoryId
					? categoryPath(categories.data ?? [], note.categoryId).join(" › ")
					: null,
			});
			void queryClient.invalidateQueries({ queryKey: notesQueryKey });
		},
		onError: (e) => {
			const code = e instanceof ApiError ? e.code : null;
			if (code === "invalid_note") {
				// The only server check the form can't make: the category is gone.
				setChosenCategory({ id: null });
				void queryClient.invalidateQueries({
					queryKey: noteCategoriesQueryKey,
				});
			}
			setProblem(
				code === "invalid_note"
					? t("share.note.categoryGone")
					: code === "invalid_document"
						? t("share.note.tooLarge")
						: t("common.genericError"),
			);
		},
	});

	const saveTodo = useMutation({
		mutationFn: (target: string) =>
			createTodo({
				projectId: target,
				title: todoTitle.trim(),
				due: todoDue,
				priority: todoPriority,
				description: todoDescription.trim()
					? docFromText(todoDescription)
					: null,
			}),
		onSuccess: (todo) => {
			setSaved({
				mode: "todo",
				id: todo.id,
				projectId: todo.projectId,
				project:
					projects.data?.find((p) => p.id === todo.projectId)?.title ?? "",
			});
			void queryClient.invalidateQueries({ queryKey: todoProjectsQueryKey });
			void queryClient.invalidateQueries({ queryKey: allTodosQueryKey });
		},
		onError: () => {
			void queryClient.invalidateQueries({ queryKey: todoProjectsQueryKey });
			setProblem(t("share.todo.saveFailed"));
		},
	});

	const pending =
		saveLink.isPending || saveNote.isPending || saveTodo.isPending;

	function onSubmit(event: FormEvent) {
		event.preventDefault();
		if (mode === "todo") {
			if (!projectId || todoTitle.trim() === "") return;
			setProblem(null);
			saveTodo.mutate(projectId);
			return;
		}
		if (mode === "note") {
			setProblem(null);
			saveNote.mutate();
			return;
		}
		const found: FieldError | null =
			checkUrl(url) ??
			checkLinkTitle(title) ??
			tags.map(checkTag).find((p) => p !== null) ??
			null;
		setProblem(found && t(`favourites.errors.${found}`));
		if (!found) saveLink.mutate();
	}

	function openNewFolder() {
		const parent = root && findNode(root, folderId);
		if (!root || parent?.kind !== "folder") return;
		setNewFolder({
			kind: "folder",
			parent,
			parentLabel:
				parent.id === root.id ? t("favourites.title") : label(parent),
		});
	}

	function switchTo(next: ShareMode) {
		setMode(next);
		setProblem(null);
	}

	function saveAnother() {
		setUrl("");
		setTitle("");
		setTags([]);
		setNoteTitle("");
		setNoteText("");
		setTodoTitle("");
		setTodoDescription("");
		setTodoDue(null);
		setTodoPriority("normal");
		setChosenProject(null);
		setProblem(null);
		setSaved(null);
		// Drop the shared values, so a reload doesn't prefill them again.
		void navigate({ to: "/share", search: {}, replace: true });
	}

	if (saved?.mode === "link") {
		return (
			<Confirmation
				icon={
					<BookmarkCheck
						className="mx-auto size-8 text-ink"
						strokeWidth={1.75}
						aria-hidden
					/>
				}
				title={t("share.savedTitle")}
				text={t("share.savedText", { folder: saved.folder })}
				open={
					<Link to="/favourites" className={primaryButton}>
						{t("share.openFavourites")}
					</Link>
				}
				another={t("share.saveAnother")}
				onAnother={saveAnother}
			/>
		);
	}
	if (saved?.mode === "note") {
		return (
			<Confirmation
				icon={
					<NotebookPen
						className="mx-auto size-8 text-ink"
						strokeWidth={1.75}
						aria-hidden
					/>
				}
				title={t("share.note.savedTitle")}
				text={
					saved.category
						? t("share.note.savedText", { category: saved.category })
						: t("share.note.savedTextNone")
				}
				open={
					<Link
						to="/notes/$noteId"
						params={{ noteId: saved.id }}
						className={primaryButton}
					>
						{t("share.note.open")}
					</Link>
				}
				another={t("share.note.saveAnother")}
				onAnother={saveAnother}
			/>
		);
	}

	if (saved?.mode === "todo") {
		return (
			<Confirmation
				icon={
					<ListChecks
						className="mx-auto size-8 text-ink"
						strokeWidth={1.75}
						aria-hidden
					/>
				}
				title={t("share.todo.savedTitle")}
				text={t("share.todo.savedText", { project: saved.project })}
				open={
					<Link
						to="/todos/$projectId"
						params={{ projectId: saved.projectId }}
						search={{ todo: saved.id }}
						className={primaryButton}
					>
						{t("share.todo.open")}
					</Link>
				}
				another={t("share.todo.saveAnother")}
				onAnother={saveAnother}
			/>
		);
	}

	const noTargets = mode === "todo" && projects.isSuccess && !targets.length;

	return (
		<section className={`${focusPage} py-12`}>
			<h1 className="text-3xl font-semibold tracking-tight">
				{t(pageTitle[mode])}
			</h1>
			<p className="mt-2 text-muted">{t(pageIntro[mode])}</p>
			<fieldset className="mt-6">
				<legend className="sr-only">{t("share.mode")}</legend>
				<div className="inline-flex rounded-lg border border-line p-0.5 text-sm">
					{(["link", "note", "todo"] as const).map((option) => (
						<label
							key={option}
							className="cursor-pointer rounded-md px-4 py-1.5 font-medium text-muted has-[:checked]:bg-ink has-[:checked]:text-paper has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-accent"
						>
							<input
								type="radio"
								name="share-mode"
								value={option}
								checked={mode === option}
								onChange={() => switchTo(option)}
								className="sr-only"
							/>
							{t(`share.modes.${option}`)}
						</label>
					))}
				</div>
			</fieldset>
			{noTargets ? (
				<div className="mt-6 rounded-lg border border-dashed border-line px-5 py-6">
					<p className="text-muted">{t("share.todo.needProject")}</p>
					<Link to="/todos" className={`${primaryButton} mt-4`}>
						{t("share.todo.openTodos")}
					</Link>
				</div>
			) : (
				<form className="mt-6 space-y-4" onSubmit={onSubmit} noValidate>
					{mode === "todo" ? (
						<>
							<div>
								<label
									htmlFor="share-todo-title"
									className="block text-sm font-medium"
								>
									{t("share.todo.titleLabel")}
								</label>
								<input
									id="share-todo-title"
									value={todoTitle}
									maxLength={MAX_TODO_TITLE}
									required
									onChange={(e) => setTodoTitle(e.target.value)}
									className={textInput}
								/>
							</div>
							<div>
								<label
									htmlFor="share-todo-description"
									className="block text-sm font-medium"
								>
									{t("share.todo.descriptionLabel")}
								</label>
								<textarea
									id="share-todo-description"
									rows={4}
									value={todoDescription}
									onChange={(e) => setTodoDescription(e.target.value)}
									className={`${textInput} resize-y`}
								/>
							</div>
							<div>
								<label
									htmlFor="share-todo-project"
									className="block text-sm font-medium"
								>
									{t("share.todo.project")}
								</label>
								<TargetProjectSelect
									id="share-todo-project"
									projects={projects.data ?? []}
									value={projectId}
									onChange={setChosenProject}
									label={t("share.todo.project")}
									placeholder={t("share.todo.chooseProject")}
									className={textInput}
								/>
							</div>
							<div className="flex flex-wrap gap-2">
								<DuePicker
									value={todoDue}
									onChange={setTodoDue}
									triggerClassName={chip}
								/>
								<PriorityPicker
									value={todoPriority}
									onChange={setTodoPriority}
									triggerClassName={chip}
								/>
							</div>
						</>
					) : mode === "link" ? (
						<LinkFields
							url={url}
							onUrlChange={setUrl}
							title={title}
							onTitleChange={setTitle}
							tags={tags}
							onTagsChange={setTags}
							folder={{
								value: folderId,
								onChange: setChosenFolder,
								action: (
									<NewButton disabled={!root} onClick={openNewFolder}>
										{t("share.newFolder")}
									</NewButton>
								),
							}}
							hint
						/>
					) : (
						<>
							<div>
								<label
									htmlFor="share-note-title"
									className="block text-sm font-medium"
								>
									{t("share.note.titleLabel")}
								</label>
								<input
									id="share-note-title"
									value={noteTitle}
									maxLength={MAX_NOTE_TITLE}
									onChange={(e) => setNoteTitle(e.target.value)}
									className={textInput}
								/>
							</div>
							<div>
								<label
									htmlFor="share-note-text"
									className="block text-sm font-medium"
								>
									{t("share.note.textLabel")}
								</label>
								<textarea
									id="share-note-text"
									rows={6}
									value={noteText}
									onChange={(e) => setNoteText(e.target.value)}
									className={`${textInput} resize-y`}
								/>
							</div>
							<CategoryPicker
								id="share-note-category"
								label={t("share.note.category")}
								emptyLabel={t("share.note.noCategory")}
								value={categoryId}
								onChange={(id) => setChosenCategory({ id })}
							/>
							<NewButton
								disabled={categories.isPending}
								onClick={() => setNewCategory({ parentId: categoryId })}
							>
								{t("share.note.newCategory")}
							</NewButton>
						</>
					)}
					{problem && (
						<p role="alert" className="text-sm text-danger">
							{problem}
						</p>
					)}
					<div className="flex justify-end gap-3 pt-2">
						<Link to="/" className={secondaryButton}>
							{t("favourites.dialog.cancel")}
						</Link>
						<button
							type="submit"
							className={primaryButton}
							disabled={
								pending ||
								(mode === "link" && !root) ||
								(mode === "todo" && (!projectId || todoTitle.trim() === ""))
							}
						>
							{pending
								? t("favourites.dialog.saving")
								: t("favourites.dialog.save")}
						</button>
					</div>
				</form>
			)}
			{/* Outside the form: React events bubble through portals, so a
			    dialog's submit inside it would also submit this form. */}
			<NodeDialog
				target={newFolder}
				onClose={() => setNewFolder(null)}
				onSaved={(node) => setChosenFolder(node.id)}
			/>
			<CategoryDialog
				target={newCategory}
				categories={categories.data ?? []}
				onClose={() => setNewCategory(null)}
				onSaved={(category) => setChosenCategory({ id: category.id })}
			/>
		</section>
	);
}

/** A button below a picker that creates a new folder or category. */
function NewButton({
	disabled,
	onClick,
	children,
}: {
	disabled: boolean;
	onClick: () => void;
	children: ReactNode;
}) {
	return (
		<button
			type="button"
			className={secondaryButton}
			disabled={disabled}
			onClick={onClick}
		>
			<Plus className="size-4" strokeWidth={1.75} aria-hidden />
			{children}
		</button>
	);
}

function Confirmation({
	icon,
	title,
	text,
	open,
	another,
	onAnother,
}: {
	icon: ReactNode;
	title: string;
	text: string;
	open: ReactNode;
	another: string;
	onAnother: () => void;
}) {
	return (
		<section className={`${focusPage} py-16 text-center`}>
			{icon}
			<h1 className="mt-4 text-3xl font-semibold tracking-tight">{title}</h1>
			<p className="mt-3 text-muted">{text}</p>
			<div className="mt-8 flex flex-wrap items-center justify-center gap-3">
				{open}
				<button type="button" className={secondaryButton} onClick={onAnother}>
					{another}
				</button>
			</div>
		</section>
	);
}
