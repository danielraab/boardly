import { screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import i18n from "#/i18n";
import { renderApp } from "#/test/renderApp";
import { features } from "./features";

describe("landing page", () => {
	it("shows the hero with name, tagline and a sign-in call to action", async () => {
		renderApp("/");
		expect(
			await screen.findByRole("heading", { level: 1, name: "Boardly" }),
		).toBeVisible();
		expect(
			screen.getByText(
				"Your everyday helper: start page, bookmarks, notes and todos, self-hosted.",
			),
		).toBeVisible();
		expect(screen.getByRole("link", { name: "Sign in" })).toHaveAttribute(
			"href",
			"/login",
		);
	});

	it("shows the German tagline", async () => {
		await i18n.changeLanguage("de");
		renderApp("/");
		expect(
			await screen.findByText(
				"Dein Helfer für jeden Tag: Startseite, Lesezeichen, Notizen und Todos, selbst gehostet.",
			),
		).toBeVisible();
	});

	it("shows a dashboard sketch instead of a placeholder", async () => {
		renderApp("/");
		expect(
			await screen.findByRole("figure", {
				name: "Illustration of a Boardly dashboard with favourites, links, a note, a todo list and a radio widget",
			}),
		).toBeVisible();
		expect(screen.queryByText("Screenshot coming soon")).toBeNull();
	});

	it("renders one card per feature with translated texts", async () => {
		renderApp("/");
		const list = await screen.findByRole("list");
		const items = within(list).getAllByRole("listitem");
		expect(items).toHaveLength(features.length);
		expect(
			items.map((item) => within(item).getByRole("heading").textContent),
		).toEqual([
			"Your start page, your way",
			"Every bookmark in one place",
			"Notes right next to your links",
			"Get things done, without another app",
			"News and podcasts in one stream",
			"Your radio, one click away",
			"Share with the people you choose",
			"Works with the apps you already use",
			"Your data stays yours",
		]);
		const [
			dashboards,
			favourites,
			notes,
			todos,
			feeds,
			radio,
			sharing,
			apps,
			data,
		] = items;
		expect(dashboards).toHaveTextContent(/todos, feeds and radio stations/);
		expect(dashboards).not.toHaveTextContent(/share|public/i);
		expect(favourites).toHaveTextContent(/readable copy/);
		expect(notes).toHaveTextContent(/categories.*photos, files and places/);
		expect(notes).not.toHaveTextContent(/todo/i);
		expect(todos).toHaveTextContent(
			/projects.*subtasks, due dates and priorities.*board.*inbox/,
		);
		expect(feeds).toHaveTextContent(
			/RSS, Atom and JSON.*search.*where you stopped/,
		);
		expect(radio).toHaveTextContent(/stations, podcasts and Spotify playlists/);
		expect(sharing).toHaveTextContent(
			/dashboards, folders, notes and todo projects.*groups.*view.*edit.*public/,
		);
		expect(apps).toHaveTextContent(
			/Karakeep.*Linkwarden.*MoeMemos.*Floccus.*CalDAV/,
		);
		expect(data).toHaveTextContent(/own server.*without passwords.*Export/);
	});

	it("links GitHub next to the call to action, in a new tab", async () => {
		renderApp("/");
		await screen.findByRole("heading", { level: 1 });
		const hero = screen.getByRole("link", { name: "Sign in" }).parentElement;
		const github = within(hero as HTMLElement).getByRole("link", {
			name: "GitHub (opens in new tab)",
		});
		expect(github).toHaveAttribute(
			"href",
			"https://github.com/danielraab/boardly",
		);
		expect(github).toHaveAttribute("target", "_blank");
		expect(github).toHaveAttribute("rel", "noopener noreferrer");
	});

	it("ends with the app's footer and has none of its own", async () => {
		renderApp("/");
		await screen.findByRole("heading", { level: 1 });
		const footers = screen.getAllByRole("contentinfo");
		expect(footers).toHaveLength(1);
		const footer = footers[0];
		expect(within(footer).getByText("Open source")).toBeVisible();
		expect(
			within(footer).getByRole("link", { name: "GitHub (opens in new tab)" }),
		).toHaveAttribute("href", "https://github.com/danielraab/boardly");
	});
});
