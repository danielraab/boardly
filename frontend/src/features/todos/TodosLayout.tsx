import { useQuery } from "@tanstack/react-query";
import { Outlet, useParams } from "@tanstack/react-router";
import { createContext, useContext } from "react";
import { useTranslation } from "react-i18next";
import { fullPage } from "#/components/pageWidths";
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
