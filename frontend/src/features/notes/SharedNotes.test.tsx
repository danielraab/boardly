import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { uploadAttachment } from "#/features/attachments/api";
import { mockApi } from "#/test/api";
import { fakeNotesServer, note } from "#/test/notes";
import { renderApp } from "#/test/renderApp";
import type { NoteOwner } from "./api";

const ann: NoteOwner = { id: "u-ann", slug: "ann", name: "Ann" };
const carl: NoteOwner = { id: "u-carl", slug: "carl", name: null };

/** The accessible names of the cards' links, in grid order. */
function cardNames() {
	return screen
		.queryAllByRole("link", { name: /^Open / })
		.map((l) => l.getAttribute("aria-label")?.replace(/^Open /, ""));
}

const panel = () => screen.getByRole("complementary", { name: "Categories" });

/** Bob's notes: his own "Plan", which he shared, and two shared with him. */
function bobsNotes() {
	return fakeNotesServer([
		note("Plan", { shared: true, level: "owner" }),
		note("Groceries", { owner: ann, level: "read", categoryTitle: "Errands" }),
		note("Trip", { owner: carl, level: "edit" }),
	]);
}

describe("shared notes on /notes", () => {
	it("lists them with the share icon, the category title and the owners", async () => {
		const server = bobsNotes();
		const { user, router } = renderApp("/notes");
		await waitFor(() =>
			expect(cardNames()).toEqual(["Trip", "Groceries", "Plan"]),
		);
		expect(server.api.callsTo("GET", "/api/notes")[0].search).toBe(
			"?include=shared",
		);
		expect(screen.getByTitle("Shared by Ann")).toBeInTheDocument();
		// Without a name, the owner's slug.
		expect(screen.getByTitle("Shared by carl")).toBeInTheDocument();
		expect(screen.getByTitle("Shared")).toBeInTheDocument();
		expect(screen.getByTitle("Errands")).toHaveTextContent("Errands");

		const side = within(panel());
		expect(
			side.getByRole("button", { name: "Shared with me, 2 notes" }),
		).toBeInTheDocument();
		const owners = side
			.getAllByRole("button", { name: /^(Ann|carl), / })
			.map((b) => b.getAttribute("aria-label"));
		expect(owners).toEqual(["Ann, 1 note", "carl, 1 note"]);
		expect(
			side.getByRole("button", { name: "Uncategorized, 1 note" }),
		).toBeInTheDocument();

		await user.click(side.getByRole("button", { name: "Ann, 1 note" }));
		await waitFor(() => expect(cardNames()).toEqual(["Groceries"]));
		expect(router.state.location.search).toEqual({
			category: "shared",
			owner: "ann",
		});

		await user.click(
			side.getByRole("button", { name: "Shared with me, 2 notes" }),
		);
		await waitFor(() => expect(cardNames()).toEqual(["Trip", "Groceries"]));
		expect(router.state.location.search).toEqual({ category: "shared" });
	});

	it("shows no Shared with me without shared notes", async () => {
		fakeNotesServer([note("Plan")]);
		renderApp("/notes");
		await waitFor(() => expect(cardNames()).toEqual(["Plan"]));
		expect(
			within(panel()).queryByRole("button", { name: /^Shared with me/ }),
		).toBeNull();
	});

	it("shows Shared with me for an owner who shares nothing", async () => {
		bobsNotes();
		renderApp("/notes?category=shared&owner=zed");
		await waitFor(() => expect(cardNames()).toEqual(["Trip", "Groceries"]));
		expect(
			within(panel()).getByRole("button", { name: /^Shared with me/ }),
		).toHaveAttribute("aria-current", "true");
	});

	it("files a shared note by the user's own archived flag", async () => {
		fakeNotesServer([
			note("Groceries", { owner: ann, level: "read", archived: true }),
		]);
		const { user } = renderApp("/notes");
		await screen.findByText("All notes are archived");
		await user.click(
			within(panel()).getByRole("button", { name: "Archived, 1 note" }),
		);
		await waitFor(() => expect(cardNames()).toEqual(["Groceries"]));
	});

	it("edits a card only with the level edit", async () => {
		bobsNotes();
		renderApp("/notes");
		await waitFor(() => expect(cardNames()).toHaveLength(3));
		expect(screen.queryByRole("button", { name: "Edit Groceries" })).toBeNull();
		expect(screen.getByRole("button", { name: "Edit Trip" })).toBeVisible();
		expect(screen.getByRole("button", { name: "Edit Plan" })).toBeVisible();
	});

	it("starts a new note from Shared with me without a category", async () => {
		bobsNotes();
		renderApp("/notes?category=shared");
		await waitFor(() => expect(cardNames()).toHaveLength(2));
		expect(
			screen.getAllByRole("link", { name: "New note" })[0],
		).toHaveAttribute("href", "/notes/new");
	});
});

