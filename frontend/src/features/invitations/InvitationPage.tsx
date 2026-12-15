import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { primaryButton } from "#/components/buttonStyles";
import { focusPage } from "#/components/pageWidths";
import { groupsQueryKey } from "#/features/groups/api";
import { noteCategoriesQueryKey, notesQueryKey } from "#/features/notes/api";
import { sharedWithMeQueryKey } from "#/features/sharing/api";
import { todoProjectsQueryKey } from "#/features/todos/api";
import { ApiError } from "#/lib/api";
import { usePageTitle } from "#/lib/usePageTitle";
import {
	acceptInvitation,
	invitationPreviewQueryOptions,
	invitationTextKey,
	openInvitationsQueryKey,
} from "./api";

export function InvitationPage({ token }: { token: string }) {
	const { t } = useTranslation();
	usePageTitle(t("invitations.title"));
	const navigate = useNavigate();
	const queryClient = useQueryClient();
	const preview = useQuery({
		...invitationPreviewQueryOptions(token),
		enabled: token !== "",
	});
	const accept = useMutation({
		mutationFn: () => acceptInvitation({ token }),
		onSuccess: (result) => {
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
			if (result.type === "dashboard" && result.ownerSlug && result.slug) {
				void navigate({
					to: "/$userSlug/$dashboardSlug",
					params: { userSlug: result.ownerSlug, dashboardSlug: result.slug },
				});
			} else if (result.type === "note" && result.noteId) {
				void navigate({
					to: "/notes/$noteId",
					params: { noteId: result.noteId },
				});
			} else if (result.type === "category" && result.categoryId) {
				void navigate({
					to: "/notes",
					search: { category: result.categoryId },
				});
			} else if (result.type === "project" && result.projectId) {
				void navigate({
					to: "/todos/$projectId",
					params: { projectId: result.projectId },
				});
			} else if (result.type === "folder" && result.folderId) {
				void navigate({
					to: "/favourites",
					search: { shared: result.folderId },
				});
			} else {
				void navigate({ to: "/groups", search: { group: result.groupId } });
			}
		},
	});

	const error = preview.error ?? accept.error;
	const code = error instanceof ApiError ? error.code : "";
	const message =
		token === "" || code === "invitation_not_found"
			? t("invitations.invalid")
			: code === "invitation_wrong_account"
				? t("invitations.wrongAccount")
				: error
					? t("common.genericError")
					: null;

	return (
		<section className={`${focusPage} pt-12`}>
			<h1 className="text-2xl font-semibold tracking-tight">
				{t("invitations.title")}
			</h1>
			{message ? (
				<p role="alert" className="mt-4 text-muted">
					{message}
				</p>
			) : preview.data ? (
				<>
					<p className="mt-4">
						{t(invitationTextKey(preview.data), {
							name: preview.data.inviterName,
							title: preview.data.title,
						})}
					</p>
					<button
						type="button"
						className={`${primaryButton} mt-6`}
						disabled={accept.isPending}
						onClick={() => accept.mutate()}
					>
						{t("invitations.accept")}
					</button>
				</>
			) : (
				<p className="mt-4 text-muted">{t("common.loading")}</p>
			)}
		</section>
	);
}
