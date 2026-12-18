import {
	FolderTree,
	LayoutGrid,
	ListChecks,
	type LucideIcon,
	PlugZap,
	Radio,
	Rss,
	ShieldCheck,
	StickyNote,
	Users,
} from "lucide-react";

export type FeatureId =
	| "dashboards"
	| "favourites"
	| "notes"
	| "todos"
	| "feeds"
	| "radio"
	| "sharing"
	| "apps"
	| "data";

/** Features shown on the landing page; texts live under `features.<id>.*` in the catalogs. */
export const features: { id: FeatureId; icon: LucideIcon }[] = [
	{ id: "dashboards", icon: LayoutGrid },
	{ id: "favourites", icon: FolderTree },
	{ id: "notes", icon: StickyNote },
	{ id: "todos", icon: ListChecks },
	{ id: "feeds", icon: Rss },
	{ id: "radio", icon: Radio },
	{ id: "sharing", icon: Users },
	{ id: "apps", icon: PlugZap },
	{ id: "data", icon: ShieldCheck },
];
