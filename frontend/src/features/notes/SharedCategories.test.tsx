import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { typeInEditor } from "#/test/lexical";
import { category, fakeNotesServer, note } from "#/test/notes";
import { renderApp } from "#/test/renderApp";
import type { NoteCategory, NoteLevel, NoteOwner } from "./api";

const ann: NoteOwner = { id: "u-ann", slug: "ann", name: "Ann" };
const bob: NoteOwner = { id: "u-bob", slug: "bob", name: "Bob" };
const slow = { timeout: 20_000 };

/** The accessible names of the cards' links, in grid order. */
function cardNames() {
	return screen
		.queryAllByRole("link", { name: /^Open / })
		.map((l) => l.getAttribute("aria-label")?.replace(/^Open /, ""));
}

const panel = () => screen.getByRole("complementary", { name: "Categories" });

/** Ann's "Errands" with "Pharmacy" below it, shared with Bob at level. */
function annsCategories(level: NoteLevel = "edit"): NoteCategory[] {
	return [
		category("errands", "Errands", null, { owner: ann, level }),
		category("pharmacy", "Pharmacy", "errands", {
			owner: ann,
			level,
			color: "green",
			icon: { type: "symbol", name: "pill" },
		}),
	];
}

/** Bob's notes: his own "Plan" and Ann's notes in her shared categories. */
function bobsServer(level: NoteLevel = "edit", extra = {}) {
	return fakeNotesServer(
		[
			note("plan", { title: "Plan", categoryId: "home", level: "owner" }),
			note("groceries", {
				title: "Groceries",
				owner: ann,
				level,
				categoryId: "errands",
			}),
			note("prescriptions", {
				title: "Prescriptions",
				owner: ann,
				level,
				categoryId: "pharmacy",
				createdBy: bob,
			}),
			note("single", {
				title: "Single",
				owner: ann,
				level: "read",
				categoryTitle: "Hidden",
			}),
		],
		[
			category("home", "Home", null, {
				owner: bob,
				level: "owner",
				shared: true,
			}),
			...annsCategories(level),
		],
		extra,
	);
}

describe("shared categories on /notes", () => {
	it("shows the owner's trees under Shared with me and filters by them", async () => {
		const server = bobsServer();
		const { user, router } = renderApp("/notes");
		await waitFor(() => expect(cardNames()).toHaveLength(4));
		expect(server.api.callsTo("GET", "/api/note-categories")[0].search).toBe(
			"?include=shared",
		);
		const side = within(panel());
		expect(
			side.getByRole("button", { name: "Ann, 3 notes" }),
		).toBeInTheDocument();
		expect(
			side.getByRole("button", { name: "Errands, 2 notes" }),
		).toBeInTheDocument();
		expect(
			side.getByRole("button", { name: "Pharmacy, 1 note" }),
		).toBeInTheDocument();
		// The user's own shared category has the icon.
		expect(
			side.getByRole("button", { name: "Actions for Home" }),
		).toBeInTheDocument();
		expect(side.getByRole("img", { name: "Shared" })).toBeInTheDocument();

		await user.click(side.getByRole("button", { name: "Collapse Errands" }));
		expect(side.queryByRole("button", { name: /^Pharmacy/ })).toBeNull();
		await user.click(side.getByRole("button", { name: "Expand Errands" }));

		await user.click(side.getByRole("button", { name: "Errands, 2 notes" }));
		await waitFor(() =>
			expect(cardNames()).toEqual(["Prescriptions", "Groceries"]),
		);
		expect(router.state.location.search).toEqual({ category: "errands" });
	});

	it("starts a new note in a shared category with the level edit", async () => {
		bobsServer("edit");
		renderApp("/notes?category=pharmacy");
		await waitFor(() => expect(cardNames()).toEqual(["Prescriptions"]));
		expect(
			screen.getAllByRole("link", { name: "New note" })[0],
		).toHaveAttribute("href", "/notes/new?category=pharmacy");
	});

	it("starts a new note without a category with the level read", async () => {
		bobsServer("read");
		renderApp("/notes?category=pharmacy");
		await waitFor(() => expect(cardNames()).toEqual(["Prescriptions"]));
		expect(
			screen.getAllByRole("link", { name: "New note" })[0],
		).toHaveAttribute("href", "/notes/new");
	});
});

