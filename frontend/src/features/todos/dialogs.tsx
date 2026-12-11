import { AlertDialog } from "@base-ui/react/alert-dialog";
import { Dialog } from "@base-ui/react/dialog";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useState } from "react";
import { useTranslation } from "react-i18next";
import {
	dangerButton,
	primaryButton,
	secondaryButton,
} from "#/components/buttonStyles";
import {
	dialogBackdrop,
	dialogPopup,
	textInput,
} from "#/components/dialogStyles";
import { ColourChoices } from "#/features/notes/ColourPicker";
import type { NoteColour } from "#/features/notes/colours";
import {
	createProject,
	type TodoProject,
	todoProjectsQueryKey,
	updateProject,
} from "./api";

/** Titles of projects and sections can have this many characters. */
export const maxTitle = 200;

/** What the project dialog does: create a project below parent, or edit one. */
export type ProjectDialogTarget =
	| { parent: TodoProject | null }
	| { project: TodoProject };

/** Creates a project, or renames one and changes its colour. */
export function ProjectDialog({
	target,
	onClose,
	onCreated,
}: {
	target: ProjectDialogTarget | null;
	onClose: () => void;
	onCreated?: (project: TodoProject) => void;
}) {
	return (
		<Dialog.Root
			open={target !== null}
			onOpenChange={(open) => !open && onClose()}
		>
			<Dialog.Portal>
				<Dialog.Backdrop className={dialogBackdrop} />
				<Dialog.Popup className={dialogPopup}>
					{target && (
						<ProjectForm
							target={target}
							onClose={onClose}
							onCreated={onCreated}
						/>
					)}
				</Dialog.Popup>
			</Dialog.Portal>
		</Dialog.Root>
	);
}

