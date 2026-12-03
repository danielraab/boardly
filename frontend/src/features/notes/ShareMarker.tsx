import { Share2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { isOwnNote, type Note, personName } from "./api";

/**
 * The share icon of a note: for a note shared with the user, with the
 * tooltip "Shared by <owner>"; for the user's own note that has a share, with
 * "Shared". Nothing for other notes.
 */
export function ShareMarker({
	note,
	className = "",
}: {
	note: Pick<Note, "level" | "owner" | "shared">;
	className?: string;
}) {
	const { t } = useTranslation();
	const own = isOwnNote(note);
	if (own && !note.shared) return null;
	const text =
		!own && note.owner
			? t("notes.sharedBy", { name: personName(note.owner) })
			: t("notes.sharedMarker");
	return <ShareIcon text={text} className={className} />;
}

/**
 * The share icon of a note of someone else, as widgets show it: with the
 * tooltip "Shared by <owner>".
 */
export function SharedByMarker({
	owner,
	className = "",
}: {
	owner: { slug: string; name: string | null };
	className?: string;
}) {
	const { t } = useTranslation();
	return (
		<ShareIcon
			text={t("notes.sharedBy", { name: personName(owner) })}
			className={className}
		/>
	);
}

function ShareIcon({ text, className }: { text: string; className: string }) {
	return (
		<span
			className={`inline-flex shrink-0 items-center text-accent ${className}`}
			title={text}
		>
			<Share2 className="size-3.5" aria-hidden />
			<span className="sr-only">{text}</span>
		</span>
	);
}
