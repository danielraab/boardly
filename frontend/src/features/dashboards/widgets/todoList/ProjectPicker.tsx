import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { personName } from "#/features/notes/api";
import {
	isOwnProject,
	type TodoPerson,
	type TodoProject,
	todoProjectsQueryOptions,
} from "#/features/todos/api";
import { buildProjectTree, flattenProjects } from "#/features/todos/tree";

const INDENT_REM = 1;

type Option =
	| { id: string; title: string; depth: number }
	| { heading: string; depth: number };

/**
 * A choice of one of the user's todo projects, shown as a tree, followed
 * under "Shared with me" by the projects shared with them, as trees below
 * their owners' names. null means nothing is chosen.
 */
export function ProjectPicker({
	id,
	label,
	value,
	onChange,
}: {
	id: string;
	label: string;
	value: string | null;
	onChange: (id: string) => void;
}) {
	const { t, i18n } = useTranslation();
	const projects = useQuery(todoProjectsQueryOptions);
	const labelId = `${id}-label`;
	const all = projects.data ?? [];
	const treeOptions = (list: TodoProject[], indent: number): Option[] =>
		flattenProjects(buildProjectTree(list), new Set()).map((n) => ({
			id: n.project.id,
			title: n.project.title,
			depth: n.depth + indent,
		}));

	const options = treeOptions(all.filter(isOwnProject), 0);
	const shared = all.filter((p) => !isOwnProject(p));
	if (shared.length > 0) {
		options.push({
			heading: t("dashboards.widgets.todoList.sharedProjects"),
			depth: 0,
		});
		const owners = new Map<string, TodoPerson>();
		for (const p of shared) if (p.owner) owners.set(p.owner.id, p.owner);
		const collator = new Intl.Collator(i18n.language);
		for (const owner of [...owners.values()].sort((a, b) =>
			collator.compare(personName(a), personName(b)),
		)) {
			options.push({ heading: personName(owner), depth: 1 });
			options.push(
				...treeOptions(
					shared.filter((p) => p.owner?.id === owner.id),
					2,
				),
			);
		}
	}

	return (
		<div>
			<span id={labelId} className="block text-sm font-medium">
				{label}
			</span>
			{projects.isPending ? (
				<p className="mt-2 text-sm text-muted">
					{t("dashboards.widgets.todoList.loadingProjects")}
				</p>
			) : options.length === 0 ? (
				<p className="mt-2 text-sm text-muted">
					{t("dashboards.widgets.todoList.noProjects")}
				</p>
			) : (
				<div
					role="radiogroup"
					aria-labelledby={labelId}
					className="mt-2 max-h-60 overflow-auto rounded-lg border border-line bg-paper/40 p-1 text-sm"
				>
					{options.map((option) =>
						"heading" in option ? (
							<div
								key={`heading-${option.depth}-${option.heading}`}
								className="truncate px-2 pt-2 pb-1 text-xs font-medium text-muted"
								style={
									option.depth
										? { marginLeft: `${option.depth * INDENT_REM}rem` }
										: undefined
								}
							>
								{option.heading}
							</div>
						) : (
							<label
								key={option.id}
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
									value={option.id}
									checked={option.id === value}
									onChange={() => onChange(option.id)}
									className="sr-only"
								/>
								<span className="truncate">{option.title}</span>
							</label>
						),
					)}
				</div>
			)}
		</div>
	);
}
