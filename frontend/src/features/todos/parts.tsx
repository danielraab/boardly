import { Menu } from "@base-ui/react/menu";
import { Popover } from "@base-ui/react/popover";
import {
	Calendar,
	CalendarX2,
	Check,
	Flag,
	Repeat,
	Sofa,
	Sun,
	Sunrise,
} from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { menuItem, menuPopup } from "#/components/menuStyles";
import { type Due, type Priority, priorities } from "./api";
import { addDays, browserZone, dueLabel, nextMonday, todayIn } from "./due";

/** The text colour of each priority, for rings and flags. */
export const priorityText: Record<Priority, string> = {
	urgent: "text-danger",
	high: "text-priority-high",
	normal: "text-muted",
	low: "text-accent",
};

/**
 * The round checkbox of a todo, its ring in the priority's colour. Ticking
 * fills it and draws the check.
 */
export function TodoCheckbox({
	checked,
	priority,
	label,
	onChange,
	disabled,
	title,
	boxClass = "size-[1.375rem]",
	checkClass = "size-3",
}: {
	checked: boolean;
	priority: Priority;
	label: string;
	onChange: (checked: boolean) => void;
	disabled?: boolean;
	/** A tooltip, such as why the checkbox is disabled. */
	title?: string;
	/** The size of the circle and of its check, for smaller or larger rows. */
	boxClass?: string;
	checkClass?: string;
}) {
	const ring = priority === "normal" ? "text-line" : priorityText[priority];
	return (
		<label
			title={title}
			className={`relative inline-flex ${boxClass} shrink-0 items-center justify-center rounded-full ${disabled ? "cursor-not-allowed" : "cursor-pointer"} ${ring}`}
		>
			<input
				type="checkbox"
				checked={checked}
				disabled={disabled}
				aria-label={label}
				onChange={(e) => onChange(e.target.checked)}
				onClick={(e) => e.stopPropagation()}
				className="peer absolute inset-0 size-full cursor-pointer appearance-none rounded-full border-[1.5px] border-current bg-current/10 outline-offset-2 transition-colors duration-150 checked:bg-current disabled:cursor-not-allowed motion-reduce:transition-none"
			/>
			<Check
				aria-hidden
				strokeWidth={3}
				className={`pointer-events-none relative ${checkClass} text-current opacity-0 transition-opacity duration-150 peer-hover:opacity-60 peer-checked:text-paper peer-checked:opacity-100 motion-reduce:transition-none`}
			/>
		</label>
	);
}

/**
 * Marks a todo that repeats in a CalDAV client, next to its title. Its
 * checkbox is disabled with the tooltip of repeatsTooltip.
 */
export function RepeatsIcon({ className = "" }: { className?: string }) {
	const { t } = useTranslation();
	return (
		<span
			className={`inline-flex items-center align-[-0.125em] text-muted ${className}`}
			title={t("todos.repeats")}
		>
			<Repeat className="size-3.5" aria-hidden />
			<span className="sr-only">{t("todos.repeats")}</span>
		</span>
	);
}

/** A due date as the rows show it, red when overdue. */
export function DueText({
	due,
	done = false,
	className = "",
}: {
	due: Due;
	done?: boolean;
	className?: string;
}) {
	const { t, i18n } = useTranslation();
	const label = dueLabel(due, { language: i18n.language });
	const day = label.relative ? t(`todos.due.${label.relative}`) : label.day;
	const text = label.time ? `${day} ${label.time}` : day;
	const tone =
		label.overdue && !done
			? "text-danger"
			: label.relative === "today" && !done
				? "text-success"
				: "text-muted";
	return (
		<span
			className={`inline-flex items-center gap-1 ${tone} ${className}`}
			title={label.original ?? undefined}
		>
			<Calendar className="size-3.5" aria-hidden />
			<span>
				{text}
				{label.overdue && !done && (
					<span className="sr-only">, {t("todos.due.overdue")}</span>
				)}
			</span>
			{label.original && <span className="sr-only">({label.original})</span>}
		</span>
	);
}

/**
 * Picks a due date: today, tomorrow, Monday of next week, a date and an
 * optional time (saved with the browser's zone), or none.
 */
