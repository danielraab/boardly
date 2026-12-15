# app-shell Specification

## Purpose

Defines the global frame around every Boardly page: the header with the product name, the theme switcher, the language switcher and the user avatar with its menu.

## Requirements

### Requirement: Global header
Every page SHALL show a header with the app icon and the app title (see "Configurable app title" in the `app-hosting` capability, "Boardly" by default) on the left, together linking to `/`, and on the right, in this order, the "Add link" button (only for signed-in users, see "Add link button"), the theme switcher, the language switcher and the user avatar. The app icon comes directly before the app title, is drawn in the theme's text colour with the rose star as its only other colour, and is hidden from assistive technology so the link's accessible name stays the app title. On dashboard pages, the dashboard switcher (see the `dashboards` capability) appears right after the app title, separated from it by a slash.

#### Scenario: Header on every page
- **WHEN** a visitor opens `/`, `/login` or an unknown path
- **THEN** the page shows the header with the app icon, "Boardly", the theme switcher, the language switcher and the avatar

#### Scenario: Icon before the product name
- **WHEN** the header is rendered
- **THEN** the app icon is shown directly before "Boardly" inside the same link, and the link's accessible name is "Boardly"

#### Scenario: Custom app title
- **WHEN** the app title is "Boardly Staging" and the header is rendered
- **THEN** the header link shows "Boardly Staging" and its accessible name is "Boardly Staging"

#### Scenario: Icon follows the theme
- **WHEN** the visitor switches from the "white" theme to the "black" theme
- **THEN** the icon's outline changes from dark to light together with the header text, and the star stays rose

#### Scenario: Theme switcher placement
- **WHEN** the header is rendered
- **THEN** the theme switcher button comes directly before the language switcher button

#### Scenario: Header with switcher
- **WHEN** a user with the dashboards "Home" and "Work" opens `/<user-slug>/work`
- **THEN** the header shows "Boardly / Work", where "Work" opens the dashboard switcher

### Requirement: Content width
The header and the page content SHALL share one horizontally centred container that is as wide as the viewport minus the side padding, up to at most 1536 px. On wider viewports the container stays 1536 px wide and the remaining space is split evenly to its left and right. The header always uses the whole container. Each page limits its content to one of the page widths (see "Page widths") inside the container. On pages with the full width, the left edge of the header content and the left edge of the page content line up at every viewport width.

#### Scenario: Wide viewport
- **WHEN** a dashboard is viewed 1920 px wide
- **THEN** the header and the page content are each 1536 px wide and centred, with 192 px of empty space on each side

#### Scenario: Viewport narrower than the cap
- **WHEN** a dashboard is viewed 1280 px wide
- **THEN** the header and the page content span the whole viewport except for the side padding

#### Scenario: Header and content aligned
- **WHEN** a dashboard is viewed at any width
- **THEN** the app icon in the header and the dashboard title start at the same horizontal position

#### Scenario: Header on a narrower page
- **WHEN** the settings page is viewed 1920 px wide
- **THEN** the header is 1536 px wide and the page content is narrower and centred below it

### Requirement: Avatar shows a generic person icon
The avatar SHALL be an icon button that shows a generic person icon, with the same size and corner radius as the other header buttons. It SHALL have an accessible name that describes it as the user menu.

#### Scenario: Avatar rendering
- **WHEN** the header is rendered
- **THEN** the avatar button shows a person icon and has an accessible name such as "User menu" / "Benutzermenü"

### Requirement: User menu opens from the avatar
Activating the avatar SHALL open a menu anchored below it at the top right. The menu SHALL close on Escape, on a click outside it, and after one of its items is activated. It SHALL be fully usable with the keyboard.

#### Scenario: Open and close with the keyboard
- **WHEN** a visitor focuses the avatar, presses Enter and then presses Escape
- **THEN** the menu opens, then closes, and focus returns to the avatar

#### Scenario: Close on outside click
- **WHEN** the menu is open and the visitor clicks outside it
- **THEN** the menu closes

### Requirement: Signed-out menu content
When no user is signed in, the user menu SHALL contain a single "Sign in" / "Anmelden" action that goes to `/login`.

#### Scenario: Sign-in action
- **WHEN** a signed-out visitor opens the user menu and activates "Sign in"
- **THEN** the menu closes and the browser shows `/login`

### Requirement: Not-found page
Any client-side path that matches no route SHALL show a translated not-found message inside the app shell, with a link back to `/`. Because a single path segment is a user address (redirected to `/`) and two segments are a dashboard address, this covers paths with three or more segments, and dashboard addresses that can't be shown (see the `dashboards` capability).

#### Scenario: Unknown path
- **WHEN** a visitor opens `/no/such/page`
- **THEN** the page shows the header and a not-found message with a link to `/`

