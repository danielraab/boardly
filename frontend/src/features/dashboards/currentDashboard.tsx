import {
	createContext,
	type ReactNode,
	useContext,
	useEffect,
	useState,
} from "react";
import type { ContentWidget, DashboardViewData } from "./api";

type Value = {
	current: DashboardViewData | null;
	set: (view: DashboardViewData | null) => void;
};

const CurrentDashboardContext = createContext<Value>({
	current: null,
	set: () => {},
});

/** Holds the dashboard the page shows, so the header can offer the switcher. */
export function CurrentDashboardProvider({
	children,
}: {
	children: ReactNode;
}) {
	const [current, set] = useState<DashboardViewData | null>(null);
	return (
		<CurrentDashboardContext.Provider value={{ current, set }}>
			{children}
		</CurrentDashboardContext.Provider>
	);
}

/** The dashboard the page shows, or null on other pages. */
export function useCurrentDashboard() {
	return useContext(CurrentDashboardContext).current;
}

/**
 * The dashboard the page renders, provided while rendering so that widgets
 * know it from their first render on (the current dashboard is only set
 * after mounting).
 */
const ShownDashboardContext = createContext<DashboardViewData | null>(null);

export function ShownDashboard({
	view,
	children,
}: {
	view: DashboardViewData;
	children: ReactNode;
}) {
	return (
		<ShownDashboardContext.Provider value={view}>
			{children}
		</ShownDashboardContext.Provider>
	);
}

/** The dashboard the calling widget or dialog is part of, if any. */
export function useShownDashboard() {
	const shown = useContext(ShownDashboardContext);
	const current = useCurrentDashboard();
	return shown ?? current;
}

/**
 * Whether the viewer owns a content widget: only then does it show the
 * owner's own actions and, in edit mode, the owner's live data. A widget
 * without `mine` (a response from before widget owners) is the dashboard
 * owner's.
 */
export function useOwnsWidget(widget: ContentWidget) {
	const dashboard = useShownDashboard();
	return widget.mine ?? dashboard?.isOwner ?? false;
}

/** Marks view as the shown dashboard while the calling component is mounted. */
export function useShowDashboard(view: DashboardViewData) {
	const { set } = useContext(CurrentDashboardContext);
	useEffect(() => {
		set(view);
		return () => set(null);
	}, [set, view]);
}