export function DuePicker({
	value,
	onChange,
	triggerClassName,
	disabled,
}: {
	value: Due | null;
	onChange: (due: Due | null) => void;
	triggerClassName: string;
	disabled?: boolean;
}) {
	const { t } = useTranslation();
	const [open, setOpen] = useState(false);
	const zone = browserZone();
	const today = todayIn(zone);
	const [date, setDate] = useState(value?.date ?? "");
	const [time, setTime] = useState(value?.time ?? "");
	const pick = (d: string | null, tm = time) => {
		if (!d) onChange(null);
		else
			onChange({
				date: d,
				time: tm || null,
				timeZone: tm ? zone : null,
			});
		setOpen(false);
	};
	const quick = [
		{ key: "today", date: today, icon: Sun },
		{ key: "tomorrow", date: addDays(today, 1), icon: Sunrise },
		{ key: "nextWeek", date: nextMonday(today), icon: Sofa },
	] as const;
	return (
		<Popover.Root
			open={open}
			onOpenChange={(next) => {
				setOpen(next);
				if (next) {
					setDate(value?.date ?? "");
					setTime(value?.time ?? "");
				}
			}}
		>
			<Popover.Trigger
				className={triggerClassName}
				disabled={disabled}
				aria-label={t("todos.due.button")}
			>
				{value ? (
					<DueText due={value} />
				) : (
					<>
						<Calendar className="size-4" aria-hidden />
						<span>{t("todos.due.button")}</span>
					</>
				)}
			</Popover.Trigger>
			<Popover.Portal>
				<Popover.Positioner sideOffset={6} align="start" className="z-50">
					<Popover.Popup className={`${menuPopup} w-64 p-1`}>
						<Popover.Title className="sr-only">
							{t("todos.due.button")}
						</Popover.Title>
						{quick.map(({ key, date: d, icon: Icon }) => (
							<button
								key={key}
								type="button"
								className={`${menuItem} hover:bg-paper`}
								onClick={() => pick(d, value?.time ?? "")}
							>
								<Icon className="size-4 text-muted" aria-hidden />
								<span className="flex-1 text-left">
									{t(`todos.due.${key}`)}
								</span>
							</button>
						))}
						<form
							className="mt-1 space-y-2 border-t border-line px-2 pt-2 pb-1"
							onSubmit={(e) => {
								e.preventDefault();
								if (date) pick(date, time);
							}}
						>
							<label className="block text-xs font-medium text-muted">
								{t("todos.due.date")}
								<input
									type="date"
									value={date}
									onChange={(e) => setDate(e.target.value)}
									className="mt-1 w-full rounded-md border border-line bg-paper/40 px-2 py-1.5 text-sm text-ink"
								/>
							</label>
							<label className="block text-xs font-medium text-muted">
								{t("todos.due.time")}
								<input
									type="time"
									value={time}
									onChange={(e) => setTime(e.target.value)}
									className="mt-1 w-full rounded-md border border-line bg-paper/40 px-2 py-1.5 text-sm text-ink"
								/>
							</label>
							<button
								type="submit"
								disabled={!date}
								className="w-full rounded-md bg-ink px-3 py-1.5 text-sm font-medium text-paper disabled:opacity-40"
							>
								{t("todos.due.apply")}
							</button>
						</form>
						<button
							type="button"
							className={`${menuItem} mt-1 hover:bg-paper`}
							onClick={() => pick(null)}
						>
							<CalendarX2 className="size-4 text-muted" aria-hidden />
							{t("todos.due.none")}
						</button>
					</Popover.Popup>
				</Popover.Positioner>
			</Popover.Portal>
		</Popover.Root>
	);
}

/** Picks one of the four priorities, each with its colour. */
export function PriorityPicker({
	value,
	onChange,
	triggerClassName,
	disabled,
}: {
	value: Priority;
	onChange: (priority: Priority) => void;
	triggerClassName: string;
	disabled?: boolean;
}) {
	const { t } = useTranslation();
	return (
		<Menu.Root>
			<Menu.Trigger
				className={triggerClassName}
				disabled={disabled}
				aria-label={`${t("todos.priority.label")}: ${t(`todos.priority.${value}`)}`}
			>
				<Flag className={`size-4 ${priorityText[value]}`} aria-hidden />
				<span>{t(`todos.priority.${value}`)}</span>
			</Menu.Trigger>
			<Menu.Portal>
				<Menu.Positioner sideOffset={6} align="start" className="z-50">
					<Menu.Popup className={menuPopup}>
						<Menu.RadioGroup
							value={value}
							onValueChange={(p: Priority) => onChange(p)}
						>
							{priorities.map((p) => (
								<Menu.RadioItem
									key={p}
									value={p}
									closeOnClick
									className={menuItem}
								>
									<Flag className={`size-4 ${priorityText[p]}`} aria-hidden />
									<span className="flex-1">{t(`todos.priority.${p}`)}</span>
									<span className="flex size-4 items-center">
										<Menu.RadioItemIndicator>
											<Check className="size-4 text-muted" aria-hidden />
										</Menu.RadioItemIndicator>
									</span>
								</Menu.RadioItem>
							))}
						</Menu.RadioGroup>
					</Menu.Popup>
				</Menu.Positioner>
			</Menu.Portal>
		</Menu.Root>
	);
}
