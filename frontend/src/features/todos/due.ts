import type { Due } from "./api";

/** The browser's time zone. */
export function browserZone(): string {
	return Intl.DateTimeFormat().resolvedOptions().timeZone;
}

/** The wall-clock date (YYYY-MM-DD) and time (HH:MM) of an instant in zone. */
export function wallClock(
	instant: number,
	zone: string,
): { date: string; time: string } {
	const parts = Object.fromEntries(
		new Intl.DateTimeFormat("en-CA", {
			timeZone: zone,
			year: "numeric",
			month: "2-digit",
			day: "2-digit",
			hour: "2-digit",
			minute: "2-digit",
			hourCycle: "h23",
		})
			.formatToParts(new Date(instant))
			.map((p) => [p.type, p.value]),
	);
	return {
		date: `${parts.year}-${parts.month}-${parts.day}`,
		time: `${parts.hour}:${parts.minute}`,
	};
}

const utcOf = (date: string, time = "00:00") => {
	const [y, m, d] = date.split("-").map(Number);
	const [h, mi] = time.split(":").map(Number);
	return Date.UTC(y, m - 1, d, h, mi);
};

/** The instant of a wall-clock date and time in zone. */
export function instantOf(date: string, time: string, zone: string): number {
	const wanted = utcOf(date, time);
	let guess = wanted;
	// Two rounds settle the zone's offset, also next to a change of it.
	for (let i = 0; i < 2; i++) {
		const seen = wallClock(guess, zone);
		guess += wanted - utcOf(seen.date, seen.time);
	}
	return guess;
}

/** Today's date in zone, as YYYY-MM-DD. */
export function todayIn(zone: string, now = Date.now()): string {
	return wallClock(now, zone).date;
}

/** The date days after date. */
export function addDays(date: string, days: number): string {
	return new Date(utcOf(date) + days * 86_400_000).toISOString().slice(0, 10);
}

/** Monday of the week after date's. */
export function nextMonday(date: string): string {
	const weekday = new Date(utcOf(date)).getUTCDay(); // 0 is Sunday
	return addDays(date, weekday === 0 ? 1 : 8 - weekday);
}

export type DueLabel = {
	/** today, tomorrow, yesterday, or null for a weekday or date in text. */
	relative: "today" | "tomorrow" | "yesterday" | null;
	/** The weekday or the date, when relative is null. */
	day: string;
	/** The time in the browser's zone, or null. */
	time: string | null;
	overdue: boolean;
	/** Days from today to the due day, both in the browser's zone. */
	days: number;
	/** The original date, time and zone, when they were converted. */
	original: string | null;
};

/**
 * How a due date is shown in the browser's zone: a time in another zone is
 * converted, a floating time is shown as stored.
 */
export function dueLabel(
	due: Due,
	{
		zone = browserZone(),
		now = Date.now(),
		language = "en",
	}: { zone?: string; now?: number; language?: string } = {},
): DueLabel {
	let date = due.date;
	let time = due.time;
	let original: string | null = null;
	let instant: number | null = null;
	if (due.time && due.timeZone) {
		instant = instantOf(due.date, due.time, due.timeZone);
		if (due.timeZone !== zone) {
			const local = wallClock(instant, zone);
			date = local.date;
			time = local.time;
			original = `${formatDay(due.date, language, now, zone)} ${due.time} ${due.timeZone}`;
		}
	}
	const today = todayIn(zone, now);
	const days = Math.round((utcOf(date) - utcOf(today)) / 86_400_000);
	let overdue = days < 0;
	if (days === 0 && time) {
		overdue =
			instant !== null ? instant < now : time < wallClock(now, zone).time;
	}
	const relative =
		days === 0
			? "today"
			: days === 1
				? "tomorrow"
				: days === -1
					? "yesterday"
					: null;
	let day = "";
	if (!relative) {
		day =
			days > 1 && days < 7
				? new Intl.DateTimeFormat(language, {
						weekday: "long",
						timeZone: "UTC",
					}).format(utcOf(date))
				: formatDay(date, language, now, zone);
	}
	return { relative, day, time, overdue, days, original };
}

/** A date as "24 Dec", with the year when it isn't this year's. */
export function formatDay(
	date: string,
	language: string,
	now = Date.now(),
	zone = browserZone(),
): string {
	const sameYear = date.slice(0, 4) === todayIn(zone, now).slice(0, 4);
	return new Intl.DateTimeFormat(language, {
		day: "numeric",
		month: "short",
		year: sameYear ? undefined : "numeric",
		timeZone: "UTC",
	}).format(utcOf(date));
}
