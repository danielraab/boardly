import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { mockApi, signedIn } from "#/test/api";
import { renderApp } from "#/test/renderApp";
import type { Todo, TodoProject } from "./api";

const ann = { id: "u1", slug: "ann", name: "Ann" };
const bob = { id: "u2", slug: "bob", name: "Bob" };

function project(id: string, fields: Partial<TodoProject> = {}): TodoProject {
	return {
		id,
		parentId: null,
		title: id,
		color: null,
		position: 0,
		openCount: 0,
		todoCount: 0,
		prefs: { showCompleted: false, view: "list" },
		owner: bob,
		level: "owner",
		shared: false,
		createdAt: "2026-12-01T10:00:00.000Z",
		updatedAt: "2026-12-01T10:00:00.000Z",
		...fields,
	};
}

function todo(id: string, fields: Partial<Todo> = {}): Todo {
	return {
		id,
		projectId: "home",
		sectionId: null,
		parentId: null,
		position: 0,
		title: id,
		description: null,
		priority: "normal",
		due: null,
		done: false,
		completedAt: null,
		version: 1,
		createdAt: "2026-12-01T10:00:00.000Z",
		updatedAt: "2026-12-01T10:00:00.000Z",
		...fields,
	};
}

/** Bob signed in, with his own "Errands" and Ann's "Home/Garden" shared. */
function fakeShared({
	level = "read",
	view = "list",
	todos = [todo("call", { title: "Call plumber" })],
}: {
	level?: "read" | "edit";
	view?: "list" | "board";
	todos?: Todo[];
} = {}) {
	return mockApi({
		"GET /api/me": signedIn({
			id: "u2",
			email: "bob@example.org",
			slug: "bob",
		}),
		"GET /api/todo-projects": {
			body: [
				project("errands", { title: "Errands", shared: true }),
				project("home", {
					title: "Home",
					owner: ann,
					level,
					openCount: 1,
					prefs: { showCompleted: false, view },
				}),
				project("garden", {
					title: "Garden",
					parentId: "home",
					owner: ann,
					level,
				}),
			],
		},
		"GET /api/todo-projects/home/todos": { body: { sections: [], todos } },
		"GET /api/shares/project/errands": {
			body: { shares: [], invitations: [] },
		},
		"GET /api/groups": { body: [] },
	});
}

const checkbox = () =>
	screen.getByRole("checkbox", { name: "Call plumber, priority Normal" });

