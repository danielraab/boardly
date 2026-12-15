import { useTranslation } from "react-i18next";
import { CategoryPicker } from "#/features/notes/categories/CategoryPicker";
import type { NoteScope } from "./api";

/** The note scope of a CalDAV token: no notes, all notes, or a root category. */
export type CalDavNotes = { scope: NoteScope; rootCategoryId: string | null };

/** The picker's ID for "All notes", which is never a category ID. */
const ALL = "all-notes";

/**
 * The notes a CalDAV token sees: "No notes" (the empty choice), "All notes",
 * or one of the user's own categories, picked from their tree.
 */
export function NoteScopeField({
	id,
	value,
	onChange,
}: {
	id: string;
	value: CalDavNotes;
	onChange: (value: CalDavNotes) => void;
}) {
	const { t } = useTranslation();
	const picked =
		value.scope === "none"
			? null
			: value.scope === "all"
				? ALL
				: value.rootCategoryId;
	return (
		<div>
			<CategoryPicker
				id={id}
				label={t("settings.apps.form.noteScope")}
				emptyLabel={t("settings.apps.noNotes")}
				extraChoices={[{ id: ALL, title: t("settings.apps.allNotes") }]}
				value={picked}
				onChange={(choice) =>
					onChange(
						choice === null
							? { scope: "none", rootCategoryId: null }
							: choice === ALL
								? { scope: "all", rootCategoryId: null }
								: { scope: "category", rootCategoryId: choice },
					)
				}
			/>
			<p className="mt-1 text-sm text-muted">
				{t("settings.apps.form.noteScopeHint")}
			</p>
		</div>
	);
}
