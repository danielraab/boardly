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
	projectTodosQueryOptions,
	type Todo,
	todoProjectsQueryOptions,
} from "./api";
import { buildProjectTree, flattenProjects } from "./tree";

export type Place = { projectId: string; sectionId: string | null };

/** Two selects: a project of the user's, and a section of it or none. */
export function PlacePicker({
	value,
	onChange,
	idPrefix,
	disabled,
}: {
	value: Place;
	onChange: (place: Place) => void;
	idPrefix: string;
	disabled?: boolean;
}) {
	const { t } = useTranslation();
	const projects = useQuery(todoProjectsQueryOptions);
	const todos = useQuery(projectTodosQueryOptions(value.projectId));
	const nodes = flattenProjects(
		buildProjectTree(projects.data ?? []),
		new Set(),
	);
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
			<PlacePicker value={place} onChange={setPlace} idPrefix="move" />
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
