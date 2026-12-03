import { AlertDialog } from "@base-ui/react/alert-dialog";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { dangerButton, secondaryButton } from "#/components/buttonStyles";
import { dialogBackdrop, dialogPopup } from "#/components/dialogStyles";
import {
	appTokensQueryKey,
	appTokensQueryOptions,
} from "#/features/settings/appTokens/api";
import {
	sharedWithMeQueryKey,
	sharesQueryOptions,
} from "#/features/sharing/api";
import { ApiError } from "#/lib/api";
import {
	deleteCategory,
	isOwnCategory,
	type Note,
	type NoteCategory,
	noteCategoriesQueryKey,
	notesQueryKey,
} from "../api";

/**
 * Confirms deleting a category, saying how many of its notes move to its
 * parent category, or become uncategorized without one, that its
 * subcategories move up, how many connected apps rooted at it are revoked
 * and, when it has shares or open invitations, that sharing it ends. For a
 * category of someone else, a refusal because it is in use is explained.
 * categories holds the user's own and the shared ones. onDeleted runs after
 * the category is gone.
 */
export function DeleteCategoryDialog({
	category,
	categories,
	notes,
	onClose,
	onDeleted,
}: {
	category: NoteCategory | null;
	categories: NoteCategory[];
	notes: Note[];
	onClose: () => void;
	onDeleted: (category: NoteCategory) => void;
}) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	// Only the owner sees the tokens and shares; others can't delete a
	// category that has them.
	const own = category !== null && isOwnCategory(category);
	// Active app tokens rooted at the category are revoked by the delete.
	const tokens = useQuery({
		...appTokensQueryOptions,
		enabled: own,
	});
	// Its shares and open invitations end with it.
	const shares = useQuery({
		...sharesQueryOptions("category", category?.id ?? ""),
		enabled: own,
	});
	const remove = useMutation({
		mutationFn: (c: NoteCategory) => deleteCategory(c.id),
		onSuccess: (_, c) => {
			void queryClient.invalidateQueries({ queryKey: noteCategoriesQueryKey });
			void queryClient.invalidateQueries({ queryKey: notesQueryKey });
			void queryClient.invalidateQueries({ queryKey: appTokensQueryKey });
			void queryClient.invalidateQueries({ queryKey: sharedWithMeQueryKey });
			onDeleted(c);
			onClose();
		},
	});
	const noteCount = category
		? notes.filter((n) => n.categoryId === category.id).length
		: 0;
	const parent = category?.parentId
		? categories.find((c) => c.id === category.parentId)
		: undefined;
	const inUse =
		remove.error instanceof ApiError && remove.error.code === "category_in_use";
	const subcategories = category
		? categories.filter((c) => c.parentId === category.id).length
		: 0;
	const sharingEnds =
		own &&
		(category.shared === true ||
			(shares.data?.shares.length ?? 0) > 0 ||
			(shares.data?.invitations.length ?? 0) > 0);
	const affectedApps = (own ? (tokens.data ?? []) : []).filter(
		(token) =>
			token.status === "active" &&
			token.noteScope === "category" &&
			token.rootCategoryId === category?.id,
	).length;

	return (
		<AlertDialog.Root
			open={category !== null}
			onOpenChange={(open) => {
				if (!open) {
					remove.reset();
					onClose();
				}
			}}
		>
			<AlertDialog.Portal>
				<AlertDialog.Backdrop className={dialogBackdrop} />
				<AlertDialog.Popup className={dialogPopup}>
					{category && (
						<>
							<AlertDialog.Title className="text-lg font-semibold">
								{t("notes.categories.deleteDialog.title")}
							</AlertDialog.Title>
							<AlertDialog.Description className="mt-1 space-y-1 text-sm text-muted">
								<span className="block">
									{t("notes.categories.deleteDialog.text", {
										title: category.title,
									})}
								</span>
								{noteCount > 0 && (
									<span className="block">
										{parent
											? t("notes.categories.deleteDialog.notesToParent", {
													count: noteCount,
													parent: parent.title,
												})
											: t("notes.categories.deleteDialog.notes", {
													count: noteCount,
												})}
									</span>
								)}
								{subcategories > 0 && (
									<span className="block">
										{t("notes.categories.deleteDialog.subcategories", {
											count: subcategories,
										})}
									</span>
								)}
								{sharingEnds && (
									<span className="block">
										{t("notes.categories.deleteDialog.sharingEnds", {
											title: category.title,
										})}
									</span>
								)}
							</AlertDialog.Description>
							{affectedApps > 0 && (
								<p className="mt-4 rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 text-sm">
									{t("notes.categories.deleteDialog.appsWarning", {
										count: affectedApps,
									})}
								</p>
							)}
							{remove.isError && (
								<p role="alert" className="mt-3 text-sm text-danger">
									{inUse
										? t("notes.categories.deleteDialog.inUse")
										: t("common.genericError")}
								</p>
							)}
							<div className="mt-6 flex justify-end gap-3">
								<AlertDialog.Close className={secondaryButton}>
									{t("notes.categories.deleteDialog.cancel")}
								</AlertDialog.Close>
								<button
									type="button"
									className={dangerButton}
									disabled={remove.isPending || inUse}
									onClick={() => remove.mutate(category)}
								>
									{t("notes.categories.deleteDialog.confirm")}
								</button>
							</div>
						</>
					)}
				</AlertDialog.Popup>
			</AlertDialog.Portal>
		</AlertDialog.Root>
	);
}
