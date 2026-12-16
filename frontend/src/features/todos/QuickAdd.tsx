import { Plus } from "lucide-react";
import { type FormEvent, type ReactNode, useState } from "react";
import { useTranslation } from "react-i18next";
import { primaryButton, secondaryButton } from "#/components/buttonStyles";
import type { Due, Priority } from "./api";
import { DuePicker, PriorityPicker } from "./parts";

const chip =
	"inline-flex items-center gap-1.5 rounded-md border border-line px-2 py-1 text-xs text-muted hover:bg-paper hover:text-ink";

/** A select next to the due date and priority buttons, such as the project. */
export const quickAddSelect =
	"min-w-0 max-w-full truncate rounded-md border border-line bg-transparent py-1 pr-1 pl-2 text-xs text-ink hover:bg-paper";

/**
 * The inline form that adds todos: Enter adds one and keeps the form open
 * and empty for the next, Escape and "Cancel" close it. extra goes next to
 * the due date and priority, such as a project choice; without ready "Add"
 * is disabled.
 */
export function QuickAddForm({
	onAdd,
	onClose,
	indent = 0,
	extra,
	ready = true,
	failedText,
}: {
	extra?: ReactNode;
	ready?: boolean;
	failedText?: string;
	onAdd: (fields: {
		title: string;
		due: Due | null;
		priority: Priority;
	}) => Promise<unknown>;
	onClose: () => void;
	indent?: number;
}) {
	const { t } = useTranslation();
	const [title, setTitle] = useState("");
	const [due, setDue] = useState<Due | null>(null);
	const [priority, setPriority] = useState<Priority>("normal");
	const [pending, setPending] = useState(false);
	const [failed, setFailed] = useState(false);
	const trimmed = title.trim();

	async function onSubmit(event: FormEvent) {
		event.preventDefault();
		if (!trimmed || pending || !ready) return;
		setPending(true);
		setFailed(false);
		try {
			await onAdd({ title: trimmed, due, priority });
			setTitle("");
			setDue(null);
			setPriority("normal");
		} catch {
			setFailed(true);
		} finally {
			setPending(false);
		}
	}

	return (
		<form
			onSubmit={onSubmit}
			onKeyDown={(e) => {
				if (e.key === "Escape" && !e.defaultPrevented) {
					e.preventDefault();
					onClose();
				}
			}}
			className="my-1 rounded-lg border border-line bg-surface p-2 focus-within:border-ink/40"
			style={{ marginLeft: `${indent}px` }}
		>
			<input
				// biome-ignore lint/a11y/noAutofocus: the form opens on request
				autoFocus
				value={title}
				onChange={(e) => setTitle(e.target.value)}
				placeholder={t("todos.quickAdd.placeholder")}
				aria-label={t("todos.quickAdd.placeholder")}
				maxLength={500}
				className="w-full bg-transparent px-1 py-1 text-sm outline-none placeholder:text-muted"
			/>
			<div className="mt-2 flex flex-wrap items-center gap-2">
				<DuePicker value={due} onChange={setDue} triggerClassName={chip} />
				<PriorityPicker
					value={priority}
					onChange={setPriority}
					triggerClassName={chip}
				/>
				{extra}
				{/* Together, so they wrap as one to the end of the next line. */}
				<span className="ml-auto flex gap-2">
					<button
						type="button"
						className={`${secondaryButton} !py-1 text-sm`}
						onClick={onClose}
					>
						{t("todos.cancel")}
					</button>
					<button
						type="submit"
						className={`${primaryButton} !py-1 text-sm`}
						disabled={!trimmed || pending || !ready}
					>
						{t("todos.quickAdd.add")}
					</button>
				</span>
			</div>
			{failed && (
				<p role="alert" className="mt-2 text-sm text-danger">
					{failedText ?? t("todos.errors.addFailed")}
				</p>
			)}
		</form>
	);
}

/** "Add todo", which opens the form in its place. */
export function AddTodo({
	onAdd,
	label,
}: {
	onAdd: (fields: {
		title: string;
		due: Due | null;
		priority: Priority;
	}) => Promise<unknown>;
	label?: string;
}) {
	const { t } = useTranslation();
	const [open, setOpen] = useState(false);
	if (open)
		return <QuickAddForm onAdd={onAdd} onClose={() => setOpen(false)} />;
	return (
		<button
			type="button"
			onClick={() => setOpen(true)}
			className="group/add flex w-full items-center gap-2.5 rounded-md py-1.5 pl-5 text-sm text-muted hover:text-ink"
		>
			<span className="inline-flex size-[1.375rem] items-center justify-center rounded-full text-accent group-hover/add:bg-accent group-hover/add:text-paper">
				<Plus className="size-4" aria-hidden />
			</span>
			{label ?? t("todos.quickAdd.open")}
		</button>
	);
}
