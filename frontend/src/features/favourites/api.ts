import { queryOptions } from "@tanstack/react-query";
import type { ShareLevel } from "#/features/sharing/api";
import { api } from "#/lib/api";

/** A folder or link of the favourites tree. The root folder has no title. */
export type FavouriteNode = {
	id: string;
	kind: "folder" | "link";
	title: string | null;
	url?: string;
	tags?: string[];
	children?: FavouriteNode[];
	/** The favicon of a link's origin, when the server knows one. */
	iconImageId?: string;
	/** A link's description, fetched from its page or set by the user. */
	description?: string;
	/** A link's preview image, fetched from its page or sent by an app. */
	previewImageId?: string;
	/** When the node was created, as RFC 3339; set in the owner's tree. */
	createdAt?: string;
	/** Who added the node, when that isn't the tree's owner. */
	createdBy?: Person;
	/** In a shared folder: the user's level, where it is higher than above. */
	level?: ShareLevel;
	/** In the own tree: the folder is shared with someone. */
	shared?: boolean;
};

/** A user as others see them. */
export type Person = { id: string; slug: string; name: string | null };

/** What a person may do in a folder: read, edit, or everything as its owner. */
export type NodeLevel = ShareLevel | "owner";

/** A folder of someone else shared with the user, with everything below it. */
export type SharedFavourites = {
	node: FavouriteNode;
	owner: Person;
	level: ShareLevel;
};

export type Tag = { id: string; name: string };

export type DeleteMode = "delete" | "move";

export const favouritesQueryKey = ["favourites"] as const;

export const favouritesQueryOptions = queryOptions({
	queryKey: favouritesQueryKey,
	queryFn: () => api<FavouriteNode>("/api/favourites"),
});

export function sharedFavouritesQueryKey(id: string) {
	return [...favouritesQueryKey, "shared", id] as const;
}

/** The shared folder id with its contents, owner and the user's level. */
export function sharedFavouritesQueryOptions(id: string) {
	return queryOptions({
		queryKey: sharedFavouritesQueryKey(id),
		queryFn: () =>
			api<SharedFavourites>(`/api/favourites?shared=${encodeURIComponent(id)}`),
		retry: false,
	});
}

export type NewFavourite =
	| { parentId: string; kind: "folder"; title: string }
	| {
			parentId: string;
			kind: "link";
			url: string;
			title: string;
			tags: string[];
	  };

export function createFavourite(node: NewFavourite) {
	return api<FavouriteNode>("/api/favourites", { method: "POST", json: node });
}

export function updateFavourite(
	id: string,
	patch: {
		title?: string;
		url?: string;
		tags?: string[];
		description?: string;
		removePreview?: true;
	},
) {
	return api<FavouriteNode>(`/api/favourites/${encodeURIComponent(id)}`, {
		method: "PATCH",
		json: patch,
	});
}

export function moveFavourite(id: string, parentId: string, position: number) {
	return api<void>(`/api/favourites/${encodeURIComponent(id)}/move`, {
		method: "POST",
		json: { parentId, position },
	});
}

export function deleteFavourite(id: string, mode?: DeleteMode) {
	const query = mode ? `?children=${mode}` : "";
	return api<void>(`/api/favourites/${encodeURIComponent(id)}${query}`, {
		method: "DELETE",
	});
}

/** Fetches the favicon of the URL's site again, also after a failed fetch. */
export function refreshFavicon(url: string) {
	return api<{ id: string }>("/api/favicons/refresh", {
		method: "POST",
		json: { url },
	});
}

/** The most nodes one bulk request takes. */
export const MAX_BULK = 1000;

export type BulkOp =
	| { action: "delete"; ids: string[] }
	| {
			action: "addTags" | "removeTags" | "setTags";
			ids: string[];
			tags: string[];
	  }
	| { action: "move"; ids: string[]; parentId: string };

/** Applies one action to many nodes, all or nothing. keepalive lets it finish while the page unloads. */
export function bulkFavourites(op: BulkOp, keepalive = false) {
	return api<void>("/api/favourites/bulk", {
		method: "POST",
		json: op,
		keepalive,
	});
}

function sharedParam(shared: string | undefined) {
	return shared ? `&shared=${encodeURIComponent(shared)}` : "";
}

/** Tags starting with prefix; with shared, only those inside that folder. */
export function suggestTags(prefix: string, shared?: string) {
	return api<Tag[]>(
		`/api/tags?q=${encodeURIComponent(prefix)}${sharedParam(shared)}`,
	);
}

/** A tag with how many links have it. */
export type TagUsage = Tag & { linkCount: number };

export const tagUsageQueryKey = ["tagUsage"] as const;

/** All tags with their link counts; with shared, those inside that folder. */
export function listTags(shared?: string) {
	return api<TagUsage[]>(`/api/tags?all=true${sharedParam(shared)}`);
}

/** Renames a tag; with merge, a name another tag has merges this tag into it. */
export function renameTag(id: string, name: string, merge = false) {
	return api<Tag>(`/api/tags/${encodeURIComponent(id)}`, {
		method: "PATCH",
		json: merge ? { name, merge } : { name },
	});
}

export function deleteTag(id: string) {
	return api<void>(`/api/tags/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/** Why the last capture of an offline copy got nothing. */
export type OfflineReason =
	| "fetch_failed"
	| "blocked_address"
	| "too_large"
	| "not_html"
	| "no_content";

/** The state of a link's offline copy, for its owner only. */
export type OfflineCopy = {
	status: "none" | "pending" | "ready" | "failed";
	/** When the parts were captured, as RFC 3339; null before the first capture. */
	capturedAt: string | null;
	title: string | null;
	hasArticle: boolean;
	hasScreenshot: boolean;
	error: OfflineReason | null;
};

/** How often a pending offline copy is checked, in milliseconds. */
export const offlinePollInterval = 3000;

function offlinePath(id: string) {
	return `/api/favourites/${encodeURIComponent(id)}/offline`;
}

export function offlineCopyQueryKey(id: string) {
	return ["favourites", id, "offline"] as const;
}

/** The offline copy of the link id, checked again while it is pending. */
export function offlineCopyQueryOptions(id: string) {
	return queryOptions({
		queryKey: offlineCopyQueryKey(id),
		queryFn: () => api<OfflineCopy>(offlinePath(id)),
		refetchInterval: (query) =>
			query.state.data?.status === "pending" ? offlinePollInterval : false,
	});
}

/** Queues a new capture of the link's offline copy. */
export function refreshOfflineCopy(id: string) {
	return api<OfflineCopy>(offlinePath(id), { method: "POST" });
}

/**
 * The URL of a part of the link's offline copy. The capture time makes a
 * new capture a new URL, so the browser doesn't show the old part.
 */
export function offlinePartUrl(
	id: string,
	part: "article" | "screenshot",
	capturedAt: string | null,
) {
	const version = capturedAt ? `?v=${encodeURIComponent(capturedAt)}` : "";
	return `${offlinePath(id)}/${part}${version}`;
}
