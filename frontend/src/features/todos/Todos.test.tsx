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
		prefs: { showCompleted: false, view: "list" },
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
			let prefs = body as TodoProject["prefs"];
			state.projects = state.projects.map((p) => {
				if (p.id !== "home") return p;
				prefs = { ...p.prefs, ...prefs };
				return { ...p, prefs };
			});
			return { body: prefs };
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
			"All todos",
			"Home, 3 open",
			"Garden",
			"Work",
		]);
		fireEvent.click(within(nav).getByRole("button", { name: "Collapse Home" }));
		expect(within(nav).getAllByRole("link")).toHaveLength(3);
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

describe("project board", () => {
	const onBoard = (fields: Partial<TodoProject> = {}) =>
		project("home", {
			title: "Home",
			prefs: { showCompleted: false, view: "board" },
			...fields,
		});
	const columnNames = () =>
		screen
			.getAllByRole("region")
			.filter((r) => r.hasAttribute("data-column"))
			.map((r) => r.getAttribute("aria-label"));
	const kitchen: TodoSection = { ...garden, id: "kitchen", title: "Kitchen" };

	it("switches to the board, saves it and opens in it again", async () => {
		const { api } = fakeTodos();
		const { user, unmount } = renderApp("/todos/home");
		await screen.findByText("Call plumber");
		expect(screen.getByRole("button", { name: "List" })).toHaveAttribute(
			"aria-pressed",
			"true",
		);
		await user.click(screen.getByRole("button", { name: "Board" }));
		expect(
			await screen.findByRole("region", { name: "Garden" }),
		).toBeInTheDocument();
		await waitFor(() =>
			expect(
				api.callsTo("PUT", "/api/todo-projects/home/prefs")[0]?.body,
			).toEqual({ view: "board" }),
		);
		unmount();
		renderApp("/todos/home");
		expect(
			await screen.findByRole("region", { name: "Garden" }),
		).toBeInTheDocument();
		expect(screen.getByRole("button", { name: "Board" })).toHaveAttribute(
			"aria-pressed",
			"true",
		);
	});

	it("shows No section first, then the sections, with subtasks as a badge", async () => {
		fakeTodos({ projects: [onBoard()] });
		renderApp("/todos/home");
		const column = await screen.findByRole("region", { name: "Garden" });
		expect(columnNames()).toEqual(["No section", "Garden"]);
		expect(within(column).getByText("Mow lawn")).toBeInTheDocument();
		expect(within(column).getByText("0/2")).toBeInTheDocument();
		expect(screen.queryByText("Buy fuel")).toBeNull();
		expect(screen.queryByText("Buy paint")).toBeNull();
	});

	it("leaves out an empty No section column", async () => {
		fakeTodos({
			projects: [onBoard()],
			todos: [todo("mow", { title: "Mow lawn", sectionId: "garden" })],
		});
		renderApp("/todos/home");
		await screen.findByRole("region", { name: "Garden" });
		expect(columnNames()).toEqual(["Garden"]);
	});

	it("moves a card to the next column with the keyboard", async () => {
		const { api } = fakeTodos({ projects: [onBoard()] });
		renderApp("/todos/home");
		const handle = await screen.findByRole("button", {
			name: "Move Call plumber",
		});
		handle.focus();
		await act(async () => {
			fireEvent.keyDown(handle, { key: " " });
		});
		await act(async () => {
			fireEvent.keyDown(handle, { key: "ArrowRight" });
		});
		expect(
			screen.getByText("Moved Call plumber to Garden, position 1 of 2."),
		).toBeInTheDocument();
		fireEvent.keyDown(handle, { key: " " });
		await waitFor(() =>
			expect(api.callsTo("PATCH", "/api/todos/call")[0]?.body).toEqual({
				version: 1,
				sectionId: "garden",
				position: 0,
			}),
		);
	});

	it("counts hidden done cards in the position of a move", async () => {
		const { api } = fakeTodos({
			projects: [onBoard()],
			sections: [kitchen],
			todos: [
				todo("call", { title: "Call plumber" }),
				todo("tiles", { title: "Tiles", sectionId: "kitchen" }),
				todo("paint", {
					title: "Paint",
					sectionId: "kitchen",
					position: 1,
					done: true,
				}),
				todo("sink", { title: "Sink", sectionId: "kitchen", position: 2 }),
			],
		});
		renderApp("/todos/home");
		const handle = await screen.findByRole("button", {
			name: "Move Call plumber",
		});
		handle.focus();
		for (const key of [" ", "ArrowRight", "ArrowDown", "ArrowDown"]) {
			await act(async () => {
				fireEvent.keyDown(handle, { key });
			});
		}
		fireEvent.keyDown(handle, { key: " " });
		await waitFor(() =>
			expect(api.callsTo("PATCH", "/api/todos/call")[0]?.body).toEqual({
				version: 1,
				sectionId: "kitchen",
				position: 3,
			}),
		);
	});

	it("moves a section column with the keyboard", async () => {
		const { api, state } = fakeTodos({
			projects: [onBoard()],
			sections: [kitchen, { ...garden, position: 1 }],
			todos: [],
		});
		api.set({
			"PATCH /api/todo-sections/garden": ({ body }) => {
				const { position } = body as { position: number };
				state.sections = state.sections.map((x) =>
					x.id === "garden" ? { ...x, position: position - 0.5 } : x,
				);
				return { body: { ...garden, position } };
			},
		});
		renderApp("/todos/home");
		const handle = await screen.findByRole("button", {
			name: "Move section Garden",
		});
		handle.focus();
		for (const key of [" ", "ArrowLeft"]) {
			await act(async () => {
				fireEvent.keyDown(handle, { key });
			});
		}
		fireEvent.keyDown(handle, { key: " " });
		await waitFor(() =>
			expect(
				api.callsTo("PATCH", "/api/todo-sections/garden")[0]?.body,
			).toEqual({ position: 0 }),
		);
		expect(columnNames()).toEqual(["Garden", "Kitchen"]);
	});

	it("adds a section as a new column", async () => {
		const { api, state } = fakeTodos({ projects: [onBoard()] });
		api.set({
			"POST /api/todo-sections": ({ body }) => {
				const created = {
					...garden,
					id: "bath",
					position: 1,
					...(body as object),
				};
				state.sections = [...state.sections, created];
				return { status: 201, body: created };
			},
		});
		const { user } = renderApp("/todos/home");
		await screen.findByRole("region", { name: "Garden" });
		await user.click(screen.getByRole("button", { name: "Add section" }));
		await user.type(
			screen.getByRole("textbox", { name: "Section name" }),
			"Bathroom{Enter}",
		);
		expect(
			await screen.findByRole("region", { name: "Bathroom" }),
		).toBeInTheDocument();
		expect(columnNames()).toEqual(["No section", "Garden", "Bathroom"]);
		expect(api.callsTo("POST", "/api/todo-sections")[0].body).toEqual({
			projectId: "home",
			title: "Bathroom",
		});
	});
});

