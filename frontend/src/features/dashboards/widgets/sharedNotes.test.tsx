import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import type { ContentWidget, Widget } from "#/features/dashboards/api";
import type { Note } from "#/features/notes/api";
import type { NoteDoc } from "#/features/notes/document/types";
import { section, viewData } from "#/test/dashboards";
import { category, fakeNotesServer, note } from "#/test/notes";
import { renderApp } from "#/test/renderApp";
import { NotePicker } from "./note/NotePicker";
import type { NoteData } from "./note/NoteWidgetView";
import type { NoteListData } from "./noteList/list";
import { noteList } from "./noteList/list";
import { NoteListView } from "./noteList/NoteListView";
import { NoteSearch } from "./selectedNotes/NoteSearch";

const ann = { id: "u-ann", slug: "ann", name: "Ann" };
const todos: NoteDoc = {
	v: 1,
	blocks: [
		{
			type: "list",
			style: "task",
			items: [
				{ id: "t1", checked: false, content: [{ type: "text", text: "milk" }] },
			],
		},
	],
};

// Bob's own note and category, and Ann's shared "Groceries" and "Errands"
// with "Hardware" in it, as /api/notes?include=shared lists them for Bob.
const plan = note("plan", { title: "Plan" });
const groceries: Note = note("groceries", {
	title: "Groceries",
	content: todos,
	owner: ann,
	level: "read",
});
const hardware: Note = note("hardware", {
	title: "Hardware",
	categoryId: "errands",
	owner: ann,
	level: "read",
});
const elsewhere: Note = note("elsewhere", {
	title: "Elsewhere",
	categoryTitle: "Private",
	owner: ann,
	level: "read",
});
const home = category("home", "Home");
const errands = category("errands", "Errands", null, {
	owner: ann,
	level: "read",
});

/** Bob's dashboard with the notes server behind it. */
function dashboard(sections: () => Widget[], extra = {}) {
	return fakeNotesServer(
		[plan, groceries, hardware, elsewhere],
		[home, errands],
		{
			"GET /api/u/bob/home": () => ({ body: viewData(sections()) }),
			...extra,
		},
	);
}

function widget(
	kind: ContentWidget["kind"],
	config: object,
	data?: unknown,
): ContentWidget {
	return { id: "w1", kind, width: 2, config, data };
}

const noteConfig = { noteId: "groceries", size: "M", showIfPublic: false };

function sharedNoteData(level: "read" | "edit"): NoteData {
	return {
		id: "groceries",
		version: 1,
		level,
		title: "Groceries",
		icon: null,
		color: null,
		content: todos,
		attachments: [],
		pinned: false,
		archived: false,
		category: null,
		owner: { slug: "ann", name: "Ann" },
	};
}

describe("shared notes in widget rows", () => {
	it("show the share icon with their owner after the title", () => {
		const data: NoteListData = {
			notes: [
				{
					title: "Hardware",
					icon: null,
					color: null,
					pinned: false,
					archived: false,
					category: null,
					owner: { slug: "ann", name: null },
				},
				{
					title: "Plan",
					icon: null,
					color: null,
					pinned: false,
					archived: false,
					category: null,
				},
			],
		};
		render(<NoteListView data={data} category="all" size="M" />);
		const [shared, own] = screen.getAllByRole("listitem");
		expect(within(shared).getByTitle("Shared by ann")).toBeVisible();
		expect(within(own).queryByTitle(/^Shared by/)).toBeNull();
	});

	it("say when the category is no longer available", () => {
		render(
			<NoteListView
				data={{ missing: "access" }}
				category="category"
				size="M"
			/>,
		);
		expect(
			screen.getByText("This category is no longer available"),
		).toBeVisible();
	});

	it("come from the user's notes and those shared with them in edit mode", () => {
		const notes = [plan, groceries, hardware, elsewhere];
		const config = {
			categoryId: null,
			subcategories: true,
			sort: "title" as const,
			limit: 10,
		};
		const titles = (data: NoteListData) =>
			"notes" in data ? data.notes.map((n) => n.title) : data;
		expect(
			titles(noteList(notes, [home, errands], { ...config, category: "all" })),
		).toEqual(["Elsewhere", "Groceries", "Hardware", "Plan"]);
		// "Uncategorized" is the user's own notes only.
		expect(
			titles(noteList(notes, [home, errands], { ...config, category: "none" })),
		).toEqual(["Plan"]);
		const all = noteList(notes, [home, errands], {
			...config,
			category: "all",
		});
		expect("notes" in all && all.notes[0]).toMatchObject({
			owner: { slug: "ann", name: "Ann" },
			category: { title: "Private" },
		});
		expect(
			titles(
				noteList(notes, [home, errands], {
					...config,
					category: "category",
					categoryId: "errands",
				}),
			),
		).toEqual(["Hardware"]);
	});
});

