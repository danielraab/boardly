import { useTranslation } from "react-i18next";
import { personName } from "#/features/notes/api";
import { canEditProject, isOwnProject, type TodoProject } from "./api";
import { buildProjectTree, flattenProjects } from "./tree";

/**
 * The projects a todo can be added to: the user's own ones, and the shared
 * ones they may edit, each owner's together.
 */
export function addTargets(projects: TodoProject[]): TodoProject[] {
	return projects.filter((p) => isOwnProject(p) || canEditProject(p));
}

const treeOf = (list: TodoProject[]) =>
	flattenProjects(buildProjectTree(list), new Set());

/**
 * A select of the projects a todo can be added to, own ones as a tree, then
 * the editable shared ones under their owners' names. null shows
 * placeholder and means nothing is chosen.
 */
export function TargetProjectSelect({
	projects,
	value,
	onChange,
	label,
	placeholder,
	className,
	id,
}: {
	projects: TodoProject[];
	value: string | null;
	onChange: (id: string) => void;
	label: string;
	placeholder: string;
	className?: string;
	id?: string;
}) {
	const { i18n } = useTranslation();
	const targets = addTargets(projects);
	const own = targets.filter(isOwnProject);
	const owners = new Map<string, { name: string; projects: TodoProject[] }>();
	for (const p of targets) {
		if (isOwnProject(p) || !p.owner) continue;
		const entry = owners.get(p.owner.id) ?? {
			name: personName(p.owner),
			projects: [],
		};
		entry.projects.push(p);
		owners.set(p.owner.id, entry);
	}
	const collator = new Intl.Collator(i18n.language);
	const option = ({
		project,
		depth,
	}: {
		project: TodoProject;
		depth: number;
	}) => (
		<option key={project.id} value={project.id}>
			{" ".repeat(depth)}
			{project.title}
		</option>
	);
	return (
		<select
			id={id}
			aria-label={label}
			value={value ?? ""}
			onChange={(e) => {
				if (e.target.value) onChange(e.target.value);
			}}
			className={className}
		>
			{value === null && (
				<option value="" disabled>
					{placeholder}
				</option>
			)}
			{treeOf(own).map(option)}
			{[...owners.values()]
				.sort((a, b) => collator.compare(a.name, b.name))
				.map((owner) => (
					<optgroup key={owner.name} label={owner.name}>
						{treeOf(owner.projects).map(option)}
					</optgroup>
				))}
		</select>
	);
}
