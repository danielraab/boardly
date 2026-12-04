import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { ContentWidget, Widget } from "#/features/dashboards/api";
import type { FavouriteNode } from "#/features/favourites/api";
import { mockApi, signedIn } from "#/test/api";
import { section, viewData } from "#/test/dashboards";
import { renderApp } from "#/test/renderApp";

// Bob's "Recipes", shared with Ann, next to Ann's own "Work".
const pasta: FavouriteNode = {
	id: "pasta",
	kind: "link",
	title: "Pasta",
	url: "https://example.org/pasta",
	tags: ["italian"],
};
const recipes: FavouriteNode = {
	id: "recipes",
	kind: "folder",
	title: "Recipes",
	children: [pasta],
};
const own: FavouriteNode = {
	id: "root",
	kind: "folder",
	title: null,
	children: [{ id: "work", kind: "folder", title: "Work", children: [] }],
};

function widget(kind: string, config: object, data?: unknown) {
	return {
		id: "w1",
		kind,
		width: 2,
		config: { size: "M", showIfPublic: false, title: null, ...config },
		data,
	} as ContentWidget;
}

const routes = (sections: Widget[]) => ({
	"GET /api/me": signedIn(),
	"GET /api/u/ann/home": { body: viewData(sections) },
	"GET /api/favourites": ({ url }: { url: URL }) =>
		url.searchParams.get("shared") === "recipes"
			? {
					body: {
						node: recipes,
						owner: { id: "bob", slug: "bob", name: "Bob" },
						level: "read",
					},
				}
			: { body: own },
	"GET /api/shared-with-me": {
		body: {
			dashboards: [],
			folders: [
				{
					id: "recipes",
					name: "Recipes",
					ownerSlug: "bob",
					ownerName: "Bob",
					level: "read",
				},
			],
		},
	},
	"GET /api/tags": ({ url }: { url: URL }) => ({
		body:
			url.searchParams.get("shared") === "recipes"
				? [{ id: "t-italian", name: "italian", linkCount: 1 }]
				: [{ id: "t-salary", name: "salary", linkCount: 1 }],
	}),
});

describe("widgets on a folder shared with their owner", () => {
	it("hide details and adding for the owner", async () => {
		mockApi(
			routes([
				section(
					"Food",
					{},
					widget(
						"favourite_explorer",
						{ rootFolderId: "recipes" },
						{ children: [pasta], shared: true },
					),
					{
						...widget(
							"link_list",
							{ folderId: "recipes", includeSubfolders: false, layout: "list" },
							{ links: [pasta], shared: true },
						),
						id: "w2",
					},
				),
			]),
		);
		renderApp("/ann/home");
		expect(await screen.findAllByRole("link", { name: /Pasta/ })).toHaveLength(
			2,
		);
		expect(screen.queryByRole("button", { name: /^Details for/ })).toBeNull();
		expect(screen.queryByRole("button", { name: "Add favourite" })).toBeNull();
	});

	it("say when the folder is no longer available", async () => {
		mockApi(
			routes([
				section(
					"Food",
					{},
					widget(
						"favourite_explorer",
						{ rootFolderId: "recipes" },
						{ missing: "access" },
					),
					{
						...widget(
							"link_list",
							{ folderId: "recipes", includeSubfolders: false, layout: "list" },
							{ missing: "access" },
						),
						id: "w2",
					},
					{
						...widget(
							"recent_favourites",
							{ folderId: "recipes", limit: 5, days: null },
							{ missing: "access" },
						),
						id: "w3",
					},
				),
			]),
		);
		renderApp("/ann/home");
		await waitFor(() =>
			expect(
				screen.getAllByText("This folder is no longer available to you."),
			).toHaveLength(3),
		);
	});

	it("offer shared folders in the settings, with their tags only", async () => {
		mockApi(
			routes([
				section(
					"Food",
					{},
					widget("link_list", {
						folderId: "work",
						includeSubfolders: false,
						layout: "list",
					}),
				),
			]),
		);
		const { user } = renderApp("/ann/home?edit=true");
		await user.click(
			await screen.findByRole("button", { name: "Edit Link list" }),
		);
		const dialog = await screen.findByRole("dialog", {
			name: "Edit link list",
		});
		const folder = await within(dialog).findByRole("radiogroup", {
			name: "Folder",
		});
		expect(within(folder).getByText("Shared with me")).toBeVisible();
		expect(within(dialog).queryByText(/Other viewers only see/)).toBeNull();
		await user.click(
			await within(folder).findByRole("radio", { name: "Recipes" }),
		);
		expect(
			await within(dialog).findByText(/Other viewers only see the widget/),
		).toBeVisible();
		expect(
			within(dialog).getByText("Selected: Recipes (shared by Bob)"),
		).toBeVisible();
		await waitFor(() =>
			expect(
				within(within(dialog).getByLabelText("Tag")).getAllByRole("option"),
			).toHaveLength(2),
		);
		const tag = within(dialog).getByLabelText("Tag");
		expect(within(tag).getByRole("option", { name: "italian" })).toBeVisible();
		expect(within(tag).queryByRole("option", { name: "salary" })).toBeNull();

		await user.click(within(dialog).getByRole("button", { name: "Apply" }));
		// The draft previews the shared folder's links.
		expect(await screen.findByRole("link", { name: /Pasta/ })).toBeVisible();
	});
});