#### Scenario: Single segment
- **WHEN** a visitor opens `/no-such-page`
- **THEN** the browser shows `/` (it is treated as a user address)

### Requirement: Signed-in menu content
When a user is signed in, the user menu SHALL show, in this order: the display name (if set), the email address, a "Dashboards" / "Dashboards" link to `/dashboards`, a "Shared with me" / "Mit mir geteilt" link to `/shared`, a "Favourites" / "Favoriten" link to `/favourites`, a "Notes" / "Notizen" link to `/notes`, a "Todos" / "Todos" link to `/todos`, a "Media" / "Medien" link to `/media`, a "Feeds" / "Feeds" link to `/feeds`, an "Attachments" / "Anhänge" link to `/attachments`, a "Groups" / "Gruppen" link to `/groups`, a "Settings" / "Einstellungen" link to `/settings`, a divider, a "GitHub" link to `https://github.com/danielraab/boardly`, a divider, and a "Sign out" / "Abmelden" action.

The "GitHub" item SHALL show the GitHub mark and a visible external-link marker. It SHALL open the repository in a new tab without giving the new page access to the opener, and its accessible name SHALL say that it opens in a new tab ("GitHub (opens in new tab)" / "GitHub (öffnet in neuem Tab)"). The signed-out menu doesn't show it.

#### Scenario: Menu with name
- **WHEN** a signed-in user named "Ann" with email `ann@example.org` opens the user menu
- **THEN** it shows "Ann", `ann@example.org`, "Dashboards", "Shared with me", "Favourites", "Notes", "Todos", "Media", "Feeds", "Attachments", "Groups", "Settings", "GitHub" and "Sign out" in this order

#### Scenario: Menu without name
- **WHEN** a signed-in user without a display name opens the user menu
- **THEN** it shows the email address followed by "Dashboards", "Shared with me", "Favourites", "Notes", "Todos", "Media", "Feeds", "Attachments", "Groups", "Settings", "GitHub" and "Sign out", with no empty name line

#### Scenario: Dashboards link
- **WHEN** the user activates "Dashboards"
- **THEN** the menu closes and the browser shows `/dashboards`

#### Scenario: Favourites link
- **WHEN** the user activates "Favourites"
- **THEN** the menu closes and the browser shows `/favourites`

#### Scenario: Notes link
- **WHEN** the user activates "Notes"
- **THEN** the menu closes and the browser shows `/notes`

#### Scenario: Media link
- **WHEN** the user activates "Media"
- **THEN** the menu closes and the browser shows `/media`

#### Scenario: Feeds link
- **WHEN** the user activates "Feeds"
- **THEN** the menu closes and the browser shows `/feeds`

#### Scenario: Attachments link
- **WHEN** the user activates "Attachments"
- **THEN** the menu closes and the browser shows `/attachments`

#### Scenario: Settings link
- **WHEN** the user activates "Settings"
- **THEN** the menu closes and the browser shows `/settings`

#### Scenario: GitHub link
- **WHEN** the user activates "GitHub"
- **THEN** the menu closes, `https://github.com/danielraab/boardly` opens in a new tab and the current page stays as it was

#### Scenario: GitHub item is separated
- **WHEN** a signed-in user opens the user menu
- **THEN** dividers separate "GitHub" from "Settings" above and from "Sign out" below

#### Scenario: Shared with me link
- **WHEN** the user activates "Shared with me"
- **THEN** the menu closes and the browser shows `/shared`

#### Scenario: Groups link
- **WHEN** the user activates "Groups"
- **THEN** the menu closes and the browser shows `/groups`

#### Scenario: Todos link
- **WHEN** the user activates "Todos"
- **THEN** the menu closes and the browser shows `/todos`

### Requirement: Menu while session is loading
While the web app doesn't know yet whether a user is signed in, the avatar SHALL be shown but its menu SHALL contain neither the signed-out nor the signed-in actions.

#### Scenario: Slow session lookup
- **WHEN** the current-user request hasn't completed yet and the visitor opens the user menu
- **THEN** the menu shows a loading indicator and no "Sign in" or "Sign out" action

### Requirement: Favicon
Every page SHALL declare the app icon as its favicon, as an SVG file served by the app at `/favicon.svg`. The favicon SHALL have a transparent background. Its outline SHALL be dark when the browser uses a light colour scheme and light when it uses a dark colour scheme; the star SHALL be rose in both.

#### Scenario: Favicon is declared
- **WHEN** a visitor loads any page
- **THEN** the document head links `/favicon.svg` as an SVG icon

#### Scenario: Favicon is served
- **WHEN** a client requests `GET /favicon.svg`
- **THEN** the server responds with the SVG icon, not the web app's `index.html`