function ProjectForm({
	target,
	onClose,
	onCreated,
}: {
	target: ProjectDialogTarget;
	onClose: () => void;
	onCreated?: (project: TodoProject) => void;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	const editing = "project" in target ? target.project : null;
	const parent = "parent" in target ? target.parent : null;
	const [title, setTitle] = useState(editing?.title ?? "");
	const [colour, setColour] = useState<NoteColour | null>(
		editing?.color ?? null,
	);
	const [touched, setTouched] = useState(false);
	const trimmed = title.trim();
	const titleError = !trimmed
		? t("todos.projectDialog.titleRequired")
		: [...trimmed].length > maxTitle
			? t("todos.projectDialog.titleTooLong")
			: null;

	const save = useMutation({
		mutationFn: () =>
			editing
				? updateProject(editing.id, { title: trimmed, color: colour })
				: createProject({
						title: trimmed,
						color: colour,
						parentId: parent?.id ?? null,
					}),
		onSuccess: (project) => {
			void queryClient.invalidateQueries({ queryKey: todoProjectsQueryKey });
			if (!editing) onCreated?.(project);
			onClose();
		},
	});

	function onSubmit(event: FormEvent) {
		event.preventDefault();
		setTouched(true);
		if (!titleError) save.mutate();
	}

	return (
		<form onSubmit={onSubmit} noValidate className="space-y-4">
			<Dialog.Title className="text-lg font-semibold">
				{editing
					? t("todos.projectDialog.editTitle")
					: parent
						? t("todos.projectDialog.newSubTitle", { parent: parent.title })
						: t("todos.projectDialog.newTitle")}
			</Dialog.Title>
			<label className="block text-sm font-medium">
				{t("todos.projectDialog.name")}
				<input
					value={title}
					onChange={(e) => setTitle(e.target.value)}
					onBlur={() => setTouched(true)}
					aria-invalid={touched && titleError !== null}
					aria-describedby={
						touched && titleError ? "project-title-error" : undefined
					}
					className={textInput}
				/>
			</label>
			{touched && titleError && (
				<p
					id="project-title-error"
					role="alert"
					className="-mt-2 text-sm text-danger"
				>
					{titleError}
				</p>
			)}
			<fieldset>
				<legend className="text-sm font-medium">
					{t("notes.colours.label")}
				</legend>
				<div className="mt-2">
					<ColourChoices
						value={colour}
						onChange={setColour}
						name="project-colour"
					/>
				</div>
			</fieldset>
			{save.isError && (
				<p role="alert" className="text-sm text-danger">
					{t("common.genericError")}
				</p>
			)}
			<div className="flex justify-end gap-3 pt-2">
				<Dialog.Close className={secondaryButton}>
					{t("todos.cancel")}
				</Dialog.Close>
				<button
					type="submit"
					className={primaryButton}
					disabled={save.isPending}
				>
					{editing ? t("todos.save") : t("todos.projectDialog.create")}
				</button>
			</div>
		</form>
	);
}

/** Asks for one name, for adding or renaming a section. */
export function NameDialog({
	open,
	title,
	label,
	initial = "",
	submit,
	onSubmit,
	onClose,
}: {
	open: boolean;
	title: string;
	label: string;
	initial?: string;
	submit: string;
	onSubmit: (name: string) => Promise<unknown>;
	onClose: () => void;
}) {
	const { t } = useTranslation();
	return (
		<Dialog.Root open={open} onOpenChange={(o) => !o && onClose()}>
			<Dialog.Portal>
				<Dialog.Backdrop className={dialogBackdrop} />
				<Dialog.Popup className={dialogPopup}>
					{open && (
						<NameForm
							title={title}
							label={label}
							initial={initial}
							submit={submit}
							onSubmit={onSubmit}
							onClose={onClose}
							required={t("todos.projectDialog.titleRequired")}
							tooLong={t("todos.projectDialog.titleTooLong")}
						/>
					)}
				</Dialog.Popup>
			</Dialog.Portal>
		</Dialog.Root>
	);
}

function NameForm({
	title,
	label,
	initial,
	submit,
	onSubmit,
	onClose,
	required,
	tooLong,
}: {
	title: string;
	label: string;
	initial: string;
	submit: string;
	onSubmit: (name: string) => Promise<unknown>;
	onClose: () => void;
	required: string;
	tooLong: string;
}) {
	const { t } = useTranslation();
	const [name, setName] = useState(initial);
	const [touched, setTouched] = useState(false);
	const [failed, setFailed] = useState(false);
	const [pending, setPending] = useState(false);
	const trimmed = name.trim();
	const error = !trimmed
		? required
		: [...trimmed].length > maxTitle
			? tooLong
			: null;
	return (
		<form
			noValidate
			className="space-y-4"
			onSubmit={async (e) => {
				e.preventDefault();
				setTouched(true);
				if (error) return;
				setPending(true);
				setFailed(false);
				try {
					await onSubmit(trimmed);
					onClose();
				} catch {
					setFailed(true);
				} finally {
					setPending(false);
				}
			}}
		>
			<Dialog.Title className="text-lg font-semibold">{title}</Dialog.Title>
			<label className="block text-sm font-medium">
				{label}
				<input
					value={name}
					onChange={(e) => setName(e.target.value)}
					aria-invalid={touched && error !== null}
					className={textInput}
				/>
			</label>
			{touched && error && (
				<p role="alert" className="-mt-2 text-sm text-danger">
					{error}
				</p>
			)}
			{failed && (
				<p role="alert" className="text-sm text-danger">
					{t("common.genericError")}
				</p>
			)}
			<div className="flex justify-end gap-3 pt-2">
				<Dialog.Close className={secondaryButton}>
					{t("todos.cancel")}
				</Dialog.Close>
				<button type="submit" className={primaryButton} disabled={pending}>
					{submit}
				</button>
			</div>
		</form>
	);
}

/**
 * Asks before deleting; onConfirm runs the delete. errorText may name a
 * failure more precisely than the generic message.
 */
export function ConfirmDelete({
	open,
	title,
	children,
	onConfirm,
	onClose,
	errorText,
}: {
	open: boolean;
	title: string;
	children: ReactNode;
	onConfirm: () => Promise<unknown>;
	onClose: () => void;
	errorText?: (error: unknown) => string | null;
}) {
	const { t } = useTranslation();
	const [pending, setPending] = useState(false);
	const [failed, setFailed] = useState<string | false>(false);
	return (
		<AlertDialog.Root
			open={open}
			onOpenChange={(o) => {
				if (!o) {
					setFailed(false);
					onClose();
				}
			}}
		>
			<AlertDialog.Portal>
				<AlertDialog.Backdrop className={dialogBackdrop} />
				<AlertDialog.Popup className={dialogPopup}>
					<AlertDialog.Title className="text-lg font-semibold">
						{title}
					</AlertDialog.Title>
					<AlertDialog.Description className="mt-2 text-sm text-muted">
						{children}
					</AlertDialog.Description>
					{failed && (
						<p role="alert" className="mt-3 text-sm text-danger">
							{failed}
						</p>
					)}
					<div className="mt-6 flex justify-end gap-3">
						<AlertDialog.Close className={secondaryButton}>
							{t("todos.cancel")}
						</AlertDialog.Close>
						<button
							type="button"
							className={dangerButton}
							disabled={pending}
							onClick={async () => {
								setPending(true);
								setFailed(false);
								try {
									await onConfirm();
									onClose();
								} catch (error) {
									setFailed(errorText?.(error) ?? t("common.genericError"));
								} finally {
									setPending(false);
								}
							}}
						>
							{t("todos.delete")}
						</button>
					</div>
				</AlertDialog.Popup>
			</AlertDialog.Portal>
		</AlertDialog.Root>
	);
}