describe("a shared note in the editor", () => {
	const menuItems = async () =>
		(await screen.findAllByRole("menuitem")).map((item) => item.textContent);

	it("is read-only with the level read, and pins only for the user", async () => {
		const server = fakeNotesServer([
			note("n1", {
				title: "Groceries",
				owner: ann,
				level: "read",
				categoryTitle: "Errands",
			}),
		]);
		const { user } = renderApp("/notes/n1");
		const content = await screen.findByRole("textbox", { name: "Content" });
		expect(screen.getByText("Shared by Ann")).toBeVisible();
		expect(screen.getByText("Can view")).toBeVisible();
		expect(content).toHaveAttribute("contenteditable", "false");
		expect(screen.getByRole("textbox", { name: "Title" })).toHaveAttribute(
			"readonly",
		);
		expect(screen.getByTitle("Errands")).toHaveTextContent("Errands");
		expect(screen.queryByRole("button", { name: "Add category" })).toBeNull();
		expect(screen.getByRole("button", { name: /^Icon: / })).toBeDisabled();

		await user.click(screen.getByRole("button", { name: "More actions" }));
		expect(await menuItems()).toEqual(["Pin note", "Archive note"]);
		await user.click(screen.getByRole("menuitem", { name: "Pin note" }));
		await waitFor(() => expect(server.notes[0].pinned).toBe(true));
		expect(server.api.callsTo("PATCH", "/api/notes/n1")[0].body).toEqual({
			version: 1,
			pinned: true,
		});
	});

	it("can be changed with the level edit, with symbols only", async () => {
		fakeNotesServer([
			note("n1", { title: "Trip", owner: carl, level: "edit" }),
		]);
		const { user } = renderApp("/notes/n1");
		const content = await screen.findByRole("textbox", { name: "Content" });
		expect(screen.getByText("Shared by carl")).toBeVisible();
		expect(screen.getByText("Can edit")).toBeVisible();
		expect(content).toHaveAttribute("contenteditable", "true");
		expect(screen.queryByRole("button", { name: "Add category" })).toBeNull();

		await user.click(screen.getByRole("button", { name: /^Icon: / }));
		expect(
			(await screen.findAllByRole("tab")).map((tab) => tab.textContent),
		).toEqual(["Symbol"]);
		await user.keyboard("{Escape}");

		await user.click(screen.getByRole("button", { name: "More actions" }));
		expect(await menuItems()).toEqual(["Pin note", "Archive note"]);
	});
});

describe("attachments of a shared note", () => {
	it("are uploaded with the note's ID", async () => {
		const api = mockApi({
			"POST /api/attachments": { status: 201, body: { id: "a1" } },
		});
		await uploadAttachment(new File(["x"], "photo.jpg"), "n1");
		expect(api.callsTo("POST", "/api/attachments")[0].search).toBe(
			"?name=photo.jpg&noteId=n1",
		);
	});
});

describe("sharing a note", () => {
	it("opens the share dialog from the menu, without Public", async () => {
		const server = fakeNotesServer([note("n1", { title: "Groceries" })], [], {
			"GET /api/shares/note/n1": { body: { shares: [], invitations: [] } },
			"GET /api/groups": { body: [] },
			"POST /api/shares/note/n1/invitations": {
				status: 201,
				body: {
					id: "i1",
					email: "bob@example.org",
					level: "edit",
					expiresAt: "2026-12-31T00:00:00Z",
				},
			},
		});
		const { user } = renderApp("/notes/n1");
		await screen.findByRole("textbox", { name: "Content" });
		await user.click(screen.getByRole("button", { name: "More actions" }));
		await user.click(
			await screen.findByRole("menuitem", { name: "Share note" }),
		);
		const dialog = await screen.findByRole("dialog", {
			name: "Share Groceries",
		});
		expect(within(dialog).queryByText("Public")).toBeNull();
		await user.selectOptions(within(dialog).getByLabelText("Access"), "edit");
		await user.type(
			within(dialog).getByLabelText("Invite by email address"),
			"bob@example.org",
		);
		await user.click(within(dialog).getByRole("button", { name: "Invite" }));
		await waitFor(() =>
			expect(
				server.api.callsTo("POST", "/api/shares/note/n1/invitations")[0]?.body,
			).toMatchObject({ email: "bob@example.org", level: "edit" }),
		);
	});
});
