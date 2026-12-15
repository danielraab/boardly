import { Menu } from "@base-ui/react/menu";
import { Link } from "@tanstack/react-router";
import {
	ArrowUpRight,
	CircleUserRound,
	LayoutGrid,
	ListTodo,
	LogIn,
	LogOut,
	NotebookPen,
	Paperclip,
	Radio,
	Rss,
	Settings,
	Share2,
	Star,
	Users,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { useMe, useSignOut } from "#/features/auth/session";
import { githubRepoUrl } from "#/lib/sourceCode";
import { headerButton } from "./buttonStyles";
import { GithubIcon } from "./GithubIcon";
import { menuItem, menuPopup } from "./menuStyles";

export function UserMenu() {
	const { t } = useTranslation();
	const { data: me, isPending } = useMe();
	const signOut = useSignOut();

	return (
		<Menu.Root>
			<Menu.Trigger className={headerButton} aria-label={t("shell.userMenu")}>
				<CircleUserRound className="size-6" strokeWidth={1.75} aria-hidden />
			</Menu.Trigger>
			<Menu.Portal>
				<Menu.Positioner align="end" sideOffset={6} className="z-50">
					<Menu.Popup className={menuPopup}>
						{isPending ? (
							<output className="flex items-center gap-2 px-3 py-2 text-muted">
								<span className="size-4 animate-spin rounded-full border-2 border-line border-t-muted motion-reduce:animate-none" />
								{t("shell.loading")}
							</output>
						) : me ? (
							<>
								<Menu.Group>
									<Menu.GroupLabel className="max-w-64 px-3 pt-2 pb-2.5">
										{me.name && (
											<span className="block truncate font-medium text-ink">
												{me.name}
											</span>
										)}
										<span
											className={`block truncate ${me.name ? "text-muted" : "font-medium text-ink"}`}
										>
											{me.email}
										</span>
									</Menu.GroupLabel>
								</Menu.Group>
								<div className="mx-1 mb-1 border-t border-line" />
								<Menu.LinkItem
									closeOnClick
									className={menuItem}
									render={<Link to="/dashboards" />}
								>
									<LayoutGrid className="size-4 text-muted" aria-hidden />
									{t("shell.dashboards")}
								</Menu.LinkItem>
								<Menu.LinkItem
									closeOnClick
									className={menuItem}
									render={<Link to="/shared" />}
								>
									<Share2 className="size-4 text-muted" aria-hidden />
									{t("shell.shared")}
								</Menu.LinkItem>
								<Menu.LinkItem
									closeOnClick
									className={menuItem}
									render={<Link to="/favourites" />}
								>
									<Star className="size-4 text-muted" aria-hidden />
									{t("shell.favourites")}
								</Menu.LinkItem>
								<Menu.LinkItem
									closeOnClick
									className={menuItem}
									render={<Link to="/notes" />}
								>
									<NotebookPen className="size-4 text-muted" aria-hidden />
									{t("shell.notes")}
								</Menu.LinkItem>
								<Menu.LinkItem
									closeOnClick
									className={menuItem}
									render={<Link to="/todos" />}
								>
									<ListTodo className="size-4 text-muted" aria-hidden />
									{t("shell.todos")}
								</Menu.LinkItem>
								<Menu.LinkItem
									closeOnClick
									className={menuItem}
									render={<Link to="/media" />}
								>
									<Radio className="size-4 text-muted" aria-hidden />
									{t("shell.media")}
								</Menu.LinkItem>
								<Menu.LinkItem
									closeOnClick
									className={menuItem}
									render={<Link to="/feeds" />}
								>
									<Rss className="size-4 text-muted" aria-hidden />
									{t("shell.feeds")}
								</Menu.LinkItem>
								<Menu.LinkItem
									closeOnClick
									className={menuItem}
									render={<Link to="/attachments" />}
								>
									<Paperclip className="size-4 text-muted" aria-hidden />
									{t("shell.attachments")}
								</Menu.LinkItem>
								<Menu.LinkItem
									closeOnClick
									className={menuItem}
									render={<Link to="/groups" />}
								>
									<Users className="size-4 text-muted" aria-hidden />
									{t("shell.groups")}
								</Menu.LinkItem>
								<Menu.LinkItem
									closeOnClick
									className={menuItem}
									render={<Link to="/settings" />}
								>
									<Settings className="size-4 text-muted" aria-hidden />
									{t("shell.settings")}
								</Menu.LinkItem>
								<div className="m-1 border-t border-line" />
								<Menu.LinkItem
									closeOnClick
									className={menuItem}
									render={
										<a
											href={githubRepoUrl}
											target="_blank"
											rel="noopener noreferrer"
											aria-label={`${t("shell.github")} ${t("common.opensInNewTab")}`}
										/>
									}
								>
									<GithubIcon className="size-4 text-muted" />
									{t("shell.github")}
									<ArrowUpRight
										className="ml-auto size-4 text-muted"
										aria-hidden
									/>
								</Menu.LinkItem>
								<div className="m-1 border-t border-line" />
								<Menu.Item className={menuItem} onClick={() => void signOut()}>
									<LogOut className="size-4 text-muted" aria-hidden />
									{t("shell.signOut")}
								</Menu.Item>
							</>
						) : (
							<Menu.LinkItem
								closeOnClick
								className={menuItem}
								render={<Link to="/login" />}
							>
								<LogIn className="size-4 text-muted" aria-hidden />
								{t("shell.signIn")}
							</Menu.LinkItem>
						)}
					</Menu.Popup>
				</Menu.Positioner>
			</Menu.Portal>
		</Menu.Root>
	);
}
