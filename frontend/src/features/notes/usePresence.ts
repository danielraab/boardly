import { useEffect, useRef, useState } from "react";
import { leavePresence, reportPresence } from "./api";

/** How often an open editor reports that it has the note open. */
export const presenceInterval = 15_000;

/**
 * Reports that this editor has the note open: when it opens, every 15
 * seconds while the browser tab is visible, and right away when the tab
 * becomes visible again; and that it closed the note when it unmounts.
 * Returns the names of the other editors that have the note open. onVersion
 * gets the note's current version from every answer.
 */
export function usePresence(
	noteId: string | null,
	onVersion: (version: number) => void,
) {
	const [others, setOthers] = useState<string[]>([]);
	const onVersionRef = useRef(onVersion);
	onVersionRef.current = onVersion;

	useEffect(() => {
		if (!noteId) return;
		const clientId = crypto.randomUUID();
		let active = true;
		let timer: ReturnType<typeof setTimeout> | undefined;
		const report = async () => {
			clearTimeout(timer);
			if (document.visibilityState !== "visible") return;
			try {
				const answer = await reportPresence(noteId, clientId);
				if (!active) return;
				setOthers(answer.others.map((o) => o.name));
				onVersionRef.current(answer.version);
			} catch {
				// The hint is optional; the next report tries again.
			}
			if (active) timer = setTimeout(() => void report(), presenceInterval);
		};
		const onVisibility = () => {
			if (document.visibilityState === "visible") void report();
			else clearTimeout(timer);
		};
		void report();
		document.addEventListener("visibilitychange", onVisibility);
		return () => {
			active = false;
			clearTimeout(timer);
			document.removeEventListener("visibilitychange", onVisibility);
			setOthers([]);
			void leavePresence(noteId, clientId).catch(() => {});
		};
	}, [noteId]);

	return others;
}
