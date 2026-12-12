import { CalendarCheck } from "lucide-react";
import { useThemeMode } from "#/theme";
import type { AppTokenApp } from "./api";
import karakeep from "./logos/karakeep.svg";
import karakeepDark from "./logos/karakeep-dark.svg";
import linkwarden from "./logos/linkwarden.png";
import memos from "./logos/memos.svg";
import memosDark from "./logos/memos-dark.svg";

/** The apps' official logos, see logos/README.md for their sources. */
export const appLogos: Record<
	Exclude<AppTokenApp, "caldav">,
	{ light: string; dark?: string }
> = {
	karakeep: { light: karakeep, dark: karakeepDark },
	linkwarden: { light: linkwarden },
	memos: { light: memos, dark: memosDark },
};

/**
 * Decorative: the app name is always shown as text next to it. CalDAV is a
 * protocol, not an app, so it gets a generic calendar icon.
 */
export function AppLogo({ app }: { app: AppTokenApp }) {
	const mode = useThemeMode();
	if (app === "caldav") {
		return (
			<span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-accent/15 text-ink">
				<CalendarCheck
					className="size-5"
					strokeWidth={1.75}
					aria-hidden
					data-testid="caldav-icon"
				/>
			</span>
		);
	}
	const { light, dark } = appLogos[app];
	const src = mode === "dark" ? (dark ?? light) : light;
	return <img src={src} alt="" className="size-8 shrink-0" />;
}
