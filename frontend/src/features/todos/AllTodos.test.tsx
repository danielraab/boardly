import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { TodoPrefs, User } from "#/features/auth/session";
import { apiError, mockApi, signedIn } from "#/test/api";
import { renderApp } from "#/test/renderApp";
import type { ListedTodo, Todo, TodoProject } from "./api";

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
		level: "owner",
		createdAt: "2026-12-01T10:00:00.000Z",
		updatedAt: "2026-12-01T10:00:00.000Z",
		...fields,
	};
}

function todo(id: string, fields: Partial<ListedTodo> = {}): ListedTodo {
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
		sectionPosition: -1,
		subtaskCount: 0,
		subtaskDoneCount: 0,
		...fields,
	};
}

const bob = { id: "bob", slug: "bob", name: "Bob" };
const day = (date: string) => ({ date, time: null, timeZone: null });

/**
 * Ann's "Home" and "Work" and Bob's "Club", shared with her at the level
 * read. "Pay invoice" is overdue, "Mow lawn" has no date and the subtasks
 * "Buy fuel" (upcoming) and the done "Rake leaves".
 */
function fakeAll({
	me = {},
	todos = [
		todo("invoice", {
			title: "Pay invoice",
			projectId: "work",
			due: day("2020-01-01"),
		}),
		todo("mow", { title: "Mow lawn", subtaskCount: 2, subtaskDoneCount: 1 }),
		todo("fuel", {
			title: "Buy fuel",
			parentId: "mow",
			due: day("2099-01-01"),
		}),
		todo("rake", { title: "Rake leaves", parentId: "mow", done: true }),
		todo("room", { title: "Book room", projectId: "club" }),
	],
}: {
	me?: Partial<User>;
	todos?: ListedTodo[];
} = {}) {
	const user = signedIn(me).body as User;
	const state = { user, todos };
	const api = mockApi({
		"GET /api/me": () => ({ body: state.user }),
		"PATCH /api/me": ({ body }) => {
			const patch = body as {
				todoPrefs?: Partial<TodoPrefs>;
				inboxProjectId?: string | null;
			};
			state.user = {
				...state.user,
				...("inboxProjectId" in patch
					? { inboxProjectId: patch.inboxProjectId ?? null }
					: {}),
				todoPrefs: { ...state.user.todoPrefs, ...patch.todoPrefs },
			};
			return { body: state.user };
		},
		"GET /api/todo-projects": {
			body: [
				project("home", { title: "Home" }),
				project("work", { title: "Work", position: 1 }),
				project("club", { title: "Club", level: "read", owner: bob }),
			],
		},
		"GET /api/todos": ({ url }) => ({
			body: {
				todos: state.todos.filter(
					(t) =>
						(url.searchParams.get("shared") !== "false" ||
							t.projectId !== "club") &&
						(!t.done ||
							(url.searchParams.get("done") === "recent" &&
								t.completedAt !== null &&
								Date.parse(t.completedAt) >= Date.now() - 7 * 86_400_000)),
				),
			},
		}),
		"POST /api/todos": ({ body }) => {
			const created = todo(`t${state.todos.length}`, body as Partial<Todo>);
			state.todos = [...state.todos, created];
			return { status: 201, body: created };
		},
	});
	for (const id of ["home", "work", "club"]) {
		api.set({
			[`GET /api/todo-projects/${id}/todos`]: () => ({
				body: {
					sections: [],
					todos: state.todos.filter((t) => t.projectId === id),
				},
			}),
		});
	}
	for (const t of state.todos) {
		api.set({
			[`GET /api/todos/${t.id}`]: () => ({
				body: state.todos.find((x) => x.id === t.id),
			}),
			[`PATCH /api/todos/${t.id}`]: ({ body }) => {
				const { version, ...fields } = body as Partial<Todo> & {
					version: number;
				};
				const current = state.todos.find((x) => x.id === t.id) as ListedTodo;
				if (version !== current.version) {
					return apiError(409, "version_conflict");
				}
				const updated = { ...current, ...fields, version: version + 1 };
				state.todos = state.todos.map((x) => (x.id === t.id ? updated : x));
				return { body: { todo: updated, changed: [] } };
			},
		});
	}
	return { api, state };
}

