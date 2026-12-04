import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import {
	createNote,
	isVersionConflict,
	type Note,
	type NoteBase,
	type NoteFields,
	noteQueryOptions,
	notesQueryKey,
	notesWithSharedQueryOptions,
	updateNote,
} from "./api";

const hasFields = (fields: object) => Object.keys(fields).length > 0;

/** How long after the last change a note is saved. */
export const autosaveDelay = 1000;

export type SaveStatus = "idle" | "saving" | "saved" | "failed" | "conflict";

/**
 * Saves a note's changes 1 second after the last one, and right away when
 * the page is left. Without a note, the first save creates it with all of
 * draft and calls onCreated. Only one request runs at a time; changes made
 * meanwhile are sent after it.
 *
 * Every save is based on the version the edited content comes from (the
 * base), so the server merges changes made elsewhere into it. After a save
 * with changes still pending, the saved version becomes the base, as sent
 * when the save was merged. Once nothing is pending, a note that differs from
 * what is shown (merged, or a newer version of note changed elsewhere) is
 * passed to onTakeOver and becomes the base. A version conflict, a base the
 * server no longer keeps, stops all saving.
 */
export function useAutosave({
	note,
	draft,
	onCreated,
	onSaved,
	onError,
	onTakeOver,
}: {
	note: Note | null;
	/** All fields of the note as edited, for creating it. */
	draft: NoteFields;
	onCreated?: (note: Note) => void;
	/** Called after every successful save with the saved note. */
	onSaved?: (note: Note) => void;
	/** Called when a save fails, after the status has changed. */
	onError?: (err: unknown) => void;
	/** Shows a note changed elsewhere in place of the edited one. */
	onTakeOver?: (note: Note) => void;
}) {
	const queryClient = useQueryClient();
	const [status, setStatus] = useState<SaveStatus>("idle");
	const saved = useRef(note);
	const base = useRef<NoteBase | null>(
		note ? { version: note.version, sent: false } : null,
	);
	// Whether the last merged save kept both versions of something.
	const [conflictsKept, setConflictsKept] = useState(false);
	const pending = useRef<Partial<NoteFields>>({});
	const running = useRef(false);
	const stopped = useRef(false);
	const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
	const draftRef = useRef(draft);
	draftRef.current = draft;
	const onCreatedRef = useRef(onCreated);
	onCreatedRef.current = onCreated;
	const onSavedRef = useRef(onSaved);
	onSavedRef.current = onSaved;
	const onErrorRef = useRef(onError);
	onErrorRef.current = onError;
	const onTakeOverRef = useRef(onTakeOver);
	onTakeOverRef.current = onTakeOver;

	const idle = useCallback(
		() => !running.current && !hasFields(pending.current),
		[],
	);

	/** Shows a newer note when nothing is pending, and bases saves on it. */
	const takeOver = useCallback(
		(next: Note) => {
			if (stopped.current || !idle()) return;
			const current = base.current;
			if (current && next.version < current.version) return;
			const shown = current?.version === next.version && !current.sent;
			saved.current = next;
			base.current = { version: next.version, sent: false };
			if (!shown) onTakeOverRef.current?.(next);
		},
		[idle],
	);

	useEffect(() => {
		const current = base.current;
		if (note && current && note.version > current.version) takeOver(note);
	}, [note, takeOver]);

	const flush = useCallback(
		async (keepalive = false) => {
			clearTimeout(timer.current);
			if (running.current || stopped.current || !hasFields(pending.current))
				return;
			const fields = pending.current;
			pending.current = {};
			running.current = true;
			setStatus("saving");
			try {
				const current = saved.current;
				const sentFrom = base.current;
				const { merge, ...result } =
					current && sentFrom
						? await updateNote(current.id, sentFrom, fields, { keepalive })
						: {
								...(await createNote({ ...draftRef.current, ...fields })),
								merge: null,
							};
				saved.current = result;
				// Older servers answer without merge.
				const merged = merge === "clean" || merge === "conflicts";
				if (merge === "conflicts") setConflictsKept(true);
				// Changes made meanwhile come from what was sent; once nothing
				// is pending, a merged note is shown (see takeOver).
				base.current = {
					version: result.version,
					sent: merged,
				};
				queryClient.setQueryData(noteQueryOptions(result.id).queryKey, result);
				// The lists, with and without shared notes, not each note.
				for (const queryKey of [
					notesQueryKey,
					notesWithSharedQueryOptions.queryKey,
				]) {
					void queryClient.invalidateQueries({ queryKey, exact: true });
				}
				if (!current) onCreatedRef.current?.(result);
				onSavedRef.current?.(result);
				setStatus("saved");
				if (merged && !hasFields(pending.current)) {
					running.current = false;
					takeOver(result);
				}
			} catch (err) {
				if (isVersionConflict(err)) {
					stopped.current = true;
					setStatus("conflict");
				} else {
					pending.current = { ...fields, ...pending.current };
					setStatus("failed");
				}
				onErrorRef.current?.(err);
				return;
			} finally {
				running.current = false;
			}
			if (hasFields(pending.current)) void flush(keepalive);
		},
		[queryClient, takeOver],
	);

	/** Records changed fields and saves them after the delay. */
	const change = useCallback(
		(fields: Partial<NoteFields>) => {
			if (stopped.current) return;
			Object.assign(pending.current, fields);
			setStatus((s) => (s === "saved" ? "idle" : s));
			clearTimeout(timer.current);
			timer.current = setTimeout(() => void flush(), autosaveDelay);
		},
		[flush],
	);

	/** Records changed fields and saves them right away. */
	const saveNow = useCallback(
		(fields: Partial<NoteFields> = {}) => {
			if (stopped.current) return;
			Object.assign(pending.current, fields);
			void flush();
		},
		[flush],
	);

	// Leaving the page or closing the tab sends what is left right away.
	useEffect(() => {
		const onPageHide = () => void flush(true);
		const onBeforeUnload = (event: BeforeUnloadEvent) => {
			if (!stopped.current && (hasFields(pending.current) || running.current)) {
				event.preventDefault();
			}
		};
		window.addEventListener("pagehide", onPageHide);
		window.addEventListener("beforeunload", onBeforeUnload);
		return () => {
			window.removeEventListener("pagehide", onPageHide);
			window.removeEventListener("beforeunload", onBeforeUnload);
			void flush(true);
		};
	}, [flush]);

	/** Drops unsaved changes and stops saving, e.g. once the note is deleted. */
	const discard = useCallback(() => {
		clearTimeout(timer.current);
		pending.current = {};
		stopped.current = true;
	}, []);

	/** Drops unsaved changes, but keeps saving later ones. */
	const drop = useCallback(() => {
		clearTimeout(timer.current);
		pending.current = {};
	}, []);

	return {
		status,
		change,
		saveNow,
		retry: () => void flush(),
		discard,
		drop,
		idle,
		takeOver,
		conflictsKept,
		dismissConflicts: () => setConflictsKept(false),
	};
}
