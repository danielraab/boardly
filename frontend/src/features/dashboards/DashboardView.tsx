import { Menu } from "@base-ui/react/menu";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { Ellipsis, LayoutGrid, Settings, Share2 } from "lucide-react";
import { type ReactNode, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { secondaryIconButton } from "#/components/buttonStyles";
import { menuItem, menuPopup } from "#/components/menuStyles";
import { fullPage } from "#/components/pageWidths";
import { ShareDialog, type ShareTarget } from "#/features/sharing/ShareDialog";
import { usePageTitle } from "#/lib/usePageTitle";
import { canEditLayout, type Dashboard, type DashboardViewData } from "./api";
import { ShownDashboard, useShowDashboard } from "./currentDashboard";
import { DashboardDialog, type DashboardDialogTarget } from "./DashboardDialog";
import { LayoutEditor } from "./layout/LayoutEditor";
import { DashboardGrid } from "./layout/SectionGrid";
import { useColumns } from "./layout/useColumns";
import { DashboardNoteDialog, useDropNote } from "./noteParam";
import { DashboardTodoDialog, useDropTodo } from "./todoParam";

/**
 * Search params of pages that show a dashboard; `edit` opens edit mode and
 * `note` the editor modal of that note, `todo` the dialog of that todo.
 */
export type DashboardSearch = { edit?: true; note?: string; todo?: string };

const searchId = (value: unknown) =>
	typeof value === "string" && value !== "" && value.length <= 64
		? value
		: undefined;

export function validateDashboardSearch(
	search: Record<string, unknown>,
): DashboardSearch {
	return {
		edit: search.edit === true ? true : undefined,
		note: searchId(search.note),
		todo: searchId(search.todo),
	};
}

/**
 * A dashboard page: its title and sections, edit mode for its owner and for
 * viewers who can edit, and settings and sharing for its owner. `atHome` is
 * set when `/` shows it as the default dashboard.
 */
export function DashboardView({
	view,
	atHome = false,
}: {
	view: DashboardViewData;
	atHome?: boolean;
}) {
	useShowDashboard(view);
	const columns = useColumns(view.columns);
	const navigate = useNavigate();
	const search: DashboardSearch = useSearch({ strict: false });

	// Only the owner and editors can edit; for anyone else the parameter is ignored.
	const canEdit = canEditLayout(view);
	const editing = search.edit === true && canEdit;
	const setEditing = (edit: boolean) =>
		void navigate({
			to: ".",
			search: (prev: DashboardSearch) => ({
				...prev,
				edit: edit || undefined,
				note: undefined,
				todo: undefined,
			}),
			replace: !edit,
		});

	// Only the owner outside edit mode opens notes; otherwise `note` goes.
	const canOpenNote = view.isOwner && !editing;
	const dropNote = useDropNote();
	const strayNote = search.note !== undefined && !canOpenNote;
	useEffect(() => {
		if (strayNote) dropNote();
	}, [strayNote, dropNote]);

	// Only those who can edit own widgets, so only they open todos, outside
	// edit mode; otherwise `todo` goes.
	const canOpenTodo = canEdit && !editing;
	const dropTodo = useDropTodo();
	const strayTodo = search.todo !== undefined && !canOpenTodo;
	useEffect(() => {
		if (strayTodo) dropTodo();
	}, [strayTodo, dropTodo]);

	// After a save, follow the dashboard when its current address stops showing it.
	const onSaved = (saved: Dashboard) => {
		const moved = atHome
			? !saved.isDefault
			: saved.slug !== view.dashboard.slug;
		if (moved) {
			void navigate({
				to: "/$userSlug/$dashboardSlug",
				params: { userSlug: view.ownerSlug, dashboardSlug: saved.slug },
				replace: true,
			});
		}
	};

	if (editing) {
		return (
			<ShownDashboard view={view}>
				<LayoutEditor
					view={view}
					columns={columns}
					onExit={() => setEditing(false)}
				/>
			</ShownDashboard>
		);
	}

	return (
		<ShownDashboard view={view}>
			<DashboardPage
				title={view.dashboard.title}
				actions={
					canEdit && (
						<DashboardActions
							view={view}
							onEditLayout={() => setEditing(true)}
							onSaved={onSaved}
						/>
					)
				}
			>
				{view.sections.length === 0 ? (
					<EmptyDashboard canEdit={canEdit} />
				) : (
					<DashboardGrid sections={view.sections} columns={columns} />
				)}
				{canOpenNote && <DashboardNoteDialog noteId={search.note} />}
				{canOpenTodo && <DashboardTodoDialog todoId={search.todo} />}
			</DashboardPage>
		</ShownDashboard>
	);
}

/**
 * The menu next to the title: edit the layout and, for the owner, share or
 * the settings. Editors only get "Edit layout".
 */
function DashboardActions({
	view,
	onEditLayout,
	onSaved,
}: {
	view: DashboardViewData;
	onEditLayout: () => void;
	onSaved: (saved: Dashboard) => void;
}) {
	const { t } = useTranslation();
	const [settings, setSettings] = useState<DashboardDialogTarget | null>(null);
	const [sharing, setSharing] = useState<ShareTarget | null>(null);

	function openShare() {
		if (view.id === undefined) return;
		setSharing({
			id: view.id,
			title: view.dashboard.title,
			isPublic: view.isPublic ?? false,
		});
	}

	function openSettings() {
		if (view.id === undefined) return;
		setSettings({
			dashboard: {
				id: view.id,
				slug: view.dashboard.slug,
				title: view.dashboard.title,
				isDefault: view.isDefault ?? false,
				isPublic: view.isPublic ?? false,
				...view.columns,
			},
		});
	}

	return (
		<>
			<Menu.Root>
				<Menu.Trigger
					className={secondaryIconButton}
					aria-label={t("dashboards.view.actions")}
					title={t("dashboards.view.actions")}
				>
					<Ellipsis className="size-4" aria-hidden />
				</Menu.Trigger>
				<Menu.Portal>
					<Menu.Positioner align="end" sideOffset={6} className="z-50">
						<Menu.Popup className={menuPopup}>
							<Menu.Item className={menuItem} onClick={onEditLayout}>
								<LayoutGrid className="size-4 text-muted" aria-hidden />
								{t("dashboards.editor.editLayout")}
							</Menu.Item>
							{view.isOwner && (
								<>
									<Menu.Item className={menuItem} onClick={openShare}>
										<Share2 className="size-4 text-muted" aria-hidden />
										{t("sharing.share")}
									</Menu.Item>
									<Menu.Item className={menuItem} onClick={openSettings}>
										<Settings className="size-4 text-muted" aria-hidden />
										{t("dashboards.view.settings")}
									</Menu.Item>
								</>
							)}
						</Menu.Popup>
					</Menu.Positioner>
				</Menu.Portal>
			</Menu.Root>
			{view.isOwner && (
				<>
					<ShareDialog target={sharing} onClose={() => setSharing(null)} />
					<DashboardDialog
						target={settings}
						userSlug={view.ownerSlug}
						onClose={() => setSettings(null)}
						onSaved={onSaved}
					/>
				</>
			)}
		</>
	);
}

/** The page frame with the title and, next to it, the edit actions. */
export function DashboardPage({
	title,
	actions,
	children,
}: {
	title: string;
	actions?: ReactNode;
	children: ReactNode;
}) {
	usePageTitle(title);
	return (
		<section className={`${fullPage} pt-12`}>
			<div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3">
				<h1 className="min-w-0 text-3xl font-semibold tracking-tight break-words sm:text-4xl">
					{title}
				</h1>
				{actions && <div className="flex items-center gap-2">{actions}</div>}
			</div>
			<div className="mt-10">{children}</div>
		</section>
	);
}

function EmptyDashboard({ canEdit }: { canEdit: boolean }) {
	const { t } = useTranslation();
	return (
		<div className="rounded-xl border border-dashed border-line bg-surface px-6 py-12 text-center">
			<LayoutGrid
				className="mx-auto size-8 text-muted"
				strokeWidth={1.75}
				aria-hidden
			/>
			<h2 className="mt-4 text-lg font-semibold">
				{t("dashboards.view.emptyTitle")}
			</h2>
			<p className="mx-auto mt-1 max-w-[45ch] text-muted">
				{canEdit
					? t("dashboards.view.emptyOwnerText")
					: t("dashboards.view.emptyText")}
			</p>
		</div>
	);
}
