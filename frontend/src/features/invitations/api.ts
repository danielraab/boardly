import { queryOptions } from "@tanstack/react-query";
import type { GroupRole } from "#/features/groups/api";
import { api } from "#/lib/api";

export type InvitationPreview = {
	type: "dashboard" | "folder" | "note" | "category" | "project" | "group";
	title: string;
	inviterName: string;
	level?: string;
	role?: GroupRole;
};

/** The translation key of what an invitation is for. */
export function invitationTextKey(invitation: InvitationPreview) {
	if (invitation.type === "group") return "invitations.text.group" as const;
	if (invitation.type === "note") {
		return invitation.level === "edit"
			? ("invitations.text.noteEdit" as const)
			: ("invitations.text.note" as const);
	}
	if (invitation.type === "category") {
		return invitation.level === "edit"
			? ("invitations.text.categoryEdit" as const)
			: ("invitations.text.category" as const);
	}
	if (invitation.type === "project") {
		return invitation.level === "edit"
			? ("invitations.text.projectEdit" as const)
			: ("invitations.text.project" as const);
	}
	if (invitation.type === "folder") {
		return invitation.level === "edit"
			? ("invitations.text.folderEdit" as const)
			: ("invitations.text.folder" as const);
	}
	return invitation.level === "edit"
		? ("invitations.text.dashboardEdit" as const)
		: ("invitations.text.dashboard" as const);
}

export type OpenInvitation = InvitationPreview & {
	id: string;
	expiresAt: string;
};

export type AcceptedInvitation = {
	type: "dashboard" | "folder" | "note" | "category" | "project" | "group";
	ownerSlug?: string;
	slug?: string;
	groupId?: string;
	/** For a folder: open it at `/favourites?shared=<folderId>`. */
	folderId?: string;
	/** For a note: open it at `/notes/<noteId>`. */
	noteId?: string;
	/** For a category: open it at `/notes?category=<categoryId>`. */
	categoryId?: string;
	/** For a todo project: open it at `/todos/<projectId>`. */
	projectId?: string;
};

export const openInvitationsQueryKey = ["invitations"] as const;

export const openInvitationsQueryOptions = queryOptions({
	queryKey: openInvitationsQueryKey,
	queryFn: () => api<OpenInvitation[]>("/api/invitations"),
});

export function invitationPreviewQueryOptions(token: string) {
	return queryOptions({
		queryKey: ["invitation-preview", token],
		queryFn: () =>
			api<InvitationPreview>("/api/invitations/preview", {
				method: "POST",
				json: { token },
			}),
		retry: false,
		// The token is used up by accepting; never reload it behind the page.
		staleTime: Number.POSITIVE_INFINITY,
		refetchOnWindowFocus: false,
	});
}

export function acceptInvitation(
	from: { token: string } | { invitationId: string },
) {
	return api<AcceptedInvitation>("/api/invitations/accept", {
		method: "POST",
		json: from,
	});
}
