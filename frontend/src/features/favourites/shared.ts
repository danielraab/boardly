import { createContext } from "react";
import type { ShareLevel } from "#/features/sharing/api";
import type { FavouriteNode } from "./api";

/**
 * The ID of the shared folder the favourites page shows, so tag suggestions
 * come from inside it; undefined in the user's own tree.
 */
export const SharedFolderContext = createContext<string | undefined>(undefined);

/** What the user may do with the nodes of a tree. */
export type Permissions = {
	/** Whether the user may add nodes to the folder. */
	canAdd: (folder: FavouriteNode) => boolean;
	/** Whether the user may change, move or delete the node. */
	canChange: (node: FavouriteNode) => boolean;
};

/** Everything is allowed in the user's own tree. */
export const ownerPermissions: Permissions = {
	canAdd: () => true,
	canChange: () => true,
};

/**
 * The permissions in a shared folder, from the user's level on it and the
 * higher levels the listing marks on folders below it. Adding needs `edit` on
 * the folder; changing, moving or deleting a node needs `edit` on its parent,
 * so the shared folder itself, and a folder whose level is only higher than
 * its parent's, stay as they are.
 */
export function sharedPermissions(
	root: FavouriteNode,
	rootLevel: ShareLevel,
): Permissions {
	const editable = new Set<string>();
	const changeable = new Set<string>();
	const visit = (folder: FavouriteNode, inherited: ShareLevel) => {
		const level = folder.level === "edit" ? "edit" : inherited;
		if (level !== "edit") {
			for (const child of folder.children ?? []) {
				if (child.kind === "folder") visit(child, level);
			}
			return;
		}
		editable.add(folder.id);
		for (const child of folder.children ?? []) {
			changeable.add(child.id);
			if (child.kind === "folder") visit(child, level);
		}
	};
	visit(root, rootLevel);
	return {
		canAdd: (folder) => editable.has(folder.id),
		canChange: (node) => changeable.has(node.id),
	};
}