/** The headings of the groups, and the titles of their rows. */
function groups() {
	return [
		...document.querySelectorAll('section[aria-labelledby^="todos-group-"]'),
	].map((section) => [
		section.querySelector("h3")?.firstChild?.textContent,
		...[...section.querySelectorAll("[data-row-open]")].map(
			(b) => b.textContent,
		),
	]);
}

describe("all todos", () => {
	it("groups the todos of all projects by due date", async () => {
		fakeAll();
		renderApp("/todos");
		expect(
			await screen.findByRole("heading", { name: "All todos" }),
		).toBeInTheDocument();
		await waitFor(() =>
			expect(groups()).toEqual([
				["Overdue", "Pay invoice"],
				["Upcoming", "Mow lawn › Buy fuel"],
				["No date", "Mow lawn", "Book room"],
			]),
		);
		const invoice = screen
			.getByText("Pay invoice")
			.closest("li") as HTMLElement;
		expect(
			within(invoice).getByRole("link", { name: "Open project Work" }),
		).toHaveAttribute("href", "/todos/work");
		expect(
			screen.getByRole("checkbox", { name: "Book room, priority Normal" }),
		).toBeDisabled();
	});

	it("splits todos with a date into today, tomorrow and upcoming", async () => {
		const local = (offset: number) => {
			const d = new Date();
			d.setDate(d.getDate() + offset);
			const pad = (n: number) => String(n).padStart(2, "0");
			return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
		};
		fakeAll({
			me: {
				todoPrefs: {
					includeShared: true,
					showSubtasks: true,
					showCompleted: true,
				},
			},
			todos: [
				todo("later", { title: "Mow lawn", due: day(local(5)) }),
				todo("today", { title: "Call plumber", due: day(local(0)) }),
				todo("tomorrow", { title: "Water roses", due: day(local(1)) }),
				todo("paint", {
					title: "Buy paint",
					due: day(local(-1)),
					done: true,
					completedAt: new Date().toISOString(),
				}),
				todo("fence", {
					title: "Fix fence",
					due: day(local(-11)),
					done: true,
					completedAt: new Date(Date.now() - 10 * 86_400_000).toISOString(),
				}),
				todo("bike", { title: "Fix bike" }),
			],
		});
		renderApp("/todos");
		await waitFor(() =>
			expect(groups()).toEqual([
				["Earlier", "Buy paint"],
				["Today", "Call plumber"],
				["Tomorrow", "Water roses"],
				["Upcoming", "Mow lawn"],
				["No date", "Fix bike"],
			]),
		);
		// Completed 10 days ago: not loaded at all.
		expect(screen.queryByText("Fix fence")).toBeNull();
		expect(
			screen.getByRole("switch", { name: "Recently completed" }),
		).toBeChecked();
	});

	it("highlights All todos in the side panel with its count", async () => {
		fakeAll();
		renderApp("/todos");
		const nav = await screen.findByRole("navigation", { name: "Projects" });
		const link = within(nav).getByRole("link", { name: /^All todos/ });
		await waitFor(() => expect(link.textContent).toBe("All todos, 4 open"));
		expect(link).toHaveAttribute("aria-current", "page");
	});

	it("leaves out shared projects and saves the switch", async () => {
		const { api } = fakeAll();
		const { user } = renderApp("/todos");
		await screen.findByText("Book room");
		await user.click(screen.getByRole("switch", { name: "Include shared" }));
		await waitFor(() => expect(screen.queryByText("Book room")).toBeNull());
		expect(api.callsTo("PATCH", "/api/me")[0].body).toEqual({
			todoPrefs: { includeShared: false },
		});
		expect(
			api.calls.some(
				(c) => c.path === "/api/todos" && c.search.includes("shared=false"),
			),
		).toBe(true);
	});

	it("hides subtasks and shows their count", async () => {
		fakeAll({
			me: {
				todoPrefs: {
					includeShared: true,
					showSubtasks: false,
					showCompleted: false,
				},
			},
		});
		renderApp("/todos");
		await waitFor(() =>
			expect(groups()).toEqual([
				["Overdue", "Pay invoice"],
				["No date", "Mow lawn", "Book room"],
			]),
		);
		expect(screen.getByText("1/2")).toBeInTheDocument();
	});

	it("completes a todo and undoes it", async () => {
		const { api } = fakeAll();
		const { user } = renderApp("/todos");
		await user.click(
			await screen.findByRole("checkbox", {
				name: "Pay invoice, priority Normal",
			}),
		);
		await waitFor(() =>
			expect(api.callsTo("PATCH", "/api/todos/invoice")[0]?.body).toEqual({
				version: 1,
				done: true,
			}),
		);
		const toast = (await screen.findByText("Completed “Pay invoice”"))
			.parentElement as HTMLElement;
		await waitFor(() => expect(screen.queryByText("Pay invoice")).toBeNull(), {
			timeout: 3000,
		});
		await user.click(within(toast).getByRole("button", { name: "Undo" }));
		await waitFor(() =>
			expect(api.callsTo("PATCH", "/api/todos/invoice")[1]?.body).toEqual({
				version: 2,
				done: false,
			}),
		);
		expect(await screen.findByText("Pay invoice")).toBeInTheDocument();
	}, 10_000);

	it("adds a todo to the inbox", async () => {
		const { api } = fakeAll({ me: { inboxProjectId: "work" } });
		const { user } = renderApp("/todos");
		await user.click(await screen.findByRole("button", { name: "Add todo" }));
		expect(screen.getByRole("combobox", { name: "Project" })).toHaveValue(
			"work",
		);
		await user.type(
			screen.getByRole("textbox", { name: "Todo name" }),
			"Buy stamps{Enter}",
		);
		await waitFor(() =>
			expect(api.callsTo("POST", "/api/todos")[0]?.body).toEqual({
				projectId: "work",
				title: "Buy stamps",
				due: null,
				priority: "normal",
			}),
		);
		expect(await screen.findByText("Buy stamps")).toBeInTheDocument();
	});

	it("asks for a project without an inbox", async () => {
		const { api } = fakeAll();
		const { user } = renderApp("/todos");
		await user.click(await screen.findByRole("button", { name: "Add todo" }));
		const select = screen.getByRole("combobox", { name: "Project" });
		expect(select).toHaveValue("");
		expect(within(select).queryByRole("option", { name: "Club" })).toBeNull();
		await user.type(
			screen.getByRole("textbox", { name: "Todo name" }),
			"Draft",
		);
		expect(screen.getByRole("button", { name: "Add" })).toBeDisabled();
		await user.selectOptions(select, "home");
		await user.click(screen.getByRole("button", { name: "Add" }));
		await waitFor(() =>
			expect(api.callsTo("POST", "/api/todos")[0]?.body).toMatchObject({
				projectId: "home",
				title: "Draft",
			}),
		);
		expect(select).toHaveValue("home");
	});

	it("opens a todo by its address", async () => {
		fakeAll();
		const { user, router } = renderApp("/todos?todo=fuel");
		const dialog = await screen.findByRole("dialog");
		expect(
			await within(dialog).findByRole("textbox", { name: "Title" }),
		).toHaveValue("Buy fuel");
		await user.click(within(dialog).getByRole("button", { name: "Close" }));
		await waitFor(() => expect(router.state.location.search).toEqual({}));
	});
});