describe("badges of notes in shared categories", () => {
	it("show the category with its path and can't be changed with read", async () => {
		bobsServer("read");
		renderApp("/notes");
		await waitFor(() => expect(cardNames()).toHaveLength(4));
		const badge = screen.getByTitle("Errands › Pharmacy");
		expect(badge).toHaveTextContent("Pharmacy");
		expect(badge.tagName).not.toBe("BUTTON");
		// A single shared note outside keeps the title-only badge.
		expect(screen.getByTitle("Hidden")).toHaveTextContent("Hidden");
	});

	it("offer the subtree's categories without No category with edit", async () => {
		const server = bobsServer("edit");
		const { user } = renderApp("/notes");
		await waitFor(() => expect(cardNames()).toHaveLength(4));
		await user.click(
			screen.getByRole("button", {
				name: "Category: Errands. Change category",
			}),
		);
		const options = (await screen.findAllByRole("menuitemradio")).map(
			(o) => o.textContent,
		);
		expect(options).toEqual(["Errands", "Pharmacy"]);
		await user.click(screen.getByRole("menuitemradio", { name: "Pharmacy" }));
		await waitFor(() =>
			expect(server.notes.find((n) => n.id === "groceries")?.categoryId).toBe(
				"pharmacy",
			),
		);
	});
});

describe("a note in a shared category in the editor", () => {
	const menuItems = async () =>
		(await screen.findAllByRole("menuitem")).map((item) => item.textContent);

	it("offers Delete note with the level edit and shows who added it", async () => {
		const server = bobsServer("edit");
		const { user, router } = renderApp("/notes/prescriptions");
		await screen.findByRole("textbox", { name: "Content" });
		expect(screen.getByText("Added by Bob")).toBeVisible();
		await user.click(screen.getByRole("button", { name: "More actions" }));
		expect(await menuItems()).toEqual([
			"Pin note",
			"Archive note",
			"Delete note",
		]);
		await user.click(screen.getByRole("menuitem", { name: "Delete note" }));
		const dialog = await screen.findByRole("alertdialog");
		await user.click(within(dialog).getByRole("button", { name: "Delete" }));
		await waitFor(() => expect(router.state.location.pathname).toBe("/notes"));
		expect(server.notes.some((n) => n.id === "prescriptions")).toBe(false);
	});

	it("offers no Delete note with the level read", async () => {
		bobsServer("read");
		const { user } = renderApp("/notes/groceries");
		await screen.findByRole("textbox", { name: "Content" });
		expect(screen.queryByText(/^Added by/)).toBeNull();
		await user.click(screen.getByRole("button", { name: "More actions" }));
		expect(await menuItems()).toEqual(["Pin note", "Archive note"]);
	});

	it("shows Added by to the owner", async () => {
		fakeNotesServer([note("n1", { title: "Hardware", createdBy: bob })]);
		renderApp("/notes/n1");
		await screen.findByRole("textbox", { name: "Content" });
		expect(screen.getByText("Added by Bob")).toBeVisible();
		expect(screen.queryByText(/^Shared by/)).toBeNull();
	});

	it(
		"creates a new note in the shared category, with uploads once it exists",
		slow,
		async () => {
			const { api, notes } = bobsServer("edit");
			renderApp("/notes/new?category=errands");
			const content = await screen.findByRole("textbox", { name: "Content" });
			await waitFor(() =>
				expect(screen.getByTitle("Errands")).toHaveTextContent("Errands"),
			);
			expect(
				screen.getByRole("button", { name: "Add attachment" }),
			).toBeDisabled();
			await typeInEditor(content, "nails");
			await waitFor(() => expect(notes).toHaveLength(5), { timeout: 3000 });
			expect(api.callsTo("POST", "/api/notes")[0].body).toMatchObject({
				categoryId: "errands",
			});
		},
	);
});

