import {
	act,
	fireEvent,
	screen,
	waitFor,
	within,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { apiError, mockApi, signedIn } from "#/test/api";
import { renderApp } from "#/test/renderApp";
import type { Todo, TodoProject, TodoSection } from "./api";

function project(id: string, fields: Partial<TodoProject> = {}): TodoProject {
	return {
		id,
		parentId: null,
		title: id,
		color: null,
		position: 0,
		openCount: 0,
		todoCount: 0,
		prefs: { showCompleted: false },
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

const garden: TodoSection = {
	id: "garden",
	projectId: "home",
	title: "Garden",
	position: 0,
	todoCount: 2,
	createdAt: "2026-12-01T10:00:00.000Z",
	updatedAt: "2026-12-01T10:00:00.000Z",
};

/** A small todos server: projects, one project's todos, and changes. */
function fakeTodos({
	projects = [project("home", { title: "Home", openCount: 3, todoCount: 5 })],
	sections = [garden],
	todos = [
		todo("call", { title: "Call plumber", position: 0 }),
		todo("paint", { title: "Buy paint", position: 1, done: true }),
		todo("mow", { title: "Mow lawn", sectionId: "garden" }),
		todo("fuel", {
			title: "Buy fuel",
			sectionId: "garden",
			parentId: "mow",
		}),
		todo("blade", {
			title: "Sharpen blade",
			sectionId: "garden",
			parentId: "mow",
			position: 1,
		}),
	],
}: {
	projects?: TodoProject[];
	sections?: TodoSection[];
	todos?: Todo[];
} = {}) {
	const state = { projects, sections, todos };
	const below = (id: string): Todo[] =>
		state.todos
			.filter((t) => t.parentId === id)
			.flatMap((t) => [t, ...below(t.id)]);
	const api = mockApi({
		"GET /api/me": signedIn(),
		"GET /api/todo-projects": () => ({ body: state.projects }),
		"GET /api/todo-projects/home/todos": () => ({
			body: { sections: state.sections, todos: state.todos },
		}),
		"PUT /api/todo-projects/home/prefs": ({ body }) => {
			state.projects = state.projects.map((p) =>
				p.id === "home" ? { ...p, prefs: body as TodoProject["prefs"] } : p,
			);
			return { body };
		},
		"POST /api/todo-projects": ({ body }) => {
			const created = project("new", body as Partial<TodoProject>);
			state.projects = [...state.projects, created];
			return { status: 201, body: created };
		},
		"POST /api/todos": ({ body }) => {
			const fields = body as Partial<Todo>;
			const created = todo(`t${state.todos.length}`, {
				...fields,
				position: 99,
			});
			state.todos = [...state.todos, created];
			return { status: 201, body: created };
		},
	});
	for (const t of state.todos) {
		api.set({
			[`PATCH /api/todos/${t.id}`]: ({ body }) => {
				const { version, ...fields } = body as Partial<Todo> & {
					version: number;
				};
				const current = state.todos.find((x) => x.id === t.id) as Todo;
				if (version !== current.version) {
					return apiError(409, "version_conflict");
				}
				const updated = { ...current, ...fields, version: version + 1 };
				const changed =
					fields.done === true
						? below(t.id)
								.filter((x) => !x.done)
								.map((x) => ({ ...x, done: true, version: x.version + 1 }))
						: [];
				const byId = new Map(
					[updated, ...changed].map((x) => [x.id, x] as const),
				);
				state.todos = state.todos.map((x) => byId.get(x.id) ?? x);
				return { body: { todo: updated, changed } };
			},
		});
	}
	return { api, state };
}

const titles = () =>
	screen
		.queryAllByRole("button")
		.filter((b) => b.hasAttribute("data-row-open"))
		.map((b) => b.firstElementChild?.textContent);

afterEach(() => {
	vi.useRealTimers();
});

describe("todos page", () => {
	it("sends signed-out visitors to /login", async () => {
		mockApi();
		const { router } = renderApp("/todos");
		await waitFor(() => expect(router.state.location.pathname).toBe("/login"));
	});

	it("invites to create the first project", async () => {
		fakeTodos({ projects: [] });
		renderApp("/todos");
		expect(
			await screen.findByRole("heading", { name: "Start with a project" }),
		).toBeInTheDocument();
		await waitFor(() => expect(document.title).toBe("Todos - Boardly"));
	});

	it("shows the projects as a tree with their open counts", async () => {
		fakeTodos({
			projects: [
				project("home", { title: "Home", openCount: 3 }),
				project("work", { title: "Work", position: 1 }),
				project("garden", { title: "Garden", parentId: "home" }),
			],
		});
		renderApp("/todos");
		const nav = await screen.findByRole("navigation", { name: "Projects" });
		const links = within(nav).getAllByRole("link");
		expect(links.map((l) => l.textContent)).toEqual([
			"Home, 3 open",
			"Garden",
			"Work",
		]);
		fireEvent.click(within(nav).getByRole("button", { name: "Collapse Home" }));
		expect(within(nav).getAllByRole("link")).toHaveLength(2);
	});

	it("creates a project and opens it", async () => {
		const { api } = fakeTodos({ projects: [] });
		const { user, router } = renderApp("/todos");
		await screen.findByRole("heading", { name: "Start with a project" });
		await user.click(screen.getAllByRole("button", { name: "New project" })[0]);
		const dialog = await screen.findByRole("dialog");
		await user.type(within(dialog).getByLabelText("Name"), "Trip");
		await user.click(
			within(dialog).getByRole("button", { name: "Create project" }),
		);
		await waitFor(() =>
			expect(router.state.location.pathname).toBe("/todos/new"),
		);
		expect(api.callsTo("POST", "/api/todo-projects")[0].body).toEqual({
			title: "Trip",
			color: null,
			parentId: null,
		});
	});

	it("says how much a project's deletion takes with it", async () => {
		fakeTodos({
			projects: [
				project("home", { title: "Home", todoCount: 2 }),
				project("garden", { title: "Garden", parentId: "home", todoCount: 3 }),
			],
		});
		const { user } = renderApp("/todos");
		await user.click(
			await screen.findByRole("button", { name: "Actions for Home" }),
		);
		await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
		expect(
			await screen.findByText(
				"This also deletes 1 subproject and 5 todos. This can't be undone.",
			),
		).toBeInTheDocument();
	});

	it("shows not found for an unknown project", async () => {
		fakeTodos();
		renderApp("/todos/nope");
		expect(
			await screen.findByRole("heading", { name: "Page not found" }),
		).toBeInTheDocument();
	});
});

describe("project list", () => {
	it("groups todos by section with subtasks and hides done ones", async () => {
		fakeTodos();
		renderApp("/todos/home");
		await screen.findByText("Call plumber");
		expect(titles()).toEqual([
			"Call plumber",
			"Mow lawn",
			"Buy fuel",
			"Sharpen blade",
		]);
		expect(
			screen.getByRole("heading", { level: 3, name: "Garden" }),
		).toBeInTheDocument();
		expect(screen.getByText("0/2")).toBeInTheDocument();
		await waitFor(() => expect(document.title).toBe("Home - Boardly"));
	});

	it("shows completed todos when switched on and saves the preference", async () => {
		const { api } = fakeTodos();
		const { user } = renderApp("/todos/home");
		await screen.findByText("Call plumber");
		await user.click(screen.getByRole("switch", { name: "Show completed" }));
		expect(await screen.findByText("Buy paint")).toBeInTheDocument();
		expect(api.callsTo("PUT", "/api/todo-projects/home/prefs")[0].body).toEqual(
			{ showCompleted: true },
		);
	});

	it("completes a todo with its subtasks and undoes it", async () => {
		const { api } = fakeTodos();
		const { user } = renderApp("/todos/home");
		await user.click(
			await screen.findByRole("checkbox", {
				name: "Mow lawn, priority Normal",
			}),
		);
		expect(
			screen.getByRole("checkbox", { name: "Buy fuel, priority Normal" }),
		).toBeChecked();
		await waitFor(() =>
			expect(api.callsTo("PATCH", "/api/todos/mow")[0]?.body).toEqual({
				version: 1,
				done: true,
			}),
		);
		const toast = (await screen.findByText("Completed “Mow lawn”"))
			.parentElement as HTMLElement;
		await waitFor(() => expect(screen.queryByText("Mow lawn")).toBeNull(), {
			timeout: 3000,
		});
		await user.click(within(toast).getByRole("button", { name: "Undo" }));
		await waitFor(() =>
			expect(api.callsTo("PATCH", "/api/todos/mow")[1]?.body).toEqual({
				version: 2,
				done: false,
			}),
		);
		await waitFor(() =>
			expect(api.callsTo("PATCH", "/api/todos/fuel")[0]?.body).toEqual({
				version: 2,
				done: false,
			}),
		);
		expect(await screen.findByText("Mow lawn")).toBeInTheDocument();
	}, 10_000);

	it("says when a todo was changed elsewhere", async () => {
		const { state } = fakeTodos();
		const { user } = renderApp("/todos/home");
		await screen.findByText("Call plumber");
		state.todos = state.todos.map((t) =>
			t.id === "call" ? { ...t, version: 4 } : t,
		);
		await user.click(
			screen.getByRole("checkbox", { name: "Call plumber, priority Normal" }),
		);
		expect(
			await screen.findByText(
				"This todo was changed elsewhere. The current version is shown.",
			),
		).toBeInTheDocument();
		await waitFor(() =>
			expect(
				screen.getByRole("checkbox", { name: "Call plumber, priority Normal" }),
			).not.toBeChecked(),
		);
	});

	it("adds todos one after the other with Enter", async () => {
		const { api } = fakeTodos();
		const { user } = renderApp("/todos/home");
		await screen.findByText("Call plumber");
		const [first] = screen.getAllByRole("button", { name: "Add todo" });
		await user.click(first);
		const field = screen.getByRole("textbox", { name: "Todo name" });
		expect(screen.getByRole("button", { name: "Add" })).toBeDisabled();
		await user.type(field, "Fix the gate{Enter}");
		await waitFor(() =>
			expect(api.callsTo("POST", "/api/todos")[0]?.body).toEqual({
				projectId: "home",
				title: "Fix the gate",
				due: null,
				priority: "normal",
				sectionId: null,
				parentId: null,
			}),
		);
		await waitFor(() => expect(field).toHaveValue(""));
		expect(field).toHaveFocus();
		await user.keyboard("{Escape}");
		expect(screen.queryByRole("textbox", { name: "Todo name" })).toBeNull();
	});

	it("makes a todo a subtask of the one above with Tab", async () => {
		const { api } = fakeTodos({
			sections: [],
			todos: [
				todo("mow", { title: "Mow lawn" }),
				todo("fuel", { title: "Buy fuel", position: 1 }),
			],
		});
		renderApp("/todos/home");
		await screen.findByText("Buy fuel");
		const row = screen
			.getAllByRole("button")
			.find((b) => b.textContent === "Buy fuel") as HTMLElement;
		row.focus();
		fireEvent.keyDown(row, { key: "Tab" });
		await waitFor(() =>
			expect(api.callsTo("PATCH", "/api/todos/fuel")[0]?.body).toEqual({
				version: 1,
				sectionId: null,
				parentId: "mow",
				position: 1_000_000,
			}),
		);
	});

	it("opens a todo in a dialog with ?todo= and closes it", async () => {
		fakeTodos();
		const { user, router } = renderApp("/todos/home");
		await user.click(await screen.findByText("Buy fuel"));
		await waitFor(() =>
			expect(router.state.location.search).toEqual({ todo: "fuel" }),
		);
		const dialog = await screen.findByRole("dialog");
		expect(within(dialog).getByRole("textbox", { name: "Title" })).toHaveValue(
			"Buy fuel",
		);
		expect(
			within(dialog).getByRole("button", { name: "Mow lawn" }),
		).toBeInTheDocument();
		await user.click(within(dialog).getByRole("button", { name: "Close" }));
		await waitFor(() => expect(router.state.location.search).toEqual({}));
	});

	it("closes the dialog for a todo that isn't in the project", async () => {
		fakeTodos();
		const { router } = renderApp("/todos/home?todo=gone");
		await screen.findByText("Call plumber");
		await waitFor(() => expect(router.state.location.search).toEqual({}));
	});

	it("saves the title a second after the last change", async () => {
		const { api } = fakeTodos();
		const { user } = renderApp("/todos/home?todo=call");
		const field = await screen.findByRole("textbox", { name: "Title" });
		await user.clear(field);
		await user.type(field, "Call the plumber");
		expect(api.callsTo("PATCH", "/api/todos/call")).toHaveLength(0);
		await waitFor(
			() =>
				expect(api.callsTo("PATCH", "/api/todos/call")[0]?.body).toEqual({
					version: 1,
					title: "Call the plumber",
				}),
			{ timeout: 2500 },
		);
	});
});

describe("drag and drop by keyboard", () => {
	it("moves a todo into the section above with the arrow keys", async () => {
		const { api } = fakeTodos({
			sections: [garden],
			todos: [
				todo("call", { title: "Call plumber" }),
				todo("mow", { title: "Mow lawn", sectionId: "garden" }),
			],
		});
		renderApp("/todos/home");
		const handle = await screen.findByRole("button", {
			name: "Move Call plumber",
		});
		handle.focus();
		await act(async () => {
			fireEvent.keyDown(handle, { key: " " });
		});
		fireEvent.keyDown(handle, { key: "ArrowDown" });
		fireEvent.keyDown(handle, { key: "ArrowDown" });
		fireEvent.keyDown(handle, { key: " " });
		await waitFor(() =>
			expect(api.callsTo("PATCH", "/api/todos/call")[0]?.body).toEqual({
				version: 1,
				sectionId: "garden",
				parentId: null,
				position: 1,
			}),
		);
	});
});
