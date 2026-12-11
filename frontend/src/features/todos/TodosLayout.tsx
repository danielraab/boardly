import { useQuery } from "@tanstack/react-query";
import { Outlet, useParams } from "@tanstack/react-router";
import { ListTodo, Plus } from "lucide-react";
import { createContext, useContext } from "react";
import { useTranslation } from "react-i18next";
import { primaryButton } from "#/components/buttonStyles";
import { fullPage } from "#/components/pageWidths";
import { usePageTitle } from "#/lib/usePageTitle";
import { todoProjectsQueryOptions } from "./api";
import {
	type ProjectActions,
	ProjectPanel,
	useProjectActions,
} from "./ProjectPanel";

const ActionsContext = createContext<ProjectActions | null>(null);

/** The project actions of the todos layout, for the pages inside it. */
export function useActions(): ProjectActions {
	const actions = useContext(ActionsContext);
	if (!actions) throw new Error("useActions outside TodosLayout");
	return actions;
}

/** /todos: the project panel beside the chosen page. */
export function TodosLayout() {
	const { t } = useTranslation();
	const projects = useQuery(todoProjectsQueryOptions);
	const params = useParams({ strict: false }) as { projectId?: string };
	const actions = useProjectActions(projects.data ?? []);
	return (
		<ActionsContext.Provider value={actions}>
			<section className={`${fullPage} pt-12 pb-16`}>
				<h1 className="sr-only">{t("todos.title")}</h1>
				<div className="flex flex-col gap-6 md:flex-row md:items-start">
					{projects.isPending ? (
						<p className="w-64 text-sm text-muted">{t("shell.loading")}</p>
					) : projects.isError ? (
						<p role="alert" className="w-64 text-sm text-danger">
							{t("todos.errors.loadProjects")}
						</p>
					) : (
						<ProjectPanel
							projects={projects.data}
							currentId={params.projectId ?? null}
							actions={actions}
						/>
					)}
					<div className="min-w-0 flex-1">
						<Outlet />
					</div>
				</div>
				{actions.dialogs}
			</section>
		</ActionsContext.Provider>
	);
}

/** /todos without a project: an invitation to pick or create one. */
export function TodosHome() {
	const { t } = useTranslation();
	usePageTitle(t("todos.title"));
	const projects = useQuery(todoProjectsQueryOptions);
	const actions = useActions();
	if (!projects.data) return null;
	const none = projects.data.length === 0;
	return (
		<div className="flex max-w-[52ch] flex-col items-start gap-4 rounded-lg border border-dashed border-line px-6 py-10 md:mt-6">
			<ListTodo className="size-6 text-muted" aria-hidden />
			<div>
				<h2 className="text-xl font-semibold tracking-tight">
					{none ? t("todos.empty.firstTitle") : t("todos.empty.pickTitle")}
				</h2>
				<p className="mt-2 text-muted">
					{none ? t("todos.empty.firstText") : t("todos.empty.pickText")}
				</p>
			</div>
			<button
				type="button"
				className={primaryButton}
				onClick={() => actions.create(null)}
			>
				<Plus className="size-4" aria-hidden />
				{t("todos.projects.new")}
			</button>
		</div>
	);
}