describe("sharing a category", () => {
	it("opens the share dialog from the category menu, without Public", async () => {
		const server = bobsServer("edit", {
			"GET /api/shares/category/home": {
				body: { shares: [], invitations: [] },
			},
			"GET /api/groups": { body: [] },
			"POST /api/shares/category/home/invitations": {
				status: 201,
				body: {
					id: "i1",
					email: "carl@example.org",
					level: "edit",
					expiresAt: "2026-12-31T00:00:00Z",
				},
			},
		});
		const { user } = renderApp("/notes");
		await waitFor(() => expect(cardNames()).toHaveLength(4));
		await user.click(
			within(panel()).getByRole("button", { name: "Actions for Home" }),
		);
		await user.click(await screen.findByRole("menuitem", { name: "Share" }));
		const dialog = await screen.findByRole("dialog", { name: "Share Home" });
		expect(within(dialog).queryByText("Public")).toBeNull();
		expect(
			within(dialog).getByText(/Its subcategories and every note in them/),
		).toBeVisible();
		await user.selectOptions(within(dialog).getByLabelText("Access"), "edit");
		await user.type(
			within(dialog).getByLabelText("Invite by email address"),
			"carl@example.org",
		);
		await user.click(within(dialog).getByRole("button", { name: "Invite" }));
		await waitFor(() =>
			expect(
				server.api.callsTo("POST", "/api/shares/category/home/invitations")[0]
					?.body,
			).toMatchObject({ email: "carl@example.org", level: "edit" }),
		);
	});

	it("says that sharing ends when a shared category is deleted", async () => {
		bobsServer("edit", {
			"GET /api/shares/category/home": {
				body: { shares: [], invitations: [] },
			},
			"GET /api/app-tokens": { body: [] },
		});
		const { user } = renderApp("/notes");
		await waitFor(() => expect(cardNames()).toHaveLength(4));
		await user.click(
			within(panel()).getByRole("button", { name: "Actions for Home" }),
		);
		await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
		const dialog = await screen.findByRole("alertdialog");
		expect(
			within(dialog).getByText(
				"Sharing “Home” ends, also for open invitations.",
			),
		).toBeVisible();
	});
});

