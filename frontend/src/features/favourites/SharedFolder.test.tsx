import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { apiError, mockApi, signedIn } from "#/test/api";
import { renderApp } from "#/test/renderApp";
import type { FavouriteNode, SharedFavourites } from "./api";

const bob = { id: "bob", slug: "bob", name: "Bob" };
const carol = { id: "carol", slug: "carol", name: null };

const link = (
	id: string,
	extra: Partial<FavouriteNode> = {},
): FavouriteNode => ({
	id,
	kind: "link",
	title: id,
	url: `https://example.org/${id}`,
	...extra,
});
const folder = (
	id: string,
	children: FavouriteNode[],
	extra: Partial<FavouriteNode> = {},
): FavouriteNode => ({ id, kind: "folder", title: id, children, ...extra });

/** Bob's "Recipes", shared with the signed-in user at a level. */
function sharedServer(
	level: "read" | "edit",
	children: FavouriteNode[],
	extra: Partial<FavouriteNode> = {},
) {
	const shared: SharedFavourites = {
		node: folder("Recipes", children, { level, ...extra }),
		owner: bob,
		level,
	};
	return mockApi({
		"GET /api/me": signedIn(),
		"GET /api/favourites": ({ url }) =>
			url.searchParams.get("shared") === "Recipes"
				? { body: shared }
				: apiError(404, "not_found"),
		"GET /api/tags": () => ({ body: [] }),
	});
}

const row = (name: string) =>
	screen
		.getAllByRole("listitem")
		.find((li) => li.textContent?.includes(name)) as HTMLElement;

describe("shared folder view", () => {
	it("lets a reader browse but not change anything", async () => {
		const api = sharedServer("read", [
			folder("Italian", [link("Pasta", { tags: ["quick"] })]),
		]);
		renderApp("/favourites?shared=Recipes");
		expect(
			await screen.findByRole("heading", { level: 1, name: "Recipes" }),
		).toBeVisible();
		expect(screen.getByText("Shared by Bob")).toBeVisible();
		expect(screen.getByText("Can view")).toBeVisible();
		expect(await screen.findByRole("link", { name: "Pasta" })).toBeVisible();
		expect(api.callsTo("GET", "/api/favourites")[0].search).toBe(
			"?shared=Recipes",
		);

		for (const name of [
			/^Add folder/,
			/^Add link/,
			/^Edit/,
			/^Delete/,
			/^Move/,
			/^Share/,
			/^More actions/,
		]) {
			expect(screen.queryByRole("button", { name })).toBeNull();
		}
		expect(screen.queryByRole("button", { name: "Manage tags" })).toBeNull();
		expect(screen.queryByRole("button", { name: "Select" })).toBeNull();
		// Search and the tag filter work within the folder.
		expect(screen.getByRole("searchbox")).toBeVisible();
		expect(screen.getByRole("button", { name: "Tags" })).toBeVisible();
	});

	it("lets an editor change everything inside but not the folder itself", async () => {
		sharedServer("edit", [folder("Italian", [link("Pasta")])]);
		renderApp("/favourites?shared=Recipes");
		await screen.findByRole("link", { name: "Pasta" });
		expect(screen.getByRole("button", { name: "Add link" })).toBeVisible();
		expect(screen.getByRole("button", { name: "Edit Italian" })).toBeVisible();
		expect(screen.getByRole("button", { name: "Delete Pasta" })).toBeVisible();
		expect(screen.getByRole("button", { name: "Move Pasta" })).toBeVisible();
		expect(
			screen.getByRole("button", { name: "Add link to Italian" }),
		).toBeVisible();
		// The shared folder isn't a row, and folders can't be shared from here.
		expect(screen.queryByRole("button", { name: "Edit Recipes" })).toBeNull();
		expect(screen.queryByRole("button", { name: /^Share/ })).toBeNull();
	});

	it("follows a higher level further down", async () => {
		sharedServer("read", [
			folder("Italian", [link("Pasta")], { level: "edit" }),
			link("Soup"),
		]);
		renderApp("/favourites?shared=Recipes");
		await screen.findByRole("link", { name: "Pasta" });
		expect(screen.queryByRole("button", { name: "Add link" })).toBeNull();
		expect(screen.queryByRole("button", { name: "Edit Soup" })).toBeNull();
		expect(screen.queryByRole("button", { name: "Edit Italian" })).toBeNull();
		expect(
			screen.getByRole("button", { name: "Add link to Italian" }),
		).toBeVisible();
		expect(screen.getByRole("button", { name: "Edit Pasta" })).toBeVisible();
	});

	it("shows who added a link, in the row and the edit dialog", async () => {
		sharedServer("edit", [link("Pasta", { createdBy: carol }), link("Soup")]);
		renderApp("/favourites?shared=Recipes");
		await screen.findByRole("link", { name: "Pasta" });
		expect(
			within(row("Pasta")).getByText("Added by carol"),
		).toBeInTheDocument();
		expect(within(row("Soup")).queryByText(/Added by/)).toBeNull();

		await userEvent.click(screen.getByRole("button", { name: "Edit Pasta" }));
		const dialog = await screen.findByRole("dialog");
		expect(within(dialog).getByText("Added by carol")).toBeVisible();
	});

	it("explains a folder that isn't shared any more", async () => {
		sharedServer("read", []);
		renderApp("/favourites?shared=Other");
		expect(
			await screen.findByRole("heading", {
				name: "This folder isn't available",
			}),
		).toBeVisible();
		expect(
			screen.getByRole("link", { name: "Go to Shared with me" }),
		).toHaveAttribute("href", "/shared");
	});

	it("says what to do in an empty folder", async () => {
		sharedServer("edit", []);
		renderApp("/favourites?shared=Recipes");
		expect(
			await screen.findByRole("heading", { name: "This folder is empty" }),
		).toBeVisible();
		expect(screen.getByText("Add a link or a folder to it.")).toBeVisible();
	});
});

describe("sharing own folders", () => {
	function ownServer() {
		const api = mockApi({
			"GET /api/me": signedIn(),
			"GET /api/favourites": () => ({
				body: folder("root", [
					folder("Recipes", [link("Pasta", { createdBy: bob })], {
						shared: true,
					}),
					folder("Work", []),
				]),
			}),
			"GET /api/shares/folder/Recipes": () => ({
				body: { shares: [], invitations: [] },
			}),
			"GET /api/groups": () => ({ body: [] }),
		});
		return api;
	}

	it("marks shared folders and shows who added a link", async () => {
		ownServer();
		renderApp("/favourites");
		await screen.findByRole("link", { name: "Pasta" });
		expect(within(row("Recipes")).getByText("Shared")).toBeInTheDocument();
		expect(within(row("Work")).queryByText("Shared")).toBeNull();
		expect(within(row("Pasta")).getByText("Added by Bob")).toBeInTheDocument();
	});

	it("opens the share dialog for a folder, without Public", async () => {
		const api = ownServer();
		renderApp("/favourites");
		await userEvent.click(
			await screen.findByRole("button", { name: "Share Recipes" }),
		);
		const dialog = await screen.findByRole("dialog");
		expect(
			within(dialog).getByText(/Everything in this folder is shared/),
		).toBeVisible();
		expect(within(dialog).queryByRole("switch")).toBeNull();
		await waitFor(() =>
			expect(api.callsTo("GET", "/api/shares/folder/Recipes")).toHaveLength(1),
		);
		// Links have no share action.
		expect(screen.queryByRole("button", { name: "Share Pasta" })).toBeNull();
	});
});
