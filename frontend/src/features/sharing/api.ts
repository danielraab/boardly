import { queryOptions } from "@tanstack/react-query";
import type { SentInvitation } from "#/features/groups/api";
import type { NoteIcon } from "#/features/notes/api";
import type { NoteColour } from "#/features/notes/colours";
import { api } from "#/lib/api";

/** What a share allows. */
export type ShareLevel = "read" | "edit";

/**
 * What can be shared: a dashboard, a favourite folder, a note, a note
 * category or a todo project.
 */
export type ShareKind =
	| "dashboard"
	| "folder"
	| "note"
	| "category"
	| "project";

/** An entry of an access list: `user` or `group` is set. */
export type Share = {
	id: string;
	level: ShareLevel;
	user?: { id: string; slug: string; name: string | null };
	group?: { id: string; name: string };
};

export type ShareList = { shares: Share[]; invitations: SentInvitation[] };

export type SharedDashboard = {
	ownerSlug: string;
	ownerName: string;
	slug: string;
	title: string;
	level: ShareLevel;
};

/** A favourite folder of someone else shared with the user. */
export type SharedFolder = {
	id: string;
	name: string;
	ownerSlug: string;
	ownerName: string;
	level: ShareLevel;
};

/** A note category of someone else shared with the user. */
export type SharedCategory = {
	id: string;
	title: string;
	icon: NoteIcon | null;
	color: NoteColour | null;
	ownerSlug: string;
	ownerName: string;
	level: ShareLevel;
};

/** A note of someone else shared with the user. */
export type SharedNote = {
	id: string;
	title: string | null;
	/** The first line of text, cut to 80 characters, or null without text. */
	firstLine: string | null;
	ownerSlug: string;
	ownerName: string;
	level: ShareLevel;
};

/** A todo project of someone else shared with the user. */
export type SharedProject = {
	id: string;
	title: string;
	color: NoteColour | null;
	ownerSlug: string;
	ownerName: string;
	level: ShareLevel;
};

export type SharedWithMe = {
	dashboards: SharedDashboard[];
	folders: SharedFolder[];
	/** Missing from servers before category sharing. */
	categories?: SharedCategory[];
	/** Missing from servers before note sharing. */
	notes?: SharedNote[];
	/** Missing from servers before todo sharing. */
	projects?: SharedProject[];
};

export const sharesQueryKey = ["shares"] as const;
export const sharedWithMeQueryKey = ["shared-with-me"] as const;

function sharesPath(kind: ShareKind, id: string) {
	return `/api/shares/${kind}/${encodeURIComponent(id)}`;
}

export function sharesQueryOptions(kind: ShareKind, id: string) {
	return queryOptions({
		queryKey: [...sharesQueryKey, kind, id],
		queryFn: () => api<ShareList>(sharesPath(kind, id)),
	});
}

export const sharedWithMeQueryOptions = queryOptions({
	queryKey: sharedWithMeQueryKey,
	queryFn: () => api<SharedWithMe>("/api/shared-with-me"),
});

export function shareWithGroup(
	kind: ShareKind,
	id: string,
	groupId: string,
	level: ShareLevel,
) {
	return api<Share>(sharesPath(kind, id), {
		method: "POST",
		json: { groupId, level },
	});
}

export function setShareLevel(
	kind: ShareKind,
	id: string,
	shareId: string,
	level: ShareLevel,
) {
	return api<Share>(`${sharesPath(kind, id)}/${encodeURIComponent(shareId)}`, {
		method: "PATCH",
		json: { level },
	});
}

export function removeShare(kind: ShareKind, id: string, shareId: string) {
	return api<void>(`${sharesPath(kind, id)}/${encodeURIComponent(shareId)}`, {
		method: "DELETE",
	});
}

export function invite(
	kind: ShareKind,
	id: string,
	email: string,
	level: ShareLevel,
	locale: string | undefined,
) {
	return api<SentInvitation>(`${sharesPath(kind, id)}/invitations`, {
		method: "POST",
		json: { email, level, locale },
	});
}

export function revokeInvitation(
	kind: ShareKind,
	id: string,
	invitationId: string,
) {
	return api<void>(
		`${sharesPath(kind, id)}/invitations/${encodeURIComponent(invitationId)}`,
		{ method: "DELETE" },
	);
}
