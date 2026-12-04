import { Menu } from "@base-ui/react/menu";
import { Check, FolderPlus } from "lucide-react";
import { useTranslation } from "react-i18next";
import { ChosenIcon } from "#/components/icons/ChosenIcon";
import { menuItem, menuPopup } from "#/components/menuStyles";
import { type NoteCategory, ownCategories } from "../api";
import type { NoteColour } from "../colours";
import { noteBackground } from "../colours";
import { iconProps } from "../noteIcon";
import { buildTree, categoryPath, flatten, sharedCategoryScope } from "./tree";

/** The value of the picker for "No category". */
const noCategory = "";

/** The look of a category badge, on the category's colour. */
const badgeClass = (color: NoteColour | null) =>
	`inline-flex max-w-full items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium text-ink ${color ? "" : "border border-line bg-surface"}`;

/** The parts of a category a read-only badge shows. */
export type ShownCategory = Pick<NoteCategory, "title" | "icon" | "color">;

/** A category badge that only shows the category, with tooltip as its title. */
export function ReadOnlyCategoryBadge({
	category,
	tooltip,
}: {
	category: ShownCategory;
	tooltip: string;
}) {
	return (
		<span
			title={tooltip}
			className={badgeClass(category.color)}
			style={{ background: noteBackground(category.color) }}
		>
			{category.icon && (
				<ChosenIcon {...iconProps(category.icon)} className="size-3.5" />
			)}
			<span className="truncate">{category.title}</span>
		</span>
	);
}

/**
 * The category badge of a note: for the user's own note one that changes the
 * category; for a note in a category shared with them the category with its
 * path from the topmost shared category, changeable only within what they
 * may edit and never to "No category"; for a note in a category they have
 * no access to only its title. categories holds the user's own and the
 * shared ones.
 */
export function NoteCategoryBadge({
	own,
	categoryId,
	categoryTitle,
	categories,
	onChange,
	showAdd = false,
	disabled = false,
}: {
	own: boolean;
	categoryId: string | null;
	categoryTitle?: string | null;
	categories: NoteCategory[];
	onChange: (categoryId: string | null) => void;
	showAdd?: boolean;
	disabled?: boolean;
}) {
	if (own) {
		return (
			<CategoryBadge
				categoryId={categoryId}
				categories={ownCategories(categories)}
				onChange={onChange}
				showAdd={showAdd}
				disabled={disabled}
			/>
		);
	}
	const shared = sharedCategoryScope(categories, categoryId);
	if (shared?.canMove) {
		return (
			<CategoryBadge
				categoryId={categoryId}
				categories={shared.scope}
				options={shared.options}
				allowNone={false}
				onChange={onChange}
				disabled={disabled}
			/>
		);
	}
	if (shared) {
		return (
			<ReadOnlyCategoryBadge
				category={shared.category}
				tooltip={categoryPath(shared.scope, shared.category.id).join(" › ")}
			/>
		);
	}
	if (!categoryTitle) return null;
	return (
		<ReadOnlyCategoryBadge
			category={{ title: categoryTitle, icon: null, color: null }}
			tooltip={categoryTitle}
		/>
	);
}

/**
 * A note's category as a badge that opens a picker for another category.
 * Without a category it shows nothing, or with showAdd an "Add category"
 * button that opens the same picker. The picker offers options, by default
 * every category, and "No category" unless allowNone is false.
 */
export function CategoryBadge({
	categoryId,
	categories,
	options: choices = categories,
	allowNone = true,
	onChange,
	showAdd = false,
	disabled = false,
}: {
	categoryId: string | null;
	categories: NoteCategory[];
	options?: NoteCategory[];
	allowNone?: boolean;
	onChange: (categoryId: string | null) => void;
	showAdd?: boolean;
	disabled?: boolean;
}) {
	const { t, i18n } = useTranslation();
	const category = categories.find((c) => c.id === categoryId) ?? null;
	if (!category && !showAdd) return null;
	const path = category
		? categoryPath(categories, category.id).join(" › ")
		: "";
	const options = flatten(buildTree(choices, i18n.language));

	return (
		<Menu.Root>
			{category ? (
				<Menu.Trigger
					disabled={disabled}
					title={path}
					aria-label={t("notes.categories.badge.change", { path })}
					className={`${badgeClass(category.color)} relative hover:ring-1 hover:ring-ink/40 disabled:opacity-60 data-[popup-open]:ring-2 data-[popup-open]:ring-ink`}
					style={{ background: noteBackground(category.color) }}
				>
					{category.icon && (
						<ChosenIcon {...iconProps(category.icon)} className="size-3.5" />
					)}
					<span className="truncate">{category.title}</span>
				</Menu.Trigger>
			) : (
				<Menu.Trigger
					disabled={disabled}
					className="inline-flex items-center gap-1.5 rounded-full border border-dashed border-line px-2.5 py-0.5 text-xs font-medium text-muted hover:text-ink disabled:opacity-60"
				>
					<FolderPlus className="size-3.5" aria-hidden />
					{t("notes.categories.badge.add")}
				</Menu.Trigger>
			)}
			<Menu.Portal>
				<Menu.Positioner align="start" sideOffset={6} className="z-50">
					<Menu.Popup
						className={`${menuPopup} max-h-80 max-w-[calc(100vw-2rem)] overflow-auto`}
						aria-label={t("notes.categories.badge.picker")}
					>
						<Menu.RadioGroup
							value={categoryId ?? noCategory}
							onValueChange={(value: string) =>
								onChange(value === noCategory ? null : value)
							}
						>
							{[
								...(allowNone
									? [
											{
												id: noCategory,
												title: t("notes.categories.badge.none"),
												depth: 0,
												icon: null,
											},
										]
									: []),
								...options.map((o) => ({
									id: o.category.id,
									title: o.category.title,
									depth: o.depth,
									icon: o.category.icon,
								})),
							].map((option) => (
								<Menu.RadioItem
									key={option.id}
									value={option.id}
									closeOnClick
									className={menuItem}
									style={{ paddingLeft: `${0.75 + option.depth}rem` }}
								>
									<span className="flex size-4 shrink-0 items-center">
										<Menu.RadioItemIndicator>
											<Check className="size-4" aria-hidden />
										</Menu.RadioItemIndicator>
									</span>
									{option.icon && (
										<ChosenIcon
											{...iconProps(option.icon)}
											className="size-4"
										/>
									)}
									<span className="truncate">{option.title}</span>
								</Menu.RadioItem>
							))}
						</Menu.RadioGroup>
					</Menu.Popup>
				</Menu.Positioner>
			</Menu.Portal>
		</Menu.Root>
	);
}
