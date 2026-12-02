import { queryOptions } from "@tanstack/react-query";
import { ApiError, api } from "#/lib/api";

/** A dashboard's grid: column counts and the width below which mobile applies. */
export type Columns = {
	desktopColumns: number;
	mobileColumns: number;
	mobileBreakpoint: number;
};

export const defaultColumns: Columns = {
	desktopColumns: 6,
	mobileColumns: 2,
	mobileBreakpoint: 768,
};
export const maxColumns = 12;
export const breakpoints = [640, 768, 1024] as const;

/** A dashboard as its owner sees it. */
export type Dashboard = {
	id: string;
	slug: string;
	title: string;
	isDefault: boolean;
	isPublic: boolean;
} & Columns;

/** A widget's height: "auto" or a number of rows. */
export type SectionHeight = "auto" | number;

/** A section widget with its children, in order. */
export type Section = {
	id: string;
	kind: "section";
	width: number;
	title: string | null;
	border: boolean;
	height: SectionHeight;
	children: Widget[];
};

/** Who a widget belongs to, as people who can edit see it. */
export type WidgetOwner = { slug: string; name: string | null };

/**
 * A content widget's state in a lookup: `hidden` is a placeholder for a
 * widget only its owner sees, `unavailable` one whose owner lost access.
 * Neither has a config or data.
 */
export type WidgetState = "ok" | "hidden" | "unavailable";

/** A content widget: its config belongs to its kind, data comes from the server. */
export type ContentWidget = {
	id: string;
	kind: string;
	width: number;
	config: unknown;
	/** Resolved by the server for a lookup; never saved. */
	data?: unknown;
	/** Whether the viewer owns the widget; set by the server. */
	mine?: boolean;
	state?: WidgetState;
	/** For people who can edit, on widgets that aren't theirs. */
	owner?: WidgetOwner;
};

/** A widget's owner by name, or by slug when they have none. */
export function ownerName(owner: WidgetOwner | undefined) {
	return owner ? (owner.name ?? owner.slug) : "";
}

/** A node of a layout. Only sections have children. */
export type Widget = Section | ContentWidget;

export function isSection(widget: Widget): widget is Section {
	return widget.kind === "section";
}

/** A dashboard as anyone allowed to see it sees it. */
export type DashboardEntry = { slug: string; title: string };

/** A viewer's access to a dashboard, highest first. */
export type DashboardAccess = "owner" | "edit" | "read" | "public";

/** A resolved dashboard address with the switcher entries and the layout. */
export type DashboardViewData = {
	/** Only set for the owner and for viewers who can edit. */
	id?: string;
	/** Only set for the owner. */
	isDefault?: boolean;
	/** Only set for the owner. */
	isPublic?: boolean;
	dashboard: DashboardEntry;
	ownerSlug: string;
	isOwner: boolean;
	/** Missing in responses from before dashboard editing. */
	access?: DashboardAccess;
	dashboards: DashboardEntry[];
	columns: Columns;
	layoutVersion: number;
	sections: Widget[];
};

/** A saved layout with its version. */
export type Layout = { version: number; sections: Widget[] };

export const dashboardsQueryKey = ["dashboards"] as const;
export const dashboardViewQueryKey = ["dashboard-view"] as const;

export const dashboardsQueryOptions = queryOptions({
	queryKey: dashboardsQueryKey,
	queryFn: () => api<Dashboard[]>("/api/dashboards"),
});

/** The lookup of an address; viewerId keeps owner and visitor results apart. */
export function dashboardViewQueryOptions(
	userSlug: string,
	dashboardSlug: string,
	viewerId: string | null,
) {
	const user = userSlug.toLowerCase();
	const dashboard = dashboardSlug.toLowerCase();
	return queryOptions({
		queryKey: [...dashboardViewQueryKey, user, dashboard, viewerId],
		queryFn: () =>
			api<DashboardViewData>(
				`/api/u/${encodeURIComponent(user)}/${encodeURIComponent(dashboard)}`,
			),
		retry: false,
	});
}

/** What the dashboard dialog saves; "Public" is set in the share dialog. */
export type DashboardFields = Omit<Dashboard, "id" | "isPublic"> & {
	isPublic?: boolean;
};

/** A copy of a tree without the server-resolved data of its widgets. */
export function withoutData(tree: Widget[]): Widget[] {
	return tree.map((w) => {
		if (isSection(w)) return { ...w, children: withoutData(w.children) };
		const { data: _, ...rest } = w;
		return rest;
	});
}

/** Whether the viewer may edit the layout. */
export function canEditLayout(view: DashboardViewData) {
	return (
		view.id !== undefined &&
		(view.isOwner || view.access === "owner" || view.access === "edit")
	);
}

function collectIds(tree: Widget[], ids: Set<string>) {
	for (const w of tree) {
		ids.add(w.id);
		if (isSection(w)) collectIds(w.children, ids);
	}
	return ids;
}

/**
 * A copy of a draft for saving: widgets that weren't in the layout it was
 * based on get an empty ID, so the server creates them.
 */
export function forSave(draft: Widget[], base: Widget[]): Widget[] {
	const known = collectIds(base, new Set());
	const walk = (tree: Widget[]): Widget[] =>
		tree.map((w) => {
			const id = known.has(w.id) ? w.id : "";
			return isSection(w)
				? { ...w, id, children: walk(w.children) }
				: { ...w, id };
		});
	return walk(withoutData(draft));
}

/**
 * Saves a draft based on the layout `base` at `version`. Without override it
 * fails with 409 when the layout was saved elsewhere since; with override
 * the server merges and keeps what was added in the meantime.
 */
export function saveLayout(
	id: string,
	version: number,
	sections: Widget[],
	base: Widget[],
	override = false,
) {
	return api<Layout>(`/api/dashboards/${encodeURIComponent(id)}/layout`, {
		method: "PUT",
		json: { version, override, sections: forSave(sections, base) },
	});
}

/** Whether a layout save failed because the layout was changed elsewhere. */
export function isLayoutConflict(error: unknown) {
	return error instanceof ApiError && error.status === 409;
}

export function createDashboard(fields: DashboardFields) {
	return api<Dashboard>("/api/dashboards", { method: "POST", json: fields });
}

export function updateDashboard(id: string, patch: Partial<DashboardFields>) {
	return api<Dashboard>(`/api/dashboards/${encodeURIComponent(id)}`, {
		method: "PATCH",
		json: patch,
	});
}

export function deleteDashboard(id: string) {
	return api<void>(`/api/dashboards/${encodeURIComponent(id)}`, {
		method: "DELETE",
	});
}