describe("inbox", () => {
	it("marks an own project as the inbox, not a shared one", async () => {
		const { api } = fakeAll();
		const { user } = renderApp("/todos");
		const nav = await screen.findByRole("navigation", { name: "Projects" });
		// A project shared at the level read has no menu at all.
		await within(nav).findByRole("button", { name: "Actions for Work" });
		expect(
			within(nav).queryByRole("button", { name: "Actions for Club" }),
		).toBeNull();
		await user.click(
			within(nav).getByRole("button", { name: "Actions for Work" }),
		);
		await user.click(
			await screen.findByRole("menuitem", { name: "Set as inbox" }),
		);
		await waitFor(() =>
			expect(api.callsTo("PATCH", "/api/me")[0]?.body).toEqual({
				inboxProjectId: "work",
			}),
		);
		expect(
			await within(nav).findByRole("img", { name: "Inbox" }),
		).toBeInTheDocument();
		await user.click(
			within(nav).getByRole("button", { name: "Actions for Work" }),
		);
		await user.click(
			await screen.findByRole("menuitem", { name: "Remove as inbox" }),
		);
		await waitFor(() =>
			expect(api.callsTo("PATCH", "/api/me")[1]?.body).toEqual({
				inboxProjectId: null,
			}),
		);
	});
});