#### Scenario: Dark browser
- **WHEN** the browser uses a dark colour scheme
- **THEN** the favicon's outline is drawn in a light colour and remains visible on the dark tab bar

### Requirement: Document title
The document title (shown in the browser tab) SHALL be `<page title> - <app title>` on every page that has a page title, where the page title is the translated text of the page's main heading and the app title is the configured one (see "Configurable app title" in the `app-hosting` capability, "Boardly" by default). On dashboard pages, including `/` when it shows the default dashboard, the page title SHALL be the dashboard's title. On the legal pages, the page title SHALL be the page's translated name, "Imprint" / "Impressum" or "Privacy" / "Datenschutz", whatever headings the operator's content has. Pages without a page title of their own (the landing page, the signed-in start page without a default dashboard, and pages while they load) SHALL have the app title as their title. The title SHALL update when the visitor navigates, when the language changes and when the shown dashboard's title changes.

#### Scenario: App page
- **WHEN** a signed-in user opens `/settings` in English
- **THEN** the document title is "Settings - Boardly"

#### Scenario: Dashboard page
- **WHEN** a user opens `/<user-slug>/work` for the dashboard "Work"
- **THEN** the document title is "Work - Boardly"

#### Scenario: Default dashboard on the start page
- **WHEN** a signed-in user whose default dashboard is "Home" opens `/`
- **THEN** the document title is "Home - Boardly"

#### Scenario: Landing page
- **WHEN** a signed-out visitor opens `/`
- **THEN** the document title is "Boardly"

#### Scenario: Legal page
- **WHEN** a visitor opens `/privacy` in English and the content's first heading is "Data protection notice"
- **THEN** the document title is "Privacy - Boardly"

#### Scenario: Navigation
- **WHEN** a signed-in user on `/favourites` follows a link to `/dashboards`
- **THEN** the document title changes from "Favourites - Boardly" to "Dashboards - Boardly"

#### Scenario: Language change
- **WHEN** a user on `/favourites` switches the language from English to German
- **THEN** the document title changes to "Favoriten - Boardly"

#### Scenario: Not-found page
- **WHEN** a visitor opens `/no/such/page` in English
- **THEN** the document title is "Page not found - Boardly"

#### Scenario: Custom app title
- **WHEN** the app title is "Boardly Staging" and a signed-in user opens `/settings` in English
- **THEN** the document title is "Settings - Boardly Staging"

### Requirement: App title in translated texts
Translated texts that name the product SHALL show the configured app title instead of a fixed "Boardly", in every supported language. This covers the landing page's features heading, the text on the sign-in confirmation page and the message for a reserved user address.

#### Scenario: Default title
- **WHEN** a visitor opens the sign-in confirmation page in English and the app title is "Boardly"
- **THEN** the page reads "Confirm to sign in to Boardly in this browser."

#### Scenario: Custom title in German
- **WHEN** the app title is "Boardly Staging" and a user who chose German enters a reserved user address
- **THEN** the message reads "Diese Adresse ist für Boardly Staging reserviert. Bitte wähle eine andere."

### Requirement: Add link button
When a user is signed in, the header SHALL show an icon button with a plus icon, the same size and corner radius as the other header buttons, directly before the theme switcher. Its accessible name and tooltip SHALL be "Add link" / "Link hinzufügen". It SHALL link to `/share`, the "Save link" page (see the `pwa` capability). Signed-out visitors and visitors whose session is still loading SHALL NOT see it.

#### Scenario: Open the save link page
- **WHEN** a signed-in user activates "Add link" in the header
- **THEN** the browser shows `/share` with an empty form

#### Scenario: Signed-out visitor
- **WHEN** a signed-out visitor opens `/`
- **THEN** the header has no "Add link" button

#### Scenario: Placement
- **WHEN** a signed-in user's header is rendered
- **THEN** the "Add link" button comes directly before the theme switcher

### Requirement: Page widths
Every page inside the app shell SHALL use exactly one of these page widths for its content. Each is a horizontally centred column inside the container; on a viewport too narrow for it, the column takes the container's whole width minus the side padding.

| Width  | At most                        | Pages |
|--------|--------------------------------|-------|
| full   | the container's width (1536 px) | a dashboard (own, default dashboard on the home page, public, shared), the notes overview |
| wide   | 1152 px                        | favourites, the dashboards list, "Shared with me", the groups page, the media page, the landing page |
| narrow | 768 px                         | settings, the full-page note editor, the not-found page, the home page when no default dashboard is shown, the imprint and the privacy policy |
| focus  | 448 px                         | login, login verification, "Save link", the invitation page |

