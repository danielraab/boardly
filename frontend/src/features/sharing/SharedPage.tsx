import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, Navigate } from "@tanstack/react-router";
import { Folder, LayoutGrid, NotebookPen, Share2, Tag } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { primaryButton } from "#/components/buttonStyles";
import { ChosenIcon } from "#/components/icons/ChosenIcon";
import { widePage } from "#/components/pageWidths";
import { useMe } from "#/features/auth/session";
import { groupsQueryKey } from "#/features/groups/api";
import {
	acceptInvitation,
	invitationTextKey,
	type OpenInvitation,
	openInvitationsQueryKey,
	openInvitationsQueryOptions,
} from "#/features/invitations/api";
import { noteCategoriesQueryKey, notesQueryKey } from "#/features/notes/api";
import { noteBackground } from "#/features/notes/colours";
import { iconProps } from "#/features/notes/noteIcon";
import { todoProjectsQueryKey } from "#/features/todos/api";
import { ApiError } from "#/lib/api";
import { usePageTitle } from "#/lib/usePageTitle";
import { sharedWithMeQueryKey, sharedWithMeQueryOptions } from "./api";

export function SharedPage() {
	const { t } = useTranslation();
	usePageTitle(t("sharing.page.title"));
	const { data: me } = useMe();
	const queryClient = useQueryClient();
	const invitations = useQuery({
		...openInvitationsQueryOptions,
		enabled: !!me,
	});
	const shared = useQuery({ ...sharedWithMeQueryOptions, enabled: !!me });
	const accept = useMutation({
		mutationFn: (id: string) => acceptInvitation({ invitationId: id }),
		onSettled: () => {
			void queryClient.invalidateQueries({
				queryKey: openInvitationsQueryKey,
			});
			void queryClient.invalidateQueries({ queryKey: sharedWithMeQueryKey });
			void queryClient.invalidateQueries({ queryKey: groupsQueryKey });
			void queryClient.invalidateQueries({ queryKey: notesQueryKey });
			void queryClient.invalidateQueries({
				queryKey: noteCategoriesQueryKey,
			});
			void queryClient.invalidateQueries({ queryKey: todoProjectsQueryKey });
		},
	});

	if (me === null) return <Navigate to="/login" />;
	if (!me) return null;

	const open = invitations.data ?? [];
	const dashboards = shared.data?.dashboards ?? [];
	const folders = shared.data?.folders ?? [];
	const categories = shared.data?.categories ?? [];
	const notes = shared.data?.notes ?? [];
	const projects = shared.data?.projects ?? [];
	const loading = invitations.isPending || shared.isPending;
	const failed = invitations.isError || shared.isError;

	return (
		<section className={`${widePage} pt-12`}>
			<h1 className="text-3xl font-semibold tracking-tight">
				{t("sharing.page.title")}
			</h1>
			<div className="mt-8 space-y-6">
				{accept.isError && (
					<p role="alert" className="text-sm text-red-700">
						{accept.error instanceof ApiError &&
						accept.error.code === "invitation_not_found"
							? t("invitations.invalid")
							: t("common.genericError")}
					</p>
				)}
				{open.length > 0 && (
					<div>
						<h2 className="text-lg font-semibold">
							{t("sharing.page.invitations")}
						</h2>
						<ul className="mt-3 divide-y divide-line rounded-xl border border-line bg-surface">
							{open.map((inv) => (
								<InvitationRow
									key={inv.id}
									invitation={inv}
									busy={accept.isPending}
									onAccept={() => accept.mutate(inv.id)}
								/>
							))}
						</ul>
					</div>
				)}
				{loading ? (
					<p className="text-muted">{t("common.loading")}</p>
				) : failed ? (
					<p role="alert" className="text-sm text-red-700">
						{t("common.genericError")}
					</p>
				) : dashboards.length > 0 ||
					folders.length > 0 ||
					categories.length > 0 ||
					notes.length > 0 ||
					projects.length > 0 ? (
					<>
						{dashboards.length > 0 && (
							<SharedList title={t("sharing.page.dashboards")}>
								{dashboards.map((d) => (
									<SharedRow
										key={`${d.ownerSlug}/${d.slug}`}
										icon={<LayoutGrid className="size-4" aria-hidden />}
										link={
											<Link
												to="/$userSlug/$dashboardSlug"
												params={{
													userSlug: d.ownerSlug,
													dashboardSlug: d.slug,
												}}
												className="block truncate font-medium underline-offset-4 hover:underline"
											>
												{d.title}
											</Link>
										}
										ownerName={d.ownerName}
										canEdit={d.level === "edit"}
									/>
								))}
							</SharedList>
						)}
						{folders.length > 0 && (
							<SharedList title={t("sharing.page.folders")}>
								{folders.map((f) => (
									<SharedRow
										key={f.id}
										icon={<Folder className="size-4" aria-hidden />}
										link={
											<Link
												to="/favourites"
												search={{ shared: f.id }}
												className="block truncate font-medium underline-offset-4 hover:underline"
											>
												{f.name}
											</Link>
										}
										ownerName={f.ownerName}
										canEdit={f.level === "edit"}
									/>
								))}
							</SharedList>
						)}
						{categories.length > 0 && (
							<SharedList title={t("sharing.page.categories")}>
								{categories.map((c) => (
									<SharedRow
										key={c.id}
										icon={
											<ChosenIcon
												{...iconProps(c.icon)}
												className="size-4"
												fallback={Tag}
											/>
										}
										link={
											<Link
												to="/notes"
												search={{ category: c.id }}
												className="block truncate font-medium underline-offset-4 hover:underline"
											>
												{c.title}
											</Link>
										}
										ownerName={c.ownerName}
										canEdit={c.level === "edit"}
									/>
								))}
							</SharedList>
						)}
						{notes.length > 0 && (
							<SharedList title={t("sharing.page.notes")}>
								{notes.map((n) => (
									<SharedRow
										key={n.id}
										icon={<NotebookPen className="size-4" aria-hidden />}
										link={
											<Link
												to="/notes/$noteId"
												params={{ noteId: n.id }}
												className="block truncate font-medium underline-offset-4 hover:underline"
											>
												{n.title || n.firstLine || t("notes.untitled")}
											</Link>
										}
										ownerName={n.ownerName}
										canEdit={n.level === "edit"}
									/>
								))}
							</SharedList>
						)}
						{projects.length > 0 && (
							<SharedList title={t("sharing.page.projects")}>
								{projects.map((p) => (
									<SharedRow
										key={p.id}
										icon={
											<span
												aria-hidden
												className="flex size-4 items-center justify-center"
											>
												<span
													className={`size-2.5 rounded-full ${p.color ? "ring-1 ring-ink/25" : "ring-1 ring-line"}`}
													style={{ background: noteBackground(p.color) }}
												/>
											</span>
										}
										link={
											<Link
												to="/todos/$projectId"
												params={{ projectId: p.id }}
												className="block truncate font-medium underline-offset-4 hover:underline"
											>
												{p.title}
											</Link>
										}
										ownerName={p.ownerName}
										canEdit={p.level === "edit"}
									/>
								))}
							</SharedList>
						)}
					</>
				) : (
					open.length === 0 && (
						<div className="rounded-xl border border-dashed border-line bg-surface px-6 py-12 text-center">
							<Share2
								className="mx-auto size-8 text-muted"
								strokeWidth={1.75}
								aria-hidden
							/>
							<h2 className="mt-4 text-lg font-semibold">
								{t("sharing.page.emptyTitle")}
							</h2>
							<p className="mx-auto mt-1 max-w-[45ch] text-muted">
								{t("sharing.page.emptyText")}
							</p>
						</div>
					)
				)}
			</div>
		</section>
	);
}

