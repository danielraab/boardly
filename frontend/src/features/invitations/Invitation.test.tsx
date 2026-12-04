import { screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { apiError, mockApi, signedIn } from "#/test/api";
import { viewData } from "#/test/dashboards";
import { renderApp } from "#/test/renderApp";

const preview = {
	type: "dashboard",
	title: "Work",
	inviterName: "Ann",
	level: "read",
};

describe("invitation page", () => {
	it("sends signed-out visitors to /login and back", async () => {
		const { router } = renderApp("/invitation?token=abc");
		await waitFor(() => expect(router.state.location.pathname).toBe("/login"));
		expect(router.state.location.search).toEqual({
			redirect: "/invitation?token=abc",
		});
	});

	it("shows who invited the user and goes to the dashboard after accepting", async () => {
		const api = mockApi({
			"GET /api/me": signedIn({ id: "u2", slug: "bob" }),
			"POST /api/invitations/preview": { body: preview },
			"POST /api/invitations/accept": {
				body: { type: "dashboard", ownerSlug: "ann", slug: "work" },
			},
			"GET /api/u/ann/work": {
				body: viewData([], {
					dashboard: { slug: "work", title: "Work" },
					isOwner: false,
				}),
			},
		});
		const { user, router } = renderApp("/invitation?token=abc");
		expect(
			await screen.findByText('Ann invited you to view the dashboard "Work".'),
		).toBeVisible();
		expect(api.callsTo("POST", "/api/invitations/accept")).toHaveLength(0);
		await user.click(screen.getByRole("button", { name: "Accept" }));
		await waitFor(() =>
			expect(router.state.location.pathname).toBe("/ann/work"),
		);
		expect(api.callsTo("POST", "/api/invitations/preview")[0].body).toEqual({
			token: "abc",
		});
		expect(api.callsTo("POST", "/api/invitations/accept")[0].body).toEqual({
			token: "abc",
		});
	});

	it("says when the invitation is to edit", async () => {
		mockApi({
			"GET /api/me": signedIn({ id: "u2", slug: "bob" }),
			"POST /api/invitations/preview": { body: { ...preview, level: "edit" } },
		});
		renderApp("/invitation?token=abc");
		expect(
			await screen.findByText('Ann invited you to edit the dashboard "Work".'),
		).toBeVisible();
	});

	it("goes to the group after accepting a group invitation", async () => {
		mockApi({
			"GET /api/me": signedIn({ id: "u2" }),
			"POST /api/invitations/preview": {
				body: {
					type: "group",
					title: "Family",
					inviterName: "Ann",
					role: "member",
				},
			},
			"POST /api/invitations/accept": {
				body: { type: "group", groupId: "g1" },
			},
			"GET /api/groups/g1": {
				body: {
					id: "g1",
					name: "Family",
					role: "member",
					memberCount: 1,
					members: [],
				},
			},
		});
		const { user, router } = renderApp("/invitation?token=abc");
		expect(
			await screen.findByText('Ann invited you to join the group "Family".'),
		).toBeVisible();
		await user.click(screen.getByRole("button", { name: "Accept" }));
		await waitFor(() =>
			expect(router.state.location.search).toEqual({ group: "g1" }),
		);
		expect(router.state.location.pathname).toBe("/groups");
	});

	it("opens the shared folder after accepting a folder invitation", async () => {
		mockApi({
			"GET /api/me": signedIn({ id: "u2" }),
			"POST /api/invitations/preview": {
				body: {
					type: "folder",
					title: "Recipes",
					inviterName: "Ann",
					level: "edit",
				},
			},
			"POST /api/invitations/accept": {
				body: { type: "folder", folderId: "f1" },
			},
			"GET /api/favourites": {
				body: {
					node: { id: "f1", kind: "folder", title: "Recipes", children: [] },
					owner: { id: "ann", slug: "ann", name: "Ann" },
					level: "edit",
				},
			},
		});
		const { user, router } = renderApp("/invitation?token=abc");
		expect(
			await screen.findByText(
				'Ann invited you to edit the favourite folder "Recipes".',
			),
		).toBeVisible();
		await user.click(screen.getByRole("button", { name: "Accept" }));
		await waitFor(() =>
			expect(router.state.location.pathname).toBe("/favourites"),
		);
		expect(router.state.location.search).toEqual({ shared: "f1" });
		expect(
			await screen.findByRole("heading", { level: 1, name: "Recipes" }),
		).toBeVisible();
	});

	it("opens the note after accepting a note invitation", async () => {
		mockApi({
			"GET /api/me": signedIn({ id: "u2" }),
			"POST /api/invitations/preview": {
				body: {
					type: "note",
					title: "Groceries",
					inviterName: "Ann",
					level: "read",
				},
			},
			"POST /api/invitations/accept": {
				body: { type: "note", noteId: "n1" },
			},
			"GET /api/note-categories": { body: [] },
			"GET /api/notes/n1": { status: 404, body: { error: "not_found" } },
		});
		const { user, router } = renderApp("/invitation?token=abc");
		expect(
			await screen.findByText('Ann invited you to view the note "Groceries".'),
		).toBeVisible();
		await user.click(screen.getByRole("button", { name: "Accept" }));
		await waitFor(() =>
			expect(router.state.location.pathname).toBe("/notes/n1"),
		);
	});

	it("opens the category after accepting a category invitation", async () => {
		mockApi({
			"GET /api/me": signedIn({ id: "u2" }),
			"POST /api/invitations/preview": {
				body: {
					type: "category",
					title: "Errands",
					inviterName: "Ann",
					level: "read",
				},
			},
			"POST /api/invitations/accept": {
				body: { type: "category", categoryId: "c1" },
			},
			"GET /api/notes": { body: [] },
			"GET /api/note-categories": { body: [] },
		});
		const { user, router } = renderApp("/invitation?token=abc");
		expect(
			await screen.findByText(
				'Ann invited you to view the notes in the category "Errands".',
			),
		).toBeVisible();
		await user.click(screen.getByRole("button", { name: "Accept" }));
		await waitFor(() => expect(router.state.location.pathname).toBe("/notes"));
		expect(router.state.location.search).toEqual({ category: "c1" });
	});

	it("says when the link is no longer valid", async () => {
		mockApi({
			"GET /api/me": signedIn(),
			"POST /api/invitations/preview": apiError(404, "invitation_not_found"),
		});
		renderApp("/invitation?token=old");
		expect(await screen.findByRole("alert")).toHaveTextContent(
			"This invitation is no longer valid.",
		);
		expect(screen.queryByRole("button", { name: "Accept" })).toBeNull();
	});

	it("says to use the invited address without showing it", async () => {
		mockApi({
			"GET /api/me": signedIn(),
			"POST /api/invitations/preview": apiError(
				403,
				"invitation_wrong_account",
			),
		});
		renderApp("/invitation?token=abc");
		const alert = await screen.findByRole("alert");
		expect(alert).toHaveTextContent("Sign in with the address it was sent to.");
		expect(alert.textContent).not.toContain("@");
	});

	it("treats a missing token as invalid", async () => {
		mockApi({ "GET /api/me": signedIn() });
		renderApp("/invitation");
		expect(await screen.findByRole("alert")).toHaveTextContent(
			"This invitation is no longer valid.",
		);
	});
});