describe("recurring todos", () => {
	const tooltip = "Repeats in another app. Tick it off there.";
	const water = todo("water", {
		title: "Water plants",
		recurring: true,
		position: 2,
	});

	it("can't be ticked off on the list, and show the Repeats icon", async () => {
		fakeTodos({ todos: [todo("call", { title: "Call plumber" }), water] });
		renderApp("/todos/home");
		await screen.findByText("Water plants");
		const box = screen.getByRole("checkbox", {
			name: "Water plants, priority Normal",
		});
		expect(box).toBeDisabled();
		expect(box.closest("label")).toHaveAttribute("title", tooltip);
		expect(screen.getAllByTitle("Repeats")).toHaveLength(1);
		expect(
			screen.getByRole("checkbox", { name: "Call plumber, priority Normal" }),
		).toBeEnabled();
	});

	it("can't be ticked off on the board", async () => {
		fakeTodos({
			projects: [
				project("home", {
					title: "Home",
					prefs: { showCompleted: false, view: "board" },
				}),
			],
			todos: [water],
		});
		renderApp("/todos/home");
		await screen.findByText("Water plants");
		expect(
			screen.getByRole("checkbox", { name: "Water plants, priority Normal" }),
		).toBeDisabled();
		expect(screen.getByTitle("Repeats")).toBeInTheDocument();
	});

	it("can't be ticked off in the dialog, also as a subtask", async () => {
		fakeTodos({
			todos: [
				todo("mow", { title: "Mow lawn" }),
				{ ...water, parentId: "mow" },
				todo("oil", { title: "Oil blade", parentId: "mow", position: 3 }),
			],
		});
		const { user } = renderApp("/todos/home");
		await user.click(await screen.findByText("Mow lawn"));
		const dialog = await screen.findByRole("dialog");
		const sub = within(dialog).getByRole("checkbox", {
			name: "Water plants, priority Normal",
		});
		expect(sub).toBeDisabled();
		expect(sub.closest("label")).toHaveAttribute("title", tooltip);
		expect(
			within(dialog).getByRole("checkbox", {
				name: "Oil blade, priority Normal",
			}),
		).toBeEnabled();
		await user.click(
			within(dialog).getByRole("button", { name: /Water plants/ }),
		);
		await waitFor(() =>
			expect(
				within(screen.getByRole("dialog")).getByRole("textbox", {
					name: "Title",
				}),
			).toHaveValue("Water plants"),
		);
		const own = within(screen.getByRole("dialog")).getByRole("checkbox", {
			name: "Water plants, priority Normal",
		});
		expect(own).toBeDisabled();
		expect(
			within(screen.getByRole("dialog")).getByTitle("Repeats"),
		).toBeInTheDocument();
	});
});