describe("shared todo projects", () => {
	it("lists shared projects below the owner's name", async () => {
		fakeShared();
		renderApp("/todos");
		const nav = await screen.findByRole("navigation", { name: "Projects" });
		const shared = within(nav).getByRole("region", { name: "Shared with me" });
		expect(within(shared).getByText("Ann")).toBeVisible();
		expect(
			within(shared)
				.getAllByRole("link")
				.map((l) => l.textContent),
		).toEqual(["Home, 1 open", "Garden"]);
		// Bob's own shared project shows the share icon; Ann's don't.
		const own = within(nav).getByRole("link", { name: /Errands/ });
		expect(within(own).getByRole("img", { name: "Shared" })).toBeVisible();
		expect(within(shared).queryByRole("img", { name: "Shared" })).toBeNull();
		// The shared trees can be collapsed.
		fireEvent.click(
			within(shared).getByRole("button", { name: "Collapse Home" }),
		);
		expect(within(shared).getAllByRole("link")).toHaveLength(1);
	});

	it("shows a project shared to read without editing", async () => {
		fakeShared();
		renderApp("/todos/home");
		expect(await screen.findByText("Shared by Ann")).toBeVisible();
		await waitFor(() => expect(checkbox()).toBeDisabled());
		expect(checkbox().closest("label")).toHaveAttribute(
			"title",
			"You can only view this project",
		);
		expect(screen.queryByRole("button", { name: "Add todo" })).toBeNull();
		expect(screen.queryByRole("button", { name: "Add section" })).toBeNull();
		expect(
			screen.queryByRole("button", { name: "Move Call plumber" }),
		).toBeNull();
		expect(
			screen.queryByRole("button", { name: "Actions for Call plumber" }),
		).toBeNull();
		expect(
			screen.queryByRole("button", { name: "Actions for Home" }),
		).toBeNull();
		// The view stays switchable: it is the user's own preference.
		expect(screen.getByRole("button", { name: "Board" })).toBeEnabled();
	});

	it("shows the board read-only too", async () => {
		fakeShared({ view: "board" });
		renderApp("/todos/home");
		await waitFor(() => expect(checkbox()).toBeDisabled());
		expect(screen.queryByRole("button", { name: "Add todo" })).toBeNull();
		expect(screen.queryByRole("button", { name: "Add section" })).toBeNull();
		expect(
			screen.queryByRole("button", { name: "Move Call plumber" }),
		).toBeNull();
	});

	it("lets editors work on todos, without sharing or changing the project", async () => {
		fakeShared({ level: "edit" });
		const { user } = renderApp("/todos/home");
		await waitFor(() => expect(checkbox()).toBeEnabled());
		expect(screen.getAllByRole("button", { name: "Add todo" }).length).toBe(1);
		// The header's menu; the side panel has the same one.
		const header = screen.getByRole("heading", { level: 2, name: "Home" })
			.parentElement?.parentElement as HTMLElement;
		await user.click(
			within(header).getByRole("button", { name: "Actions for Home" }),
		);
		const menu = await screen.findByRole("menu");
		expect(
			within(menu)
				.getAllByRole("menuitem")
				.map((i) => i.textContent),
		).toEqual(["Add subproject"]);
	});

	it("offers Share project to the owner, without Public", async () => {
		fakeShared();
		const { user } = renderApp("/todos");
		const nav = await screen.findByRole("navigation", { name: "Projects" });
		await user.click(
			within(nav).getByRole("button", { name: "Actions for Errands" }),
		);
		await user.click(
			await screen.findByRole("menuitem", { name: "Share project" }),
		);
		const dialog = await screen.findByRole("dialog");
		expect(
			within(dialog).getByRole("heading", { name: /Errands/ }),
		).toBeVisible();
		expect(within(dialog).queryByText("Public")).toBeNull();
		expect(
			within(dialog).getByText(/Its subprojects and every todo in them/),
		).toBeVisible();
	});

	it("shows who added a todo", async () => {
		fakeShared({
			level: "edit",
			todos: [todo("fence", { title: "Fix fence", createdBy: bob })],
		});
		renderApp("/todos/home?todo=fence");
		const dialog = await screen.findByRole("dialog");
		expect(await within(dialog).findByText("Added by Bob")).toBeVisible();
	});

	it("opens a todo read-only", async () => {
		fakeShared({ todos: [todo("call", { title: "Call plumber" })] });
		renderApp("/todos/home?todo=call");
		const dialog = await screen.findByRole("dialog");
		await waitFor(() =>
			expect(within(dialog).getByLabelText("Title")).toHaveAttribute(
				"readonly",
			),
		);
		expect(
			within(dialog).getByRole("checkbox", {
				name: "Call plumber, priority Normal",
			}),
		).toBeDisabled();
		expect(
			within(dialog).queryByRole("button", { name: "Todo actions" }),
		).toBeNull();
		expect(within(dialog).queryByText("Added by", { exact: false })).toBeNull();
	});
});

describe("shared projects elsewhere", () => {
	it("lists shared projects and project invitations on /shared", async () => {
		mockApi({
			"GET /api/me": signedIn({ id: "u2" }),
			"GET /api/shared-with-me": {
				body: {
					dashboards: [],
					folders: [],
					categories: [],
					notes: [],
					projects: [
						{
							id: "home",
							title: "Home",
							color: "green",
							ownerSlug: "ann",
							ownerName: "Ann",
							level: "edit",
						},
					],
				},
			},
			"GET /api/invitations": {
				body: [
					{
						id: "i1",
						type: "project",
						title: "Club",
						inviterName: "Carol",
						level: "read",
						expiresAt: "2026-12-15T12:00:00.000Z",
					},
				],
			},
		});
		renderApp("/shared");
		expect(
			await screen.findByRole("heading", { name: "Projects" }),
		).toBeVisible();
		expect(screen.getByRole("link", { name: "Home" })).toHaveAttribute(
			"href",
			"/todos/home",
		);
		expect(screen.getByText("Can edit")).toBeVisible();
		expect(
			screen.getByText(
				'Carol invited you to view the todos in the project "Club".',
			),
		).toBeVisible();
	});

	it("opens the project after accepting a project invitation", async () => {
		mockApi({
			"GET /api/me": signedIn({ id: "u2" }),
			"POST /api/invitations/preview": {
				body: {
					type: "project",
					title: "Home",
					inviterName: "Ann",
					level: "edit",
				},
			},
			"POST /api/invitations/accept": {
				body: { type: "project", projectId: "home" },
			},
			"GET /api/todo-projects": { body: [] },
		});
		const { user, router } = renderApp("/invitation?token=abc");
		expect(
			await screen.findByText(
				'Ann invited you to edit the todos in the project "Home".',
			),
		).toBeVisible();
		await user.click(screen.getByRole("button", { name: "Accept" }));
		await waitFor(() =>
			expect(router.state.location.pathname).toBe("/todos/home"),
		);
	});
});
