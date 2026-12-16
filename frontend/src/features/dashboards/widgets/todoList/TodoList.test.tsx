import { act, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { ContentWidget, Widget } from "#/features/dashboards/api";
import type { Todo, TodoProject, TodoSection } from "#/features/todos/api";
import { apiError, mockApi, signedIn } from "#/test/api";
import { section, viewData } from "#/test/dashboards";
import { renderApp } from "#/test/renderApp";
import type { TodoListConfig } from ".";
import { type ListedTodo, listedProjects, todoListRows } from "./list";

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

const later: TodoSection = {
	id: "later",
	projectId: "home",
	title: "Later",
	position: 0,
	todoCount: 1,
	createdAt: "2026-12-01T10:00:00.000Z",
	updatedAt: "2026-12-01T10:00:00.000Z",
};

const homeProject = project("home", { title: "Home" });
const gardenProject = project("garden", { title: "Garden", parentId: "home" });
const homeTodos = [
	todo("fix", { title: "Fix door", sectionId: "later", priority: "urgent" }),
	todo("mow", {
		title: "Mow lawn",
		due: { date: "2026-12-12", time: null, timeZone: null },
	}),
	todo("fuel", {
		title: "Buy fuel",
		parentId: "mow",
		due: { date: "2026-12-11", time: null, timeZone: null },
	}),
	todo("call", {
		title: "Call plumber",
		position: 1,
		due: { date: "2026-12-13", time: null, timeZone: null },
		createdAt: "2026-12-05T10:00:00.000Z",
	}),
	todo("paint", { title: "Buy paint", position: 2, done: true }),
];
const gardenTodos = [
	todo("water", {
		title: "Water roses",
		projectId: "garden",
		due: { date: "2026-12-10", time: null, timeZone: null },
	}),
];

describe("todoListRows", () => {
	const projects = [homeProject, gardenProject];
	const rows = (
		sort: TodoListConfig["sort"],
		includeSubprojects = true,
		count = 10,
	) =>
		todoListRows(
			listedProjects(projects, "home", includeSubprojects),
			(id) =>
				id === "home"
					? { sections: [later], todos: homeTodos }
					: { sections: [], todos: gardenTodos },
			{ sort, includeSubprojects, count },
		).map((r) => `${"-".repeat(r.depth)}${r.title}`);

	it("indents subtasks below their parent and leaves out done todos", () => {
		expect(rows("manual")).toEqual([
			"Mow lawn",
			"-Buy fuel",
			"Call plumber",
			"Fix door",
			"Water roses",
		]);
		expect(rows("manual", false)).toEqual([
			"Mow lawn",
			"-Buy fuel",
			"Call plumber",
			"Fix door",
		]);
	});

	it("sorts siblings and keeps subtasks below their parent", () => {
		expect(rows("due", false)).toEqual([
			"Mow lawn",
			"-Buy fuel",
			"Call plumber",
			"Fix door",
		]);
		expect(rows("priority")).toEqual([
			"Fix door",
			"Water roses",
			"Mow lawn",
			"-Buy fuel",
			"Call plumber",
		]);
		expect(rows("created", false)[0]).toBe("Call plumber");
	});

	it("marks recurring todos", () => {
		const listed = todoListRows(
			listedProjects(projects, "garden", false),
			() => ({
				sections: [],
				todos: gardenTodos.map((t) => ({ ...t, recurring: !t.done })),
			}),
			{ sort: "manual", includeSubprojects: false, count: 10 },
		);
		expect(listed.length).toBeGreaterThan(0);
		expect(listed.every((r) => r.recurring)).toBe(true);
	});

	it("counts subtasks as rows", () => {
		expect(rows("manual", false, 2)).toEqual(["Mow lawn", "-Buy fuel"]);
	});
});

const mowRow: ListedTodo = {
	id: "mow",
	projectId: "home",
	depth: 0,
	title: "Mow lawn",
	priority: "high",
	due: null,
	hasDescription: true,
	version: 1,
	canComplete: true,
};
const fuelRow: ListedTodo = {
	id: "fuel",
	projectId: "home",
	depth: 1,
	title: "Buy fuel",
	priority: "normal",
	due: { date: "2020-01-01", time: null, timeZone: null },
	hasDescription: false,
	version: 1,
	canComplete: true,
};
const callRow: ListedTodo = {
	id: "call",
	projectId: "home",
	depth: 0,
	title: "Call plumber",
	priority: "normal",
	due: null,
	hasDescription: false,
	version: 1,
	canComplete: true,
};

function listWidget(
	config: Partial<TodoListConfig> = {},
	data?: unknown,
	fields: Partial<ContentWidget> = {},
): ContentWidget {
	return {
		id: "w1",
		kind: "todo_list",
		width: 2,
		config: {
			projectId: "home",
			includeSubprojects: false,
			sort: "manual",
			count: 10,
			title: null,
			size: "M",
			showIfPublic: false,
			...config,
		},
		data,
		...fields,
	};
}

function dashboard(
	sections: () => Widget[],
	extra = {},
	view: Parameters<typeof viewData>[1] = {},
) {
	return mockApi({
		"GET /api/me": signedIn(),
		"GET /api/u/ann/home": () => ({ body: viewData(sections(), view) }),
		"GET /api/todo-projects": {
			body: [
				homeProject,
				gardenProject,
				project("errands", {
					title: "Errands",
					level: "read",
					owner: { id: "u2", slug: "bob", name: "Bob" },
				}),
			],
		},
		"GET /api/todo-projects/home/todos": {
			body: { sections: [later], todos: homeTodos },
		},
		"GET /api/todo-projects/garden/todos": {
			body: { sections: [], todos: gardenTodos },
		},
		...extra,
	});
}

const checkbox = (title: string) =>
	screen.getByRole("checkbox", { name: new RegExp(`^${title}`) });

describe("the todo list widget", () => {
	it("shows indented rows that open the todo", async () => {
		dashboard(() => [
			section(
				"Work",
				{},
				listWidget(
					{ title: "This week" },
					{ todos: [mowRow, { ...fuelRow, projectTitle: "Home" }, callRow] },
				),
			),
		]);
		renderApp("/ann/home");
		expect(
			await screen.findByRole("heading", { name: "This week" }),
		).toBeVisible();
		const rows = screen.getAllByRole("listitem");
		expect(rows.map((r) => r.style.paddingLeft)).toEqual([
			"0px",
			"16px",
			"0px",
		]);
		expect(within(rows[0]).getByText("Has a description")).toBeInTheDocument();
		expect(within(rows[1]).getByText("Home")).toBeVisible();
		// Overdue in red.
		expect(rows[1].querySelector(".text-danger")).not.toBeNull();
		expect(
			within(rows[0]).getByRole("button", { name: /Mow lawn/ }),
		).toBeVisible();
	});

	it("keeps ticked rows in place and can untick them", async () => {
		const api = dashboard(
			() => [
				section(
					"Work",
					{},
					listWidget({}, { todos: [mowRow, fuelRow, callRow] }),
				),
			],
			{
				"PATCH /api/todos/mow": ({ body }: { body: unknown }) => {
					const { version, done } = body as { version: number; done: boolean };
					return {
						body: {
							todo: todo("mow", { done, version: version + 1 }),
							changed: done
								? [todo("fuel", { parentId: "mow", done: true, version: 2 })]
								: [],
						},
					};
				},
			},
		);
		const { user } = renderApp("/ann/home");
		await screen.findByText("Mow lawn");
		await user.click(checkbox("Mow lawn"));
		await waitFor(() => expect(checkbox("Buy fuel")).toBeChecked());
		expect(checkbox("Mow lawn")).toBeChecked();
		expect(screen.getByText("Mow lawn")).toHaveClass("line-through");
		expect(screen.getByText("Buy fuel")).toHaveClass("line-through");
		expect(screen.getAllByRole("listitem")).toHaveLength(3);

		await user.click(checkbox("Mow lawn"));
		await waitFor(() => expect(checkbox("Mow lawn")).not.toBeChecked());
		expect(screen.getByText("Mow lawn")).not.toHaveClass("line-through");
		const calls = api.callsTo("PATCH", "/api/todos/mow");
		expect(calls.map((c) => c.body)).toEqual([
			{ version: 1, done: true },
			{ version: 2, done: false },
		]);
	});

	it("puts the checkbox back when saving fails", async () => {
		dashboard(
			() => [section("Work", {}, listWidget({}, { todos: [callRow] }))],
			{ "PATCH /api/todos/call": apiError(500, "internal") },
		);
		const { user } = renderApp("/ann/home");
		await screen.findByText("Call plumber");
		await user.click(checkbox("Call plumber"));
		expect(await screen.findByRole("alert")).toHaveTextContent(
			"The change couldn't be saved.",
		);
		expect(checkbox("Call plumber")).not.toBeChecked();
	});

	it("reloads after a version conflict", async () => {
		let loads = 0;
		dashboard(
			() => {
				loads += 1;
				return [section("Work", {}, listWidget({}, { todos: [callRow] }))];
			},
			{ "PATCH /api/todos/call": apiError(409, "version_conflict") },
		);
		const { user } = renderApp("/ann/home");
		await screen.findByText("Call plumber");
		const before = loads;
		await user.click(checkbox("Call plumber"));
		await waitFor(() => expect(loads).toBeGreaterThan(before));
		expect(checkbox("Call plumber")).not.toBeChecked();
	});

	it("disables the checkboxes at the level read and for visitors", async () => {
		dashboard(() => [
			section(
				"Work",
				{},
				listWidget({}, { todos: [{ ...callRow, canComplete: false }] }),
			),
		]);
		renderApp("/ann/home");
		await screen.findByText("Call plumber");
		expect(checkbox("Call plumber")).toBeDisabled();
	});

	it("disables the checkbox of a recurring todo and shows the Repeats icon", async () => {
		dashboard(() => [
			section(
				"Work",
				{},
				listWidget({}, { todos: [{ ...callRow, recurring: true }, mowRow] }),
			),
		]);
		renderApp("/ann/home");
		await screen.findByText("Call plumber");
		expect(checkbox("Call plumber")).toBeDisabled();
		expect(checkbox("Call plumber").closest("label")).toHaveAttribute(
			"title",
			"Repeats in another app. Tick it off there.",
		);
		expect(screen.getByTitle("Repeats")).toBeInTheDocument();
		expect(checkbox("Mow lawn")).toBeEnabled();
	});

	it("can't be ticked or opened by visitors", async () => {
		dashboard(
			() => [
				section(
					"Work",
					{},
					listWidget(
						{ showIfPublic: true },
						{
							todos: [
								{
									depth: 0,
									title: "Call plumber",
									priority: "high",
									due: null,
								},
							],
						},
						{ mine: false },
					),
				),
			],
			{},
			{ isOwner: false, id: undefined },
		);
		renderApp("/ann/home");
		await screen.findByText("Call plumber");
		expect(checkbox("Call plumber")).toBeDisabled();
		expect(screen.queryByRole("button", { name: /Call plumber/ })).toBeNull();
	});

	it("shows the empty and deleted states", async () => {
		dashboard(() => [
			section(
				"Work",
				{},
				listWidget({}, { todos: [] }),
				listWidget({ projectId: "gone" }, { missing: true }, { id: "w2" }),
			),
		]);
		renderApp("/ann/home");
		expect(await screen.findByText("No open todos")).toBeVisible();
		expect(screen.getByText("This project no longer exists")).toBeVisible();
	});

	it("is added through the picker with its defaults and saves its settings", async () => {
		const api = dashboard(() => [section("Work")], {
			"PUT /api/dashboards/d1/layout": ({ body }: { body: unknown }) => ({
				body: {
					version: 4,
					sections: (body as { sections: Widget[] }).sections,
				},
			}),
		});
		const { user, router } = renderApp("/ann/home?edit=true");
		await user.click(await screen.findByRole("button", { name: "Add widget" }));
		const picker = await screen.findByRole("dialog", { name: "Add widget" });
		await user.click(
			within(picker).getByRole("button", { name: /^Todo list/ }),
		);

		const dialog = await screen.findByRole("dialog", {
			name: "Add todo list",
		});
		const add = within(dialog).getByRole("button", { name: "Add" });
		expect(add).toBeDisabled();
		expect(within(dialog).getByLabelText("Include subprojects")).toBeChecked();
		expect(within(dialog).getByLabelText("Sort")).toHaveValue("manual");
		expect(within(dialog).getByLabelText("Number of todos")).toHaveValue(10);
		expect(within(dialog).getByLabelText("Title")).toHaveValue("");
		expect(within(dialog).getByLabelText("Size")).toHaveValue("M");
		expect(
			within(dialog).getByLabelText("Show to other viewers"),
		).not.toBeChecked();
		expect(
			within(dialog).getByText(
				/see the titles and due dates of the listed todos/,
			),
		).toBeVisible();

		// Shared projects follow below their owner.
		const radios = await within(dialog).findAllByRole("radio");
		expect(radios.map((r) => r.closest("label")?.textContent)).toEqual([
			"Home",
			"Garden",
			"Errands",
		]);
		expect(within(dialog).getByText("Shared with me")).toBeVisible();
		expect(within(dialog).getByText("Bob")).toBeVisible();

		await user.click(within(dialog).getByRole("radio", { name: "Home" }));
		expect(add).toBeEnabled();
		const count = within(dialog).getByLabelText("Number of todos");
		await user.clear(count);
		await user.type(count, "101");
		expect(add).toBeDisabled();
		await user.clear(count);
		await user.type(count, "3");
		await user.selectOptions(within(dialog).getByLabelText("Sort"), "Due date");
		await user.click(add);

		// The draft shows the current todos, without ticking or links.
		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
		expect(
			(await screen.findAllByRole("listitem")).map((r) => r.textContent),
		).toEqual([
			expect.stringContaining("Water roses"),
			expect.stringContaining("Mow lawn"),
			expect.stringContaining("Buy fuel"),
		]);
		expect(screen.queryByRole("button", { name: /Mow lawn/ })).toBeNull();
		expect(checkbox("Mow lawn")).toBeDisabled();

		await user.click(screen.getByRole("button", { name: "Save and exit" }));
		await waitFor(() => expect(router.state.location.search).toEqual({}));
		const [call] = api.callsTo("PUT", "/api/dashboards/d1/layout");
		expect((call.body as { sections: Widget[] }).sections[0]).toMatchObject({
			children: [
				{
					kind: "todo_list",
					config: {
						scope: "project",
						projectId: "home",
						includeSubprojects: true,
						includeShared: true,
						showSubtasks: true,
						groupByDue: false,
						sort: "due",
						count: 3,
						title: null,
						size: "M",
						showIfPublic: false,
					},
				},
			],
		});
	});

	it("groups rows by due date with their parents in front", async () => {
		dashboard(() => [
			section(
				"Work",
				{},
				listWidget(
					{ scope: "all", sort: "due", groupByDue: true },
					{
						todos: [
							{ ...fuelRow, depth: 0, parents: ["Mow lawn"] },
							{ ...mowRow, projectTitle: "Home" },
						],
					},
				),
			),
		]);
		renderApp("/ann/home");
		const overdue = await screen.findByText("Overdue");
		expect(
			within(overdue.parentElement as HTMLElement).getByText("Mow lawn ›", {
				exact: false,
			}),
		).toBeInTheDocument();
		expect(screen.getByText("No date")).toBeVisible();
		expect(screen.queryByText("Scheduled")).toBeNull();
	});

	it("adds a todo to the inbox from a list of all projects", async () => {
		let loads = 0;
		const api = dashboard(
			() => {
				loads++;
				return [
					section(
						"Work",
						{},
						listWidget({ scope: "all" }, { todos: [callRow], canAdd: true }),
					),
				];
			},
			{
				"GET /api/me": signedIn({ inboxProjectId: "garden" }),
				"POST /api/todos": ({ body }: { body: unknown }) => ({
					status: 201,
					body: todo("new", body as Partial<Todo>),
				}),
			},
		);
		const { user } = renderApp("/ann/home");
		await user.click(await screen.findByRole("button", { name: "Add todo" }));
		expect(screen.getByRole("combobox", { name: "Project" })).toHaveValue(
			"garden",
		);
		await user.type(
			screen.getByRole("textbox", { name: "Todo name" }),
			"Buy seeds{Enter}",
		);
		await waitFor(() =>
			expect(api.callsTo("POST", "/api/todos")[0]?.body).toMatchObject({
				projectId: "garden",
				title: "Buy seeds",
			}),
		);
		await waitFor(() => expect(loads).toBeGreaterThan(1));
	});

	it("adds to another project picked in the form and keeps it", async () => {
		const api = dashboard(
			() => [
				section(
					"Work",
					{},
					listWidget({ title: "Home" }, { todos: [callRow], canAdd: true }),
				),
			],
			{
				"POST /api/todos": ({ body }: { body: unknown }) => ({
					status: 201,
					body: todo("new", body as Partial<Todo>),
				}),
			},
		);
		const { user } = renderApp("/ann/home");
		await user.click(await screen.findByRole("button", { name: "Add todo" }));
		const select = await screen.findByRole("combobox", { name: "Project" });
		await waitFor(() => expect(select).toHaveValue("home"));
		await user.selectOptions(select, "garden");
		const name = screen.getByRole("textbox", { name: "Todo name" });
		await user.type(name, "Water roses{Enter}");
		await waitFor(() =>
			expect(api.callsTo("POST", "/api/todos")[0]?.body).toMatchObject({
				projectId: "garden",
				title: "Water roses",
			}),
		);
		await waitFor(() => expect(name).toHaveValue(""));
		expect(select).toHaveValue("garden");
	});

	it("asks for the project without an inbox and has no add for visitors", async () => {
		const api = dashboard(
			() => [
				section(
					"Work",
					{},
					listWidget({ scope: "all" }, { todos: [callRow], canAdd: true }),
				),
			],
			{
				"POST /api/todos": ({ body }: { body: unknown }) => ({
					status: 201,
					body: todo("new", body as Partial<Todo>),
				}),
			},
		);
		const { user } = renderApp("/ann/home");
		await user.click(await screen.findByRole("button", { name: "Add todo" }));
		const select = await screen.findByRole("combobox", { name: "Project" });
		expect(
			within(select).queryByRole("option", { name: "Errands" }),
		).toBeNull();
		await user.type(
			screen.getByRole("textbox", { name: "Todo name" }),
			"Buy seeds",
		);
		expect(screen.getByRole("button", { name: "Add" })).toBeDisabled();
		await user.selectOptions(select, "home");
		await user.click(screen.getByRole("button", { name: "Add" }));
		await waitFor(() =>
			expect(api.callsTo("POST", "/api/todos")[0]?.body).toMatchObject({
				projectId: "home",
			}),
		);
	});

	it("switches to all projects in its settings", async () => {
		const api = dashboard(
			() => [section("Work", {}, listWidget({}, { todos: [callRow] }))],
			{
				"GET /api/todos": {
					body: {
						todos: homeTodos
							.filter((t) => !t.done)
							.map((t) => ({
								...t,
								sectionPosition: t.sectionId ? 0 : -1,
								subtaskCount: 0,
								subtaskDoneCount: 0,
							})),
					},
				},
				"PUT /api/dashboards/d1/layout": ({ body }: { body: unknown }) => ({
					body: {
						version: 4,
						sections: (body as { sections: Widget[] }).sections,
					},
				}),
			},
		);
		const { user } = renderApp("/ann/home?edit=true");
		await user.click(
			await screen.findByRole("button", { name: /^Edit Todo list/ }),
		);
		const dialog = await screen.findByRole("dialog");
		const group = within(dialog).getByLabelText("Group by due date");
		expect(group).toBeDisabled();
		await user.selectOptions(within(dialog).getByLabelText("Show"), "all");
		expect(within(dialog).queryByRole("radio")).toBeNull();
		expect(
			within(dialog).getByLabelText("Include shared projects"),
		).toBeChecked();
		await user.click(within(dialog).getByLabelText("Show subtasks"));
		await user.selectOptions(within(dialog).getByLabelText("Sort"), "Due date");
		expect(group).toBeEnabled();
		await user.click(group);
		await user.click(within(dialog).getByRole("button", { name: "Apply" }));

		// The draft groups the todos without subtasks.
		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
		expect(await screen.findByText("No date")).toBeVisible();
		expect(screen.queryByText(/Buy fuel/)).toBeNull();
		await user.click(screen.getByRole("button", { name: "Save and exit" }));
		await waitFor(() =>
			expect(api.callsTo("PUT", "/api/dashboards/d1/layout")).toHaveLength(1),
		);
		const [call] = api.callsTo("PUT", "/api/dashboards/d1/layout");
		const saved = (call.body as { sections: { children: ContentWidget[] }[] })
			.sections[0].children[0];
		expect(saved.config).toEqual({
			scope: "all",
			includeSubprojects: false,
			includeShared: true,
			showSubtasks: false,
			groupByDue: true,
			sort: "due",
			count: 10,
			title: null,
			size: "M",
			showIfPublic: false,
		});
	});

	it("opens a todo's dialog on the dashboard and closes it with back", async () => {
		let loads = 0;
		const api = dashboard(
			() => {
				loads += 1;
				return [
					section("Work", {}, listWidget({}, { todos: [mowRow, callRow] })),
				];
			},
			{ "GET /api/todos/mow": { body: homeTodos[1] } },
		);
		const { user, router } = renderApp("/ann/home");
		await user.click(await screen.findByRole("button", { name: /Mow lawn/ }));
		const dialog = await screen.findByRole("dialog");
		expect(
			await within(dialog).findByRole("textbox", { name: "Title" }),
		).toHaveTextContent("Mow lawn");
		expect(router.state.location.pathname).toBe("/ann/home");
		expect(router.state.location.search).toEqual({ todo: "mow" });
		expect(router.history.length).toBe(2);

		const before = loads;
		await user.click(within(dialog).getByRole("button", { name: "Close" }));
		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
		expect(router.state.location.pathname).toBe("/ann/home");
		expect(router.state.location.search).toEqual({});
		expect(router.history.location.state.__TSR_index).toBe(0);
		// The dashboard is loaded again, so the widget shows the changes.
		await waitFor(() => expect(loads).toBeGreaterThan(before));
		expect(api.callsTo("GET", "/api/todos/mow")).toHaveLength(1);
	});

	it("opens a todo from the address and drops a missing one", async () => {
		dashboard(
			() => [section("Work", {}, listWidget({}, { todos: [mowRow] }))],
			{
				"GET /api/todos/mow": { body: homeTodos[1] },
				"GET /api/todos/gone": apiError(404, "not_found"),
			},
		);
		const { router } = renderApp("/ann/home?todo=mow");
		expect(await screen.findByRole("dialog")).toBeVisible();
		await act(() =>
			router.navigate({
				to: "/$userSlug/$dashboardSlug",
				params: { userSlug: "ann", dashboardSlug: "home" },
				search: { todo: "gone" },
			}),
		);
		await waitFor(() => expect(router.state.location.search).toEqual({}));
		expect(screen.queryByRole("dialog")).toBeNull();
	});

	it("ignores the todo in the address for visitors", async () => {
		const api = dashboard(
			() => [
				section(
					"Work",
					{},
					listWidget({ showIfPublic: true }, { todos: [] }, { mine: false }),
				),
			],
			{ "GET /api/todos/mow": { body: homeTodos[1] } },
			{ isOwner: false, id: undefined },
		);
		const { router } = renderApp("/ann/home?todo=mow");
		await screen.findByText("No open todos");
		await waitFor(() => expect(router.state.location.search).toEqual({}));
		expect(screen.queryByRole("dialog")).toBeNull();
		expect(api.callsTo("GET", "/api/todos/mow")).toHaveLength(0);
	});
});
