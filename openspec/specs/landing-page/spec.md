# landing-page Specification

## Purpose

The public page at `/` that introduces Boardly to signed-out visitors as an everyday helper: start page, bookmarks and notes in one self-hosted place, with a product sketch and a short feature overview.

## Requirements

### Requirement: Landing page for signed-out visitors
When no user is signed in, `/` SHALL show the landing page: a hero area with the app title (see "Configurable app title" in the `app-hosting` capability, "Boardly" by default), a one-line translated tagline that presents Boardly as an everyday helper for a start page, bookmarks, notes and todos (self-hosted), a call to action that goes to `/login` and, next to it, a secondary "GitHub" link to the Boardly repository (see "GitHub links").

#### Scenario: Visitor opens root
- **WHEN** a signed-out visitor opens `/`
- **THEN** the page shows "Boardly", the tagline, a sign-in call to action and a "GitHub" link next to it

#### Scenario: Tagline frames the everyday helper
- **WHEN** a signed-out visitor opens `/` with the English locale
- **THEN** the tagline reads "Your everyday helper: start page, bookmarks, notes and todos, self-hosted."

#### Scenario: German tagline
- **WHEN** a signed-out visitor opens `/` with the German locale
- **THEN** the tagline reads "Dein Helfer für jeden Tag: Startseite, Lesezeichen, Notizen und Todos, selbst gehostet."

#### Scenario: Custom app title
- **WHEN** the app title is "Boardly Staging" and a signed-out visitor opens `/`
- **THEN** the hero shows "Boardly Staging"

#### Scenario: Call to action
- **WHEN** the visitor activates the call to action
- **THEN** the browser shows `/login`

#### Scenario: GitHub link in the hero
- **WHEN** the landing page is rendered
- **THEN** the hero's "GitHub" link points to `https://github.com/danielraab/boardly` and looks less prominent than the call to action

### Requirement: Responsive layout
The landing page SHALL be usable at widths from 320px upwards without horizontal scrolling.

#### Scenario: Narrow viewport
- **WHEN** the landing page is shown at 320px width
- **THEN** all content is visible without horizontal scrolling and the feature cards stack in one column

### Requirement: GitHub links
Every GitHub link on the landing page SHALL point to `https://github.com/danielraab/boardly`, even when the app title is customised. Each one SHALL show the GitHub mark, which is hidden from assistive technology, and a visible external-link marker. It SHALL open in a new tab without giving the new page access to the opener. Its accessible name SHALL say that it opens in a new tab.

#### Scenario: Opens in a new tab
- **WHEN** the visitor activates a GitHub link on the landing page
- **THEN** the repository opens in a new tab and the landing page stays open

#### Scenario: Accessible name
- **WHEN** a screen reader reads a GitHub link on the landing page
- **THEN** its name is "GitHub (opens in new tab)" / "GitHub (öffnet in neuem Tab)"

#### Scenario: Custom app title keeps the link
- **WHEN** the app title is "Boardly Staging"
- **THEN** the GitHub links still point to `https://github.com/danielraab/boardly`

### Requirement: Product sketch
The landing page SHALL show a stylised product sketch of a dashboard in a fixed-aspect area below the hero. The sketch MUST depict Boardly's everyday surface: a favourites tree, links, a note, a todo list, and a media widget (stations). The note, the todo list and the media widget SHALL sit in one row next to the favourites tree, and the note MUST look different from the todo list. It MUST use the page's theme colours so it remains readable in every theme. It MUST NOT show a fixed mini-player bar, third-party product marks, or a label that the area is a placeholder. Decorative sketch content that is not meaningful text MAY be hidden from assistive technology; the figure SHALL have an accessible name that describes it as an illustration of a Boardly dashboard.

#### Scenario: Sketch visible
- **WHEN** the landing page is rendered
- **THEN** it shows a product sketch area with a fixed aspect ratio that is not labelled as a placeholder

#### Scenario: Everyday surface cues
- **WHEN** a visitor looks at the product sketch at 640px width or more
- **THEN** the sketch shows a favourites tree, links, and a row with a note, a todo list and a media widget

#### Scenario: Note and todo list differ
- **WHEN** a visitor looks at the product sketch
- **THEN** the note shows text lines without checkboxes and the todo list shows round checkboxes, priority colours and due dates

#### Scenario: Narrow viewport
- **WHEN** the product sketch is shown at 320px width
- **THEN** it shows the favourites tree, links, note and todo list in two columns, without horizontal scrolling

#### Scenario: Theme colours
- **WHEN** the visitor switches the colour theme
- **THEN** the sketch colours follow the active theme

#### Scenario: Accessible name
- **WHEN** a screen reader reaches the product sketch with the English locale
- **THEN** it announces "Illustration of a Boardly dashboard with favourites, links, a note, a todo list and a radio widget"

### Requirement: Feature overview
The landing page SHALL contain a list of feature entries below the product sketch, each with an icon, a translated title and a translated description. The content comes from a data list so entries can be added or replaced without changing the layout component. The list SHALL present nine entries in this order: dashboards, favourites, notes, todos, feeds, media, sharing, connected apps and your data. Titles SHALL name the benefit for the visitor.

#### Scenario: Feature entries rendered
- **WHEN** the landing page is rendered
- **THEN** it shows nine feature entries, one per item in the feature list, with translated title and description

#### Scenario: Everyday capabilities first
- **WHEN** the landing page is rendered
- **THEN** the first four feature entries cover dashboards, favourites, notes and todos

#### Scenario: Dashboards no longer only public sharing
- **WHEN** the landing page is rendered
- **THEN** the dashboards entry names links, notes, todos, feeds and radio stations as dashboard content and does not describe sharing

#### Scenario: Favourites keep a readable copy
- **WHEN** the landing page is rendered
- **THEN** the favourites entry says that a readable copy of a link stays when the page is gone

#### Scenario: Notes without todo lists
- **WHEN** the landing page is rendered
- **THEN** the notes entry names categories, photos, files and places, and no longer names todo lists

#### Scenario: Todos
- **WHEN** the landing page is rendered
- **THEN** a feature entry says that todos are planned in projects with sections, subtasks, due dates and priorities, as a list or a board, with an inbox for new todos

#### Scenario: Feeds
- **WHEN** the landing page is rendered
- **THEN** a feature entry says that RSS, Atom and JSON feeds can be followed and searched, and that podcast episodes continue where they stopped

#### Scenario: Radio
- **WHEN** the landing page is rendered
- **THEN** a feature entry says that stations, podcasts and Spotify playlists can be played from any page while browsing on

#### Scenario: Sharing
- **WHEN** the landing page is rendered
- **THEN** a feature entry says that dashboards, folders, notes and todo projects can be shared with people or groups to view or edit, and that a dashboard can be public

#### Scenario: Connected apps
- **WHEN** the landing page is rendered
- **THEN** a feature entry names the Karakeep and Linkwarden extensions and apps, MoeMemos, Floccus, and CalDAV apps for todos

#### Scenario: Your data
- **WHEN** the landing page is rendered
- **THEN** the last feature entry says that Boardly runs on your own server, signs in without passwords, and exports all data at any time
