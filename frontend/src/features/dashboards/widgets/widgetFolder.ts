import { useQuery } from "@tanstack/react-query";
import {
	type FavouriteNode,
	favouritesQueryOptions,
	sharedFavouritesQueryOptions,
} from "#/features/favourites/api";
import { findNode } from "#/features/favourites/tree";

/** The folder a widget's settings point to, as useWidgetFolder finds it. */
export type WidgetFolder = {
	/** False while the folder is still being looked up. */
	loaded: boolean;
	/** The folder with its contents; undefined when it isn't available. */
	folder?: FavouriteNode;
	/** Whether it is a folder of someone else, shared with the user. */
	shared: boolean;
	/** The user's own tree, once loaded. */
	own?: FavouriteNode;
};

/**
 * Looks up a folder for a favourites widget of the signed-in user: in their
 * own tree, or else among the folders shared with them.
 */
export function useWidgetFolder(
	folderId: string,
	enabled = true,
): WidgetFolder {
	const own = useQuery({ ...favouritesQueryOptions, enabled });
	const found = own.data ? findNode(own.data, folderId) : undefined;
	const lookShared =
		enabled && !!own.data && folderId !== "" && found?.kind !== "folder";
	const shared = useQuery({
		...sharedFavouritesQueryOptions(folderId),
		enabled: lookShared,
	});
	if (!own.data) return { loaded: false, shared: false };
	if (found?.kind === "folder") {
		return { loaded: true, folder: found, shared: false, own: own.data };
	}
	if (!lookShared) return { loaded: true, shared: false, own: own.data };
	if (shared.isPending) return { loaded: false, shared: false, own: own.data };
	return {
		loaded: true,
		folder: shared.data?.node,
		shared: !!shared.data,
		own: own.data,
	};
}
