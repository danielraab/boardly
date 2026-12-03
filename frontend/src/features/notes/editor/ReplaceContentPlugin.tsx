import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext";
import { $dfs } from "@lexical/utils";
import {
	$getRoot,
	$getSelection,
	$isElementNode,
	$isRangeSelection,
	$isTextNode,
	HISTORY_MERGE_TAG,
	type LexicalNode,
	type PointType,
} from "lexical";
import { useEffect } from "react";
import { $docToLexical } from "../document/lexical";
import type { NoteDoc } from "../document/types";

/** Content that replaces the editor's; a new object replaces it again. */
export type Replacement = { doc: NoteDoc };

/** Where a point of the selection is: in which top-level block, how far in. */
type Spot = { index: number; text: string; type: string; offset: number };

/** The top-level node that contains node. */
function topLevel(node: LexicalNode): LexicalNode {
	return node.getTopLevelElement() ?? node;
}

/** The text before point within its top-level block, as a character count. */
function $spot(point: PointType): Spot | null {
	const node = point.getNode();
	const top = topLevel(node);
	let offset = 0;
	if ($isTextNode(node)) {
		for (const { node: n } of $dfs(top)) {
			if (n.is(node)) break;
			if ($isTextNode(n)) offset += n.getTextContentSize();
		}
		offset += point.offset;
	} else if (!node.is(top)) {
		offset = node.getTextContentSize();
	}
	return {
		index: top.getIndexWithinParent(),
		text: top.getTextContent(),
		type: top.getType(),
		offset,
	};
}

/**
 * Sets point to spot in the new content: at the same place when its block is
 * unchanged, otherwise at the end of the block at the same position, or of
 * the content.
 */
function $restore(point: PointType, spot: Spot) {
	const root = $getRoot();
	const top = root.getChildAtIndex(spot.index) ?? root.getLastChild();
	if (!top) return;
	const same =
		top.getTextContent() === spot.text && top.getType() === spot.type;
	if (same) {
		let left = spot.offset;
		for (const { node } of $dfs(top)) {
			if (!$isTextNode(node)) continue;
			const size = node.getTextContentSize();
			if (left <= size) {
				point.set(node.getKey(), left, "text");
				return;
			}
			left -= size;
		}
	}
	const last = $dfs(top)
		.map(({ node }) => node)
		.filter($isTextNode)
		.at(-1);
	if (last) point.set(last.getKey(), last.getTextContentSize(), "text");
	else if ($isElementNode(top))
		point.set(top.getKey(), top.getChildrenSize(), "element");
}

/**
 * Replaces the editor's content with replacement.doc whenever replacement
 * changes, keeping the cursor and selection where the blocks that hold them
 * are unchanged. The change isn't reported as an edit.
 */
export function ReplaceContentPlugin({
	replacement,
}: {
	replacement?: Replacement;
}) {
	const [editor] = useLexicalComposerContext();
	useEffect(() => {
		if (!replacement) return;
		editor.update(
			() => {
				const selection = $getSelection();
				const anchor = $isRangeSelection(selection)
					? $spot(selection.anchor)
					: null;
				const focus = $isRangeSelection(selection)
					? $spot(selection.focus)
					: null;
				$docToLexical(replacement.doc);
				if (!anchor || !focus) return;
				const next = $getRoot().selectStart();
				$restore(next.anchor, anchor);
				$restore(next.focus, focus);
			},
			{ tag: HISTORY_MERGE_TAG, discrete: true },
		);
	}, [editor, replacement]);
	return null;
}
