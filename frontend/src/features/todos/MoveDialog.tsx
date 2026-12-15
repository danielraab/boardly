import { Dialog } from "@base-ui/react/dialog";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { primaryButton, secondaryButton } from "#/components/buttonStyles";
import {
	dialogBackdrop,
	dialogPopup,
	textInput,
} from "#/components/dialogStyles";
import {
	canEditProject,
	isOwnProject,
	projectTodosQueryOptions,
	type Todo,
	type TodoProject,
	todoProjectsQueryOptions,
} from "./api";
import { buildProjectTree, flattenProjects } from "./tree";

export type Place = { projectId: string; sectionId: string | null };

/**
 * The projects a todo of from can move to: the user's own projects for their
 * own todos; for todos in a shared project, the projects of the same owner
 * they may edit.
 */
export function moveTargets(
	projects: TodoProject[],
	from: TodoProject | undefined,
): TodoProject[] {
	if (!from || isOwnProject(from)) return projects.filter(isOwnProject);
	return projects.filter(
		(p) =>
			!isOwnProject(p) && p.owner?.id === from.owner?.id && canEditProject(p),
	);
}

/**
 * Two selects: a project the todo now in fromProjectId can move to, and a
 * section of it or none.
 */
export function PlacePicker({
	value,
	onChange,
	idPrefix,
	fromProjectId,
	disabled,
}: {
	value: Place;
	onChange: (place: Place) => void;
	idPrefix: string;
	fromProjectId: string;
	disabled?: boolean;
}) {
	const { t } = useTranslation();
	const projects = useQuery(todoProjectsQueryOptions);
	const todos = useQuery(projectTodosQueryOptions(value.projectId));
	const all = projects.data ?? [];
	const from = all.find((p) => p.id === fromProjectId);
	const targets = moveTargets(all, from);
	// A project the user may only view still shows as the current choice.
	if (from && !targets.includes(from)) targets.push(from);
	const nodes = flattenProjects(buildProjectTree(targets), new Set());
	const sections = todos.data?.sections ?? [];
	return (
		<div className="space-y-3">
			<label
				className="block text-sm font-medium"
				htmlFor={`${idPrefix}-project`}
			>
				{t("todos.move.project")}
				<select
					id={`${idPrefix}-project`}
					value={value.projectId}
					disabled={disabled}
					onChange={(e) =>
						onChange({ projectId: e.target.value, sectionId: null })
					}
					className={textInput}
				>
					{nodes.map(({ project, depth }) => (
						<option key={project.id} value={project.id}>
							{`${" ".repeat(depth)}${project.title}`}
						</option>
					))}
				</select>
			</label>
			<label
				className="block text-sm font-medium"
				htmlFor={`${idPrefix}-section`}
			>
				{t("todos.move.section")}
				<select
					id={`${idPrefix}-section`}
					value={value.sectionId ?? ""}
					disabled={disabled || todos.isPending}
					onChange={(e) =>
						onChange({ ...value, sectionId: e.target.value || null })
					}
					className={textInput}
				>
					<option value="">{t("todos.move.noSection")}</option>
					{sections.map((s) => (
						<option key={s.id} value={s.id}>
							{s.title}
						</option>
					))}
				</select>
			</label>
		</div>
	);
}

/** "Move to project…": picks a project and section for a todo. */
export function MoveDialog({
	todo,
	onMove,
	onClose,
}: {
	todo: Todo | null;
	onMove: (todo: Todo, place: Place) => void;
	onClose: () => void;
}) {
	return (
		<Dialog.Root open={todo !== null} onOpenChange={(o) => !o && onClose()}>
			<Dialog.Portal>
				<Dialog.Backdrop className={dialogBackdrop} />
				<Dialog.Popup className={dialogPopup}>
					{todo && <MoveForm todo={todo} onMove={onMove} onClose={onClose} />}
				</Dialog.Popup>
			</Dialog.Portal>
		</Dialog.Root>
	);
}

function MoveForm({
	todo,
	onMove,
	onClose,
}: {
	todo: Todo;
	onMove: (todo: Todo, place: Place) => void;
	onClose: () => void;
}) {
	const { t } = useTranslation();
	const [place, setPlace] = useState<Place>({
		projectId: todo.projectId,
		sectionId: todo.sectionId,
	});
	const same =
		place.projectId === todo.projectId &&
		place.sectionId === todo.sectionId &&
		todo.parentId === null;
	return (
		<form
			className="space-y-4"
			onSubmit={(e) => {
				e.preventDefault();
				if (same) return;
				onMove(todo, place);
				onClose();
			}}
		>
			<Dialog.Title className="text-lg font-semibold">
				{t("todos.move.title", { title: todo.title })}
			</Dialog.Title>
			<PlacePicker
				value={place}
				onChange={setPlace}
				idPrefix="move"
				fromProjectId={todo.projectId}
			/>
			<div className="flex justify-end gap-3 pt-2">
				<Dialog.Close className={secondaryButton}>
					{t("todos.cancel")}
				</Dialog.Close>
				<button type="submit" className={primaryButton} disabled={same}>
					{t("todos.move.submit")}
				</button>
			</div>
		</form>
	);
}
