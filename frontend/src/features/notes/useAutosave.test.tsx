import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { fakeNotesServer, note, paragraphs } from "#/test/notes";
import type { Note } from "./api";
import { useAutosave } from "./useAutosave";

function renderSaver(initial: Note, onTakeOver?: (n: Note) => void) {
	const client = new QueryClient();
	const wrapper = ({ children }: { children: ReactNode }) => (
		<QueryClientProvider client={client}>{children}</QueryClientProvider>
	);
	return renderHook(
		({ n }: { n: Note }) => useAutosave({ note: n, draft: n, onTakeOver }),
		{ wrapper, initialProps: { n: initial } },
	);
}

const patches = (calls: { method: string; body: unknown }[]) =>
	calls.filter((c) => c.method === "PATCH").map((c) => c.body);

describe("useAutosave", () => {
	it("sends saveNow changes one after another with the latest version", async () => {
		const n = note("n1");
		const server = fakeNotesServer([n]);
		const { result } = renderSaver(n);
		act(() => {
			result.current.saveNow({ content: paragraphs("a") });
			result.current.saveNow({ content: paragraphs("b") });
		});
		await waitFor(() => expect(server.notes[0].version).toBe(3));
		expect(patches(server.api.calls)).toEqual([
			{ version: 1, content: paragraphs("a") },
			{ version: 2, content: paragraphs("b") },
		]);
	});

	it("stops showing saved once the note changes again", async () => {
		const n = note("n1");
		fakeNotesServer([n]);
		const { result } = renderSaver(n);
		act(() => result.current.saveNow({ title: "a" }));
		await waitFor(() => expect(result.current.status).toBe("saved"));
		act(() => result.current.change({ title: "b" }));
		expect(result.current.status).toBe("idle");
		await waitFor(() => expect(result.current.status).toBe("saved"), {
			timeout: 3000,
		});
	});

	it("takes over a newer version of the note while idle", async () => {
		const n = note("n1");
		const server = fakeNotesServer([n]);
		const { result, rerender } = renderSaver(n);
		// Changed elsewhere, e.g. the category from the card's badge.
		server.notes[0].version = 4;
		rerender({ n: { ...n, version: 4 } });
		act(() => result.current.saveNow({ title: "x" }));
		await waitFor(() => expect(server.notes[0].version).toBe(5));
		expect(patches(server.api.calls)).toEqual([{ version: 4, title: "x" }]);
	});

	it("shows a newer version of the note while idle", () => {
		const n = note("n1");
		fakeNotesServer([n]);
		const onTakeOver = vi.fn();
		const { rerender } = renderSaver(n, onTakeOver);
		const newer = { ...n, version: 3, content: paragraphs("elsewhere") };
		rerender({ n: newer });
		expect(onTakeOver).toHaveBeenCalledWith(newer);
	});

	it("bases saves made during a merged save on what it sent, and then shows the merged note", async () => {
		const n = note("n1", { version: 3, content: paragraphs("eggs", "milk") });
		const server = fakeNotesServer([n]);
		const onTakeOver = vi.fn();
		// The first save is merged with "oat milk" from elsewhere into version
		// 5; the second, based on what the first sent, too, into version 6.
		let release: () => void = () => {};
		const answers = [
			{
				...n,
				version: 5,
				content: paragraphs("6 eggs", "oat milk"),
				merge: "clean",
			},
			{
				...n,
				version: 6,
				content: paragraphs("6 eggs, large", "oat milk"),
				merge: "clean",
			},
		];
		let call = 0;
		server.api.set({
			"PATCH /api/notes/n1": async () => {
				const answer = answers[call++];
				if (call === 1)
					await new Promise<void>((r) => {
						release = r;
					});
				return { body: answer };
			},
		});
		const { result } = renderSaver(n, onTakeOver);
		act(() =>
			result.current.saveNow({ content: paragraphs("6 eggs", "milk") }),
		);
		await waitFor(() => expect(call).toBe(1));
		act(() =>
			result.current.change({ content: paragraphs("6 eggs, large", "milk") }),
		);
		await act(async () => release());
		// The pending change is sent right after; only its merged result is
		// shown, once nothing is pending.
		await waitFor(() => expect(call).toBe(2));
		await waitFor(() => expect(result.current.status).toBe("saved"));
		expect(onTakeOver).toHaveBeenCalledTimes(1);
		expect(onTakeOver.mock.calls[0][0].content).toEqual(
			paragraphs("6 eggs, large", "oat milk"),
		);
		expect(patches(server.api.calls)).toEqual([
			{ version: 3, content: paragraphs("6 eggs", "milk") },
			{
				version: 5,
				baseSent: true,
				content: paragraphs("6 eggs, large", "milk"),
			},
		]);
		expect(result.current.conflictsKept).toBe(false);

		// The next save is based on the shown version as it is stored.
		server.api.set({
			"PATCH /api/notes/n1": () => ({
				body: { ...answers[1], version: 7, merge: null },
			}),
		});
		act(() => result.current.saveNow({ title: "Groceries" }));
		await waitFor(() => expect(result.current.status).toBe("saved"));
		expect(patches(server.api.calls).at(-1)).toEqual({
			version: 6,
			title: "Groceries",
		});
	});

	it("reports kept conflicts and shows the merged note", async () => {
		const n = note("n1", { version: 2 });
		const server = fakeNotesServer([n]);
		const onTakeOver = vi.fn();
		const merged = {
			...n,
			version: 4,
			content: paragraphs("9", "MARK", "8:30"),
		};
		server.api.set({
			"PATCH /api/notes/n1": () => ({
				body: { ...merged, merge: "conflicts" },
			}),
		});
		const { result } = renderSaver(n, onTakeOver);
		act(() => result.current.saveNow({ content: paragraphs("8:30") }));
		await waitFor(() => expect(result.current.conflictsKept).toBe(true));
		expect(onTakeOver).toHaveBeenCalledWith(merged);
		act(() => result.current.dismissConflicts());
		expect(result.current.conflictsKept).toBe(false);
	});

	it("stops saving when the base is no longer kept", async () => {
		const n = note("n1");
		const server = fakeNotesServer([n]);
		server.notes[0].version = 80;
		const { result } = renderSaver(n);
		act(() => result.current.saveNow({ title: "x" }));
		await waitFor(() => expect(result.current.status).toBe("conflict"));
		act(() => result.current.saveNow({ title: "y" }));
		expect(patches(server.api.calls)).toHaveLength(1);
	});
});
