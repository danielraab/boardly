import { describe, expect, it } from "vitest";
import type { FavouriteNode } from "./api";
import { sharedPermissions } from "./shared";

const link = (id: string): FavouriteNode => ({ id, kind: "link", title: id });
const folder = (
	id: string,
	children: FavouriteNode[],
	level?: "read" | "edit",
): FavouriteNode => ({ id, kind: "folder", title: id, children, level });

// Recipes (shared) > Italian (edit for the user) > Pasta; Recipes > Soup.
const tree = () =>
	folder(
		"recipes",
		[folder("italian", [link("pasta")], "edit"), link("soup")],
		"read",
	);

describe("sharedPermissions", () => {
	it("allows nothing with read", () => {
		const root = folder("recipes", [link("soup")], "read");
		const p = sharedPermissions(root, "read");
		expect(p.canAdd(root)).toBe(false);
		expect(p.canChange(link("soup"))).toBe(false);
	});

	it("allows everything below the shared folder with edit", () => {
		const root = folder("recipes", [folder("italian", [link("pasta")])]);
		const p = sharedPermissions(root, "edit");
		expect(p.canAdd(root)).toBe(true);
		expect(p.canAdd(folder("italian", []))).toBe(true);
		expect(p.canChange(folder("italian", []))).toBe(true);
		expect(p.canChange(link("pasta"))).toBe(true);
		// The shared folder itself stays as it is.
		expect(p.canChange(root)).toBe(false);
	});

	it("follows higher levels further down", () => {
		const root = tree();
		const p = sharedPermissions(root, "read");
		expect(p.canAdd(root)).toBe(false);
		expect(p.canChange(link("soup"))).toBe(false);
		// Italian can be filled, but not renamed or moved.
		expect(p.canAdd(folder("italian", []))).toBe(true);
		expect(p.canChange(folder("italian", []))).toBe(false);
		expect(p.canChange(link("pasta"))).toBe(true);
	});
});
