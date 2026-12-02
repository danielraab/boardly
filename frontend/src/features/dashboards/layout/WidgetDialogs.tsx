import { Dialog } from "@base-ui/react/dialog";
import { type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { primaryButton, secondaryButton } from "#/components/buttonStyles";
import { dialogBackdrop, dialogPopup } from "#/components/dialogStyles";
import { type ContentWidget, ownerName } from "../api";
import {
	findKind,
	type WidgetKind,
	widgetGroups,
	widgetKinds,
} from "../widgets/registry";
import { WidthField } from "./SizeFields";

/** Lists the widget kinds; picking one closes the picker. */
export function WidgetPicker({
	open,
	onPick,
	onClose,
}: {
	open: boolean;
	onPick: (kind: WidgetKind) => void;
	onClose: () => void;
}) {
	const { t } = useTranslation();
	return (
		<Dialog.Root open={open} onOpenChange={(o) => !o && onClose()}>
			<Dialog.Portal>
				<Dialog.Backdrop className={dialogBackdrop} />
				<Dialog.Popup
					className={`${dialogPopup} max-h-[calc(100dvh-2rem)] overflow-y-auto`}
				>
					<Dialog.Title className="text-lg font-semibold">
						{t("dashboards.widgetPicker.title")}
					</Dialog.Title>
					<Dialog.Description className="mt-1 text-sm text-muted">
						{t("dashboards.widgetPicker.text")}
					</Dialog.Description>
					{widgetGroups.map((group) => {
						const kinds = widgetKinds.filter((k) => k.group === group);
						if (kinds.length === 0) return null;
						const headingId = `widget-group-${group}`;
						return (
							<section key={group} aria-labelledby={headingId} className="mt-5">
								<h3
									id={headingId}
									className="text-xs font-semibold tracking-wide text-muted uppercase"
								>
									{t(`dashboards.widgetPicker.groups.${group}`)}
								</h3>
								<ul className="mt-2 space-y-2">
									{kinds.map((kind) => (
										<li key={kind.kind}>
											<button
												type="button"
												onClick={() => onPick(kind)}
												className="flex w-full items-start gap-3 rounded-lg border border-line px-4 py-3 text-left hover:border-ink"
											>
												<kind.icon
													className="mt-0.5 size-5 shrink-0"
													aria-hidden
												/>
												<span className="min-w-0">
													<span className="block font-medium">
														{t(kind.labelKey)}
													</span>
													<span className="block text-sm text-muted">
														{t(kind.descriptionKey)}
													</span>
												</span>
											</button>
										</li>
									))}
								</ul>
							</section>
						);
					})}
					<div className="mt-6 flex justify-end">
						<Dialog.Close className={secondaryButton}>
							{t("dashboards.widgetDialog.cancel")}
						</Dialog.Close>
					</div>
				</Dialog.Popup>
			</Dialog.Portal>
		</Dialog.Root>
	);
}

/**
 * Opens the settings of a content widget's kind. Someone else's widget only
 * offers its width, and deleting it when canDelete is set.
 */
export function WidgetDialog({
	target,
	canDelete = true,
	desktopColumns,
	onApply,
	onDelete,
	onClose,
}: {
	target: { widget: ContentWidget; isNew: boolean } | null;
	/** For someone else's widget: whether the user may delete it. */
	canDelete?: boolean;
	desktopColumns: number;
	onApply: (widget: ContentWidget) => void;
	onDelete: (widget: ContentWidget) => void;
	onClose: () => void;
}) {
	const { t } = useTranslation();
	const kind = target ? findKind(target.widget.kind) : undefined;
	return (
		<Dialog.Root
			open={target !== null && kind !== undefined}
			onOpenChange={(open) => !open && onClose()}
		>
			<Dialog.Portal>
				<Dialog.Backdrop className={dialogBackdrop} />
				<Dialog.Popup
					className={`${dialogPopup} max-h-[calc(100dvh-2rem)] overflow-y-auto`}
				>
					{target && kind && target.widget.mine === false && (
						<OthersWidgetSettings
							key={target.widget.id}
							widget={target.widget}
							label={t(kind.labelKey)}
							canDelete={canDelete}
							desktopColumns={desktopColumns}
							onApply={onApply}
							onDelete={() => onDelete(target.widget)}
						/>
					)}
					{target && kind && target.widget.mine !== false && (
						<kind.Settings
							key={target.widget.id}
							widget={target.widget}
							isNew={target.isNew}
							desktopColumns={desktopColumns}
							onApply={onApply}
							onDelete={() => onDelete(target.widget)}
						/>
					)}
				</Dialog.Popup>
			</Dialog.Portal>
		</Dialog.Root>
	);
}

/** The settings of someone else's widget: only its width belongs to the layout. */
function OthersWidgetSettings({
	widget,
	label,
	canDelete,
	desktopColumns,
	onApply,
	onDelete,
}: {
	widget: ContentWidget;
	label: string;
	canDelete: boolean;
	desktopColumns: number;
	onApply: (widget: ContentWidget) => void;
	onDelete: () => void;
}) {
	const { t } = useTranslation();
	const [width, setWidth] = useState(widget.width);

	function onSubmit(event: FormEvent) {
		event.preventDefault();
		onApply({ ...widget, width });
	}

	return (
		<>
			<Dialog.Title className="text-lg font-semibold">{label}</Dialog.Title>
			<Dialog.Description className="mt-1 text-sm text-muted">
				{t("dashboards.widgetDialog.belongsTo", {
					name: ownerName(widget.owner),
				})}
			</Dialog.Description>
			<form className="mt-5 space-y-4" onSubmit={onSubmit} noValidate>
				<WidthField
					width={width}
					onChange={setWidth}
					desktopColumns={desktopColumns}
					idPrefix="widget"
					offerFull
				/>
				<div className="flex flex-wrap items-center justify-end gap-3 pt-2">
					{canDelete && (
						<button
							type="button"
							onClick={onDelete}
							className="mr-auto text-sm font-medium text-red-700 hover:underline"
						>
							{t("dashboards.widgetDialog.delete")}
						</button>
					)}
					<Dialog.Close className={secondaryButton}>
						{t("dashboards.widgetDialog.cancel")}
					</Dialog.Close>
					<button type="submit" className={primaryButton}>
						{t("dashboards.widgetDialog.apply")}
					</button>
				</div>
			</form>
		</>
	);
}