describe("editing shared categories", () => {
	/** Opens the category's menu and returns its items' names. */
	async function menuOf(
		user: ReturnType<typeof renderApp>["user"],
		title: string,
	) {
		await user.click(
			within(panel()).getByRole("button", { name: `Actions for ${title}` }),
		);
		const items = await screen.findAllByRole("menuitem");
		return items.map((i) => i.textContent);
	}

	it("offers New subcategory on the shared category, and Edit and Delete below it", async () => {
		bobsServer("edit");
		const { user } = renderApp("/notes");
		await waitFor(() => expect(cardNames()).toHaveLength(4));
		expect(await menuOf(user, "Errands")).toEqual(["New subcategory"]);
		await user.keyboard("{Escape}");
		expect(await menuOf(user, "Pharmacy")).toEqual([
			"Edit",
			"New subcategory",
			"Delete",
		]);
	});

	it("has no menu with the level read", async () => {
		bobsServer("read");
		renderApp("/notes");
		await waitFor(() => expect(cardNames()).toHaveLength(4));
		expect(
			within(panel()).queryByRole("button", { name: "Actions for Errands" }),
		).toBeNull();
		expect(
			within(panel()).queryByRole("button", { name: "Actions for Pharmacy" }),
		).toBeNull();
	});

	it("edits a subcategory with symbols only and the parents of the shared tree", async () => {
		const server = bobsServer("edit");
		server.categories.push(
			category("drugstore", "Drugstore", "errands", {
				owner: ann,
				level: "edit",
			}),
		);
		const { user } = renderApp("/notes");
		await waitFor(() => expect(cardNames()).toHaveLength(4));
		await menuOf(user, "Pharmacy");
		await user.click(screen.getByRole("menuitem", { name: "Edit" }));
		const dialog = await screen.findByRole("dialog", { name: "Edit category" });
		const parent = within(dialog).getByRole("combobox", {
			name: "Parent category",
		});
		expect(
			within(parent)
				.getAllByRole("option")
				.map((o) => o.textContent?.trim()),
		).toEqual(["Errands", "Drugstore"]);
		await user.click(within(dialog).getByRole("button", { name: /^Icon:/ }));
		const tabs = await screen.findAllByRole("tab");
		expect(tabs.map((t) => t.textContent)).toEqual(["Symbol"]);
		await user.keyboard("{Escape}");

		const title = within(dialog).getByRole("textbox", { name: "Title" });
		await user.clear(title);
		await user.type(title, "Chemist");
		await user.selectOptions(parent, "drugstore");
		await user.click(within(dialog).getByRole("button", { name: "Save" }));
		await waitFor(() =>
			expect(
				server.api.callsTo("PATCH", "/api/note-categories/pharmacy")[0]?.body,
			).toEqual({ title: "Chemist", color: "green", parentId: "drugstore" }),
		);
	});

	it("creates a subcategory in the shared category", async () => {
		const server = bobsServer("edit");
		const { user } = renderApp("/notes");
		await waitFor(() => expect(cardNames()).toHaveLength(4));
		await menuOf(user, "Errands");
		await user.click(screen.getByRole("menuitem", { name: "New subcategory" }));
		const dialog = await screen.findByRole("dialog", { name: "New category" });
		const parent = within(dialog).getByRole("combobox", {
			name: "Parent category",
		});
		expect(parent).toHaveValue("errands");
		expect(within(parent).queryByRole("option", { name: "None" })).toBeNull();
		await user.type(
			within(dialog).getByRole("textbox", { name: "Title" }),
			"Hardware store",
		);
		await user.click(within(dialog).getByRole("button", { name: "Save" }));
		await waitFor(() =>
			expect(
				server.api.callsTo("POST", "/api/note-categories")[0]?.body,
			).toMatchObject({ title: "Hardware store", parentId: "errands" }),
		);
	});

	it(
		"says that the notes of a deleted subcategory move to its parent",
		slow,
		async () => {
			const server = bobsServer("edit");
			const { user } = renderApp("/notes");
			await waitFor(() => expect(cardNames()).toHaveLength(4));
			await menuOf(user, "Pharmacy");
			await user.click(screen.getByRole("menuitem", { name: "Delete" }));
			const dialog = await screen.findByRole("alertdialog", {
				name: "Delete category?",
			});
			expect(dialog).toHaveTextContent("Its note moves to “Errands”.");
			expect(dialog).not.toHaveTextContent(/Sharing .* ends/);
			await user.click(within(dialog).getByRole("button", { name: "Delete" }));
			await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
			expect(
				server.notes.find((n) => n.id === "prescriptions")?.categoryId,
			).toBe("errands");
			// Only the owner's tokens and shares are looked at.
			expect(server.api.callsTo("GET", "/api/app-tokens")).toHaveLength(0);
			expect(
				server.api.callsTo("GET", "/api/shares/category/pharmacy"),
			).toHaveLength(0);
		},
	);

	it("explains a refused delete of a category in use", async () => {
		const server = bobsServer("edit", {
			"DELETE /api/note-categories/pharmacy": {
				status: 409,
				body: { error: { code: "category_in_use", message: "In use" } },
			},
		});
		const { user } = renderApp("/notes");
		await waitFor(() => expect(cardNames()).toHaveLength(4));
		await menuOf(user, "Pharmacy");
		await user.click(screen.getByRole("menuitem", { name: "Delete" }));
		const dialog = await screen.findByRole("alertdialog");
		await user.click(within(dialog).getByRole("button", { name: "Delete" }));
		expect(await within(dialog).findByRole("alert")).toHaveTextContent(
			"This category can't be deleted: it is shared on its own or used by a connected app. Only its owner can delete it.",
		);
		expect(
			within(dialog).getByRole("button", { name: "Delete" }),
		).toBeDisabled();
		expect(server.categories.some((c) => c.id === "pharmacy")).toBe(true);
	});
});
