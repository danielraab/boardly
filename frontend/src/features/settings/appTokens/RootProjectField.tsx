import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
	isOwnProject,
	type TodoProject,
	todoProjectsQueryOptions,
} from "#/features/todos/api";
import { buildProjectTree, flattenProjects } from "#/features/todos/tree";

const INDENT_REM = 1;

/** A project's path from the top level, such as "Home › Garden". */
export function projectPath(projects: TodoProject[], id: string) {
	const byId = new Map(projects.map((p) => [p.id, p]));
	const parts: string[] = [];
	for (
		let p = byId.get(id);
		p && parts.length <= projects.length;
		p = p.parentId ? byId.get(p.parentId) : undefined
	) {
		parts.unshift(p.title);
	}
	return parts.join(" › ");
}

/**
 * The root project of a CalDAV token: "All projects" (null), or one of the
 * user's own projects, picked from their tree.
 */
export function RootProjectField({
	id,
	value,
	onChange,
}: {
	id: string;
	value: string | null;
	onChange: (id: string | null) => void;
}) {
	const { t } = useTranslation();
	const projects = useQuery(todoProjectsQueryOptions);
	const labelId = `${id}-label`;
	const options = [
		{ id: null, title: t("settings.apps.allProjects"), depth: 0 },
		...flattenProjects(
			buildProjectTree((projects.data ?? []).filter(isOwnProject)),
			new Set(),
		).map((n) => ({
			id: n.project.id,
			title: n.project.title,
			depth: n.depth,
		})),
	];

	return (
		<div>
			<span id={labelId} className="block text-sm font-medium">
				{t("settings.apps.form.rootProject")}
			</span>
			<div
				role="radiogroup"
				aria-labelledby={labelId}
				aria-describedby={`${id}-hint`}
				className="mt-2 max-h-60 overflow-auto rounded-lg border border-line bg-paper/40 p-1 text-sm"
			>
				{options.map((option) => (
					<label
						key={option.id ?? "all"}
						className="flex min-w-0 cursor-pointer items-center gap-2 rounded-md px-2 py-1 hover:bg-paper has-[:checked]:bg-accent/15 has-[:checked]:font-medium has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-accent"
						style={
							option.depth
								? { marginLeft: `${option.depth * INDENT_REM}rem` }
								: undefined
						}
					>
						<input
							type="radio"
							name={id}
							value={option.id ?? ""}
							checked={option.id === value}
							onChange={() => onChange(option.id)}
							className="sr-only"
						/>
						<span className="truncate">{option.title}</span>
					</label>
				))}
				{projects.isPending && (
					<p className="px-2 py-1 text-muted">{t("common.loading")}</p>
				)}
			</div>
			<p id={`${id}-hint`} className="mt-1 text-sm text-muted">
				{t("settings.apps.form.rootProjectHint")}
			</p>
		</div>
	);
}