function SharedList({
	title,
	children,
}: {
	title: string;
	children: ReactNode;
}) {
	return (
		<div>
			<h2 className="text-lg font-semibold">{title}</h2>
			<ul className="mt-3 divide-y divide-line rounded-xl border border-line bg-surface">
				{children}
			</ul>
		</div>
	);
}

function SharedRow({
	icon,
	link,
	ownerName,
	canEdit,
}: {
	icon: ReactNode;
	link: ReactNode;
	ownerName: string;
	canEdit: boolean;
}) {
	const { t } = useTranslation();
	return (
		<li className="flex items-center gap-3 px-4 py-3">
			<span className="shrink-0 text-muted">{icon}</span>
			<div className="min-w-0 flex-1">
				{link}
				<p className="truncate text-sm text-muted">{ownerName}</p>
			</div>
			{canEdit && (
				<span className="shrink-0 text-sm text-muted">
					{t("sharing.canEdit")}
				</span>
			)}
		</li>
	);
}

function InvitationRow({
	invitation,
	busy,
	onAccept,
}: {
	invitation: OpenInvitation;
	busy: boolean;
	onAccept: () => void;
}) {
	const { t } = useTranslation();
	return (
		<li className="flex items-center gap-3 px-4 py-3">
			<p className="min-w-0 flex-1">
				{t(invitationTextKey(invitation), {
					name: invitation.inviterName,
					title: invitation.title,
				})}
			</p>
			<button
				type="button"
				className={primaryButton}
				disabled={busy}
				aria-label={t("invitations.acceptNamed", { title: invitation.title })}
				onClick={onAccept}
			>
				{t("invitations.accept")}
			</button>
		</li>
	);
}
