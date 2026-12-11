import { describe, expect, it } from "vitest";
import { addDays, dueLabel, instantOf, nextMonday } from "./due";

// Wednesday, 9 December 2026, 10:00 in Vienna.
const now = Date.UTC(2026, 11, 9, 9, 0);
const vienna = { zone: "Europe/Vienna", now, language: "en" };

describe("dueLabel", () => {
	it("shows today with its time", () => {
		const label = dueLabel(
			{ date: "2026-12-09", time: "18:00", timeZone: "Europe/Vienna" },
			vienna,
		);
		expect(label).toMatchObject({
			relative: "today",
			time: "18:00",
			overdue: false,
			original: null,
		});
	});

	it("marks yesterday and a passed time today as overdue", () => {
		expect(
			dueLabel({ date: "2026-12-08", time: null, timeZone: null }, vienna),
		).toMatchObject({ relative: "yesterday", overdue: true });
		expect(
			dueLabel(
				{ date: "2026-12-09", time: "09:30", timeZone: "Europe/Vienna" },
				vienna,
			),
		).toMatchObject({ relative: "today", overdue: true });
		expect(
			dueLabel({ date: "2026-12-09", time: null, timeZone: null }, vienna)
				.overdue,
		).toBe(false);
	});

	it("names tomorrow, the weekdays of the next days and dates after", () => {
		expect(
			dueLabel({ date: "2026-12-10", time: null, timeZone: null }, vienna)
				.relative,
		).toBe("tomorrow");
		expect(
			dueLabel({ date: "2026-12-12", time: null, timeZone: null }, vienna).day,
		).toBe("Saturday");
		expect(
			dueLabel({ date: "2026-12-24", time: null, timeZone: null }, vienna).day,
		).toBe("Dec 24");
		expect(
			dueLabel({ date: "2027-01-24", time: null, timeZone: null }, vienna).day,
		).toBe("Jan 24, 2027");
	});

	it("converts a time of another zone, with the original as tooltip", () => {
		const label = dueLabel(
			{ date: "2026-12-24", time: "18:00", timeZone: "America/New_York" },
			vienna,
		);
		expect(label.time).toBe("00:00");
		expect(label.day).toBe("Dec 25");
		expect(label.original).toContain("18:00 America/New_York");
	});

	it("shows a floating time as stored", () => {
		const label = dueLabel(
			{ date: "2026-12-10", time: "07:05", timeZone: null },
			{ ...vienna, zone: "Asia/Tokyo" },
		);
		expect(label).toMatchObject({ time: "07:05", original: null });
	});
});

describe("dates", () => {
	it("finds the instant of a zoned time across daylight saving", () => {
		expect(instantOf("2026-07-01", "12:00", "Europe/Vienna")).toBe(
			Date.UTC(2026, 6, 1, 10, 0),
		);
		expect(instantOf("2026-12-01", "12:00", "Europe/Vienna")).toBe(
			Date.UTC(2026, 11, 1, 11, 0),
		);
	});

	it("adds days and finds next Monday", () => {
		expect(addDays("2026-12-31", 1)).toBe("2027-01-01");
		expect(nextMonday("2026-12-09")).toBe("2026-12-14");
		expect(nextMonday("2026-12-13")).toBe("2026-12-14");
		expect(nextMonday("2026-12-14")).toBe("2026-12-21");
	});
});