describe("a note widget on a shared note", () => {
	it("shows the share icon and toggles tasks with the level edit", async () => {
		dashboard(() => [
			section("Home", {}, widget("note", noteConfig, sharedNoteData("edit"))),
		]);
		renderApp("/bob/home");
		const heading = await screen.findByRole("heading", { name: "Groceries" });
		const card = heading.closest("article") as HTMLElement;
		expect(within(card).getByTitle("Shared by Ann")).toBeVisible();
		expect(within(card).getByRole("checkbox", { name: "milk" })).toBeEnabled();
	});

	it("doesn't toggle tasks with the level read, but opens the note", async () => {
		dashboard(() => [
			section("Home", {}, widget("note", noteConfig, sharedNoteData("read"))),
		]);
		const { user } = renderApp("/bob/home");
		const milk = await screen.findByRole("checkbox", { name: "milk" });
		expect(milk).toBeDisabled();
		await user.click(screen.getByRole("button", { name: "Open Groceries" }));
		expect(
			await screen.findByRole("dialog", { name: "Groceries" }),
		).toBeVisible();
	});

	it("says when the note is no longer available", async () => {
		dashboard(() => [
			section("Home", {}, widget("note", noteConfig, { missing: "access" })),
		]);
		renderApp("/bob/home");
		expect(
			await screen.findByText("This note is no longer available"),
		).toBeVisible();
	});
});

function SharedPicker() {
	const [value, setValue] = useState("");
	return (
		<>
			<label htmlFor="picker">Note</label>
			<NotePicker
				id="picker"
				notes={[plan, groceries, hardware]}
				categories={[home, errands]}
				value={value}
				onChange={setValue}
			/>
		</>
	);
}

describe("the note searches", () => {
	const options = () => screen.getAllByRole("option").map((o) => o.textContent);

	it("offer shared notes with the share icon and their owner", async () => {
		const user = userEvent.setup();
		render(<SharedPicker />);
		await user.type(screen.getByRole("combobox"), "groc");
		const option = screen.getByRole("option", { name: /Groceries/ });
		expect(within(option).getByTitle("Shared by Ann")).toBeVisible();
		expect(options()).toEqual(["GroceriesShared by AnnAnn"]);
	});

	it("find shared notes by their category in the selected notes search", async () => {
		const user = userEvent.setup();
		render(
			<>
				<label htmlFor="search">Add</label>
				<NoteSearch
					id="search"
					notes={[plan, groceries, hardware]}
					categories={[home, errands]}
					chosen={[]}
					onAdd={() => {}}
				/>
			</>,
		);
		await user.type(screen.getByRole("combobox"), "errands");
		const option = screen.getByRole("option", { name: /Hardware/ });
		expect(within(option).getByTitle("Shared by Ann")).toBeVisible();
		expect(within(option).getByText("Errands")).toBeVisible();
	});
});

describe("the note list settings", () => {
	it("offer shared categories under Shared with me, and say who sees shared notes", async () => {
		dashboard(() => [section("Home")]);
		const { user } = renderApp("/bob/home?edit=true");
		await user.click(await screen.findByRole("button", { name: "Add widget" }));
		const picker = await screen.findByRole("dialog", { name: "Add widget" });
		await user.click(
			within(picker).getByRole("button", { name: /^Note list/ }),
		);
		const dialog = await screen.findByRole("dialog", {
			name: "Add note list",
		});
		const errandsChoice = await within(dialog).findByRole("radio", {
			name: "Errands",
		});
		const shared = within(dialog).getByText("Shared with me");
		const owner = within(dialog).getByText("Ann");
		expect(
			shared.compareDocumentPosition(owner) & Node.DOCUMENT_POSITION_FOLLOWING,
		).toBeTruthy();
		expect(
			owner.compareDocumentPosition(errandsChoice) &
				Node.DOCUMENT_POSITION_FOLLOWING,
		).toBeTruthy();
		expect(
			within(dialog).getByText(
				/Shared notes are shown only to people who also have access to them\./,
			),
		).toBeVisible();
	});
});