Choosing a page width SHALL only set the page's outer width and horizontal position; the layout inside the page stays as it is.

#### Scenario: Settings on a wide screen
- **WHEN** the settings page is viewed 1920 px wide
- **THEN** its title, tabs and cards are at most 768 px wide and centred in the viewport

#### Scenario: Settings on a phone
- **WHEN** the settings page is viewed 375 px wide
- **THEN** its content spans the viewport minus the side padding, as before

#### Scenario: Favourites on a wide screen
- **WHEN** the favourites page is viewed 1920 px wide
- **THEN** its content is at most 1152 px wide and centred in the viewport

#### Scenario: Landing page on a wide screen
- **WHEN** a signed-out visitor views the landing page 1920 px wide
- **THEN** its content is at most 1152 px wide and centred in the viewport

#### Scenario: Notes overview on a wide screen
- **WHEN** the notes overview is viewed 1920 px wide
- **THEN** its content is 1536 px wide, like a dashboard

#### Scenario: Note editor on a wide screen
- **WHEN** a note is opened on its own page 1920 px wide
- **THEN** the editor is at most 768 px wide and centred in the viewport

#### Scenario: Login on a wide screen
- **WHEN** the login page is viewed 1920 px wide
- **THEN** its content is at most 448 px wide and centred in the viewport

#### Scenario: Media page on a wide screen
- **WHEN** the media page is viewed 1920 px wide
- **THEN** its content is at most 1152 px wide and centred in the viewport

#### Scenario: Legal page on a wide screen
- **WHEN** the imprint is viewed 1920 px wide
- **THEN** its content is at most 768 px wide and centred in the viewport

#### Scenario: Groups page on a wide screen
- **WHEN** the groups page is viewed 1920 px wide
- **THEN** its content is at most 1152 px wide and centred in the viewport

### Requirement: Global footer
Every page inside the app shell SHALL end with a slim footer below the page content, in the same container as the header. It is a `contentinfo` landmark, in small muted text. On pages shorter than the viewport, it sits at the bottom of the viewport. On longer pages, it comes after the content.

- On the left, "Imprint" / "Impressum" and "Privacy" / "Datenschutz" link to the configured legal pages (see the `legal-pages` capability), separated by a dot. A page that isn't configured has no link. When analytics consent is on (see the `analytics-consent` capability), a "Cookie settings" / "Cookie-Einstellungen" button follows the legal links, separated by a dot, and opens the consent settings. When analytics consent is off, the footer has no such button. A link to a page served from files opens it in the same tab. A link to an external URL opens it in a new tab without giving the new page access to the opener, shows a visible external-link marker, and has an accessible name that says it opens in a new tab.
- On the right, "Open source" / "Open Source" is followed by a "GitHub" link to `https://github.com/danielraab/boardly`. It shows the GitHub mark, hidden from assistive technology, and a visible external-link marker. It opens in a new tab without giving the new page access to the opener. Its accessible name is "GitHub (opens in new tab)" / "GitHub (öffnet in neuem Tab)", and it points to the repository even when the app title is customised.

At narrow widths, the two groups SHALL wrap onto separate lines instead of scrolling horizontally.

#### Scenario: Footer on every page
- **WHEN** a visitor opens `/`, `/login`, a dashboard, `/settings` or an unknown path
- **THEN** the page ends with the footer, and the footer shows "Open source · GitHub"

#### Scenario: Both legal pages from files
- **WHEN** the imprint and the privacy policy are served from files and a visitor views any page in German
- **THEN** the footer shows "Impressum · Datenschutz", linking to `/imprint` and `/privacy` in the same tab

#### Scenario: External privacy policy
- **WHEN** the privacy policy is `https://example.at/datenschutz`
- **THEN** the footer's "Privacy" link points there, opens in a new tab, shows the external-link marker and is named "Privacy (opens in new tab)"

#### Scenario: Nothing configured
- **WHEN** no legal page is configured
- **THEN** the footer shows only "Open source · GitHub"

#### Scenario: Short page
- **WHEN** the login page is viewed in a viewport taller than its content
- **THEN** the footer is at the bottom of the viewport

#### Scenario: Narrow viewport
- **WHEN** a page with both legal links is shown at 320 px width
- **THEN** the legal links and "Open source · GitHub" are on separate lines and nothing scrolls horizontally

#### Scenario: Cookie settings with consent on
- **WHEN** analytics consent is on, the privacy policy is served from files, and a visitor views any page in German
- **THEN** the footer shows "Datenschutz · Cookie-Einstellungen", and activating "Cookie-Einstellungen" opens the consent settings

#### Scenario: No cookie settings with consent off
- **WHEN** analytics consent is off
- **THEN** the footer has no "Cookie settings" button
