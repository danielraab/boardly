import { queryOptions } from "@tanstack/react-query";
import { api } from "#/lib/api";

export type AppTokenApp = "karakeep" | "linkwarden" | "memos" | "caldav";

/** The apps' product names, which aren't translated. */
export const appNames: Record<AppTokenApp, string> = {
	karakeep: "Karakeep",
	linkwarden: "Linkwarden",
	memos: "Memos",
	caldav: "CalDAV",
};

/** Whether tokens for app have a root folder; Memos and CalDAV have no bookmarks. */
export const appHasRoot = (app: AppTokenApp) =>
	app !== "memos" && app !== "caldav";

/** Whether tokens for app see todo projects, and so have a root project. */
export const appHasProjects = (app: AppTokenApp) => app === "caldav";

/** Whether tokens for app see notes, and so have a root category. */
export const appHasNotes = (app: AppTokenApp) =>
	app === "karakeep" || app === "memos";

export type AppTokenStatus = "active" | "expired" | "revoked";

/** Which notes a token sees: all, a root category with its subcategories, or none. */
export type NoteScope = "all" | "category" | "none";

/** An app token as the server lists it; the secret is never part of it. */
export type AppToken = {
	id: string;
	name: string;
	app: AppTokenApp;
	/** The first 12 characters of the secret. */
	prefix: string;
	/** null once the root folder was deleted, and always for Memos. */
	rootId: string | null;
	noteScope: NoteScope;
	/** The root category for the scope "category", null once it was deleted. */
	rootCategoryId: string | null;
	/** CalDAV: the root project, null for all projects or once it was deleted. */
	rootProjectId: string | null;
	/**
	 * Karakeep and Memos: the app also reaches the notes shared with the user;
	 * CalDAV: the projects and notes shared with the user.
	 */
	includeShared: boolean;
	createdAt: string;
	lastUsedAt: string | null;
	expiresAt: string | null;
	revokedAt: string | null;
	status: AppTokenStatus;
};

/** A token just created, with its secret, which is only returned this once. */
export type CreatedAppToken = AppToken & { secret: string };

export type NewAppToken = {
	name: string;
	app: AppTokenApp;
	/** Left out for Memos, which has no root folder. */
	rootId?: string;
	/** Karakeep and Memos only: a root category, or null for all notes. */
	rootCategoryId?: string | null;
	/** CalDAV only: a root project, or null for all projects. */
	rootProjectId?: string | null;
	/** CalDAV only: which notes the app sees; "category" needs rootCategoryId. */
	noteScope?: NoteScope;
	/** Karakeep, Memos and CalDAV only: also reach what is shared with the user. */
	includeShared?: boolean;
	/** RFC 3339, or null for no expiry. */
	expiresAt: string | null;
};

export const appTokensQueryKey = ["app-tokens"] as const;

export const appTokensQueryOptions = queryOptions({
	queryKey: appTokensQueryKey,
	queryFn: () => api<AppToken[]>("/api/app-tokens"),
});

export function createAppToken(token: NewAppToken) {
	return api<CreatedAppToken>("/api/app-tokens", {
		method: "POST",
		json: token,
	});
}

/** What can be changed on an active token; rootCategoryId null is all notes. */
export type AppTokenPatch = {
	rootId?: string;
	rootCategoryId?: string | null;
	/** CalDAV: null is all projects. */
	rootProjectId?: string | null;
	/** CalDAV: "category" needs rootCategoryId. */
	noteScope?: NoteScope;
	includeShared?: boolean;
};

export function updateAppToken(id: string, patch: AppTokenPatch) {
	return api<AppToken>(`/api/app-tokens/${encodeURIComponent(id)}`, {
		method: "PATCH",
		json: patch,
	});
}

export function revokeAppToken(id: string) {
	return api<AppToken>(`/api/app-tokens/${encodeURIComponent(id)}/revoke`, {
		method: "POST",
	});
}

export function deleteAppToken(id: string) {
	return api<void>(`/api/app-tokens/${encodeURIComponent(id)}`, {
		method: "DELETE",
	});
}

/**
 * The address to enter in the app, which calls `<address>/api/v1/…`, or for
 * CalDAV the address where clients find the calendars.
 */
export function serverAddress(app: AppTokenApp) {
	if (app === "caldav") return `${window.location.origin}/dav/`;
	return `${window.location.origin}/api/${app}`;
}
