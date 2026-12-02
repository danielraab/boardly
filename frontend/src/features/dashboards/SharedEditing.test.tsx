import { screen, waitFor, within } from "@testing-library/react";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { mockApi, signedIn } from "#/test/api";
import { section, viewData } from "#/test/dashboards";
import { renderApp } from "#/test/renderApp";
import { textKind, textWidget } from "#/test/widgets";
import type { DashboardViewData, Widget } from "./api";
import { widgetKinds } from "./widgets/registry";

beforeAll(() => {
	widgetKinds.push(textKind);
});
afterAll(() => {
	widgetKinds.splice(widgetKinds.indexOf(textKind), 1);
});

const ann = { slug: "ann", name: "Ann" };
const bob = { slug: "bob", name: "Bob" };

/** Bob, signed in, looking at Ann's dashboard "Home". */
function asBob(sections: Widget[], fields: Partial<DashboardViewData> = {}) {
	return mockApi({
		"GET /api/me": signedIn({ id: "u2", slug: "bob" }),
		"GET /api/u/ann/home": {
			body: viewData(sections, {
				isOwner: false,
				isDefault: undefined,
				isPublic: undefined,
				access: "edit",
				...fields,
			}),
		},
	});
}

/** Ann, signed in, looking at her dashboard "Home". */
function asAnn(sections: Widget[]) {
	return mockApi({
		"GET /api/me": signedIn(),
		"GET /api/u/ann/home": {
			body: viewData(sections, { access: "owner" }),
		},
	});
}

const annsWidget = textWidget("a1", { mine: false, state: "ok", owner: ann });
const bobsWidget = textWidget("b1", { mine: true, state: "ok" });

describe("an editor of a shared dashboard", () => {
	it("gets only Edit layout in the actions menu", async () => {
		asBob([section("Links")]);
		const { user } = renderApp("/ann/home");
		await user.click(
			await screen.findByRole("button", { name: "Dashboard actions" }),
		);
		expect(
			await screen.findByRole("menuitem", { name: "Edit layout" }),
		).toBeVisible();
		expect(screen.queryByRole("menuitem", { name: "Share" })).toBeNull();
		expect(screen.queryByRole("menuitem", { name: "Settings" })).toBeNull();
	});

	it("opens edit mode from the address", async () => {
		asBob([section("Links")]);
		renderApp("/ann/home?edit=true");
		expect(
			await screen.findByRole("button", { name: "Save and exit" }),
		).toBeVisible();
	});

	it("sees someone else's widget with its saved data, not as editing", async () => {
		asBob([section("Links", {}, { ...annsWidget, data: "saved" }, bobsWidget)]);
		renderApp("/ann/home?edit=true");
		expect(await screen.findByText("a1 [saved]")).toBeVisible();
		expect(screen.getByText("b1 (editing)")).toBeVisible();
		expect(screen.getByText("a1 [saved]").closest("[inert]")).not.toBeNull();
	});

	it("can only resize someone else's widget", async () => {
		asBob([section("Links", {}, annsWidget)]);
		const { user } = renderApp("/ann/home?edit=true");
		await user.click(
			await screen.findByRole("button", { name: "Edit Text widget" }),
		);
		const dialog = await screen.findByRole("dialog", { name: "Text widget" });
		expect(
			within(dialog).getByText(
				"This widget belongs to Ann. Only they can change its settings.",
			),
		).toBeVisible();
		expect(within(dialog).queryByLabelText("Text")).toBeNull();
		expect(within(dialog).getByLabelText("Width")).toBeVisible();
		expect(
			within(dialog).queryByRole("button", { name: "Delete widget" }),
		).toBeNull();
	});

	it("is told that their own widget is never public", async () => {
		asBob([section("Links", {}, bobsWidget)]);
		const { user } = renderApp("/ann/home?edit=true");
		await user.click(
			await screen.findByRole("button", { name: "Edit Text widget" }),
		);
		const dialog = await screen.findByRole("dialog", { name: "Edit text" });
		expect(
			within(dialog).getByText(
				"Shown only to people this dashboard is shared with, never publicly.",
			),
		).toBeVisible();
		expect(
			within(dialog).getByRole("button", { name: "Delete widget" }),
		).toBeVisible();
	});

	it("can't delete a section that holds someone else's widget", async () => {
		asBob([section("Links", {}, annsWidget)]);
		const { user } = renderApp("/ann/home?edit=true");
		await user.click(await screen.findByRole("button", { name: "Edit Links" }));
		const dialog = await screen.findByRole("dialog", { name: "Edit section" });
		expect(
			within(dialog).queryByRole("button", { name: "Delete section" }),
		).toBeNull();
		expect(
			within(dialog).getByText(
				"This section contains widgets of other people.",
			),
		).toBeVisible();
	});

	it("sees placeholders for widgets they may not see, naming the owner", async () => {
		asBob([
			section(
				"Links",
				{},
				textWidget("h1", { mine: false, state: "hidden", owner: ann }),
				textWidget("u1", { mine: false, state: "unavailable", owner: bob }),
			),
		]);
		renderApp("/ann/home");
		expect(await screen.findByText("Only visible to Ann")).toBeVisible();
		expect(screen.getByText("This content isn't available")).toBeVisible();
		expect(screen.getByText("Bob no longer has access.")).toBeVisible();
	});
});

describe("the dashboard's owner", () => {
	it("can resize and delete an editor's widget, but not change it", async () => {
		asAnn([
			section(
				"Links",
				{},
				textWidget("b1", { mine: false, state: "ok", owner: bob }),
			),
		]);
		const { user } = renderApp("/ann/home?edit=true");
		await user.click(
			await screen.findByRole("button", { name: "Edit Text widget" }),
		);
		const dialog = await screen.findByRole("dialog", { name: "Text widget" });
		expect(
			within(dialog).getByText(/This widget belongs to Bob/),
		).toBeVisible();
		expect(within(dialog).queryByLabelText("Text")).toBeNull();
		expect(
			within(dialog).getByRole("button", { name: "Delete widget" }),
		).toBeVisible();
	});

	it("gets no never-public hint on her own widget", async () => {
		asAnn([section("Links", {}, textWidget("a1", { mine: true }))]);
		const { user } = renderApp("/ann/home?edit=true");
		await user.click(
			await screen.findByRole("button", { name: "Edit Text widget" }),
		);
		const dialog = await screen.findByRole("dialog", { name: "Edit text" });
		await waitFor(() =>
			expect(within(dialog).getByLabelText("Text")).toBeVisible(),
		);
		expect(within(dialog).queryByText(/never publicly/)).toBeNull();
	});
});

describe("a viewer who can only view", () => {
	it("gets no actions and sees an unavailable widget without its owner", async () => {
		asBob(
			[
				section(
					"Links",
					{},
					textWidget("u1", { mine: false, state: "unavailable" }),
				),
			],
			{ access: "read", id: undefined },
		);
		renderApp("/ann/home?edit=true");
		expect(
			await screen.findByText("This content isn't available"),
		).toBeVisible();
		expect(screen.queryByText(/no longer has access/)).toBeNull();
		expect(
			screen.queryByRole("button", { name: "Dashboard actions" }),
		).toBeNull();
		expect(screen.queryByRole("button", { name: "Save and exit" })).toBeNull();
	});
});
