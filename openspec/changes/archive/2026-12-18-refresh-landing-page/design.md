# Design

## Context

The landing page (`frontend/src/features/landing/`) renders a hero, `DashboardSketch` and a
feature grid fed by the `features` list in `features.ts`, with texts under `features.<id>.*` in
`en.json` and `de.json`. The sketch is a CSS grid: 2×2 on phones, and from `sm` up 12 columns
with the favourites panel spanning 4 columns and 2 rows, links over 8 columns, and note and media
over 4 columns each below the links. The reviewed mock-up is
https://claude.ai/artifact/R3SKk9pBbnyv4oC61Nu3as (Version "Proposed", Sketch "B").

## Goals / Non-Goals

**Goals:**
- Texts, order and icons of the 9 entries as listed below, in English and German.
- A sketch with note, todo list and media side by side, still theme-aware and animated like today.

**Non-Goals:**
- No change to the hero layout, the call to action, the GitHub links or the footer.
- No screenshots or real data in the sketch.
- No new landing sections (FAQ, comparison, pricing).

## Decisions

### Feature list: ids and icons

`FeatureId` becomes
`"dashboards" | "favourites" | "notes" | "todos" | "feeds" | "radio" | "sharing" | "apps" | "data"`,
in that order. The id `radio` stays for the media entry, because the entry keeps its title and
the id is only a translation key. New icons from lucide-react: `ListChecks` (todos), `Rss`
(feeds), `Users` (sharing), `ShieldCheck` (data). The existing icons stay. Nine entries fill the
`lg:grid-cols-3` grid in three full rows, so the layout component doesn't change.

### Texts

| id | EN title | EN description |
|---|---|---|
| dashboards | Your start page, your way | Put links, notes, todos, feeds and radio stations on dashboards and arrange them right in the browser. |
| favourites | Every bookmark in one place | Keep all your links in one tree of folders, with a readable copy that stays when the page is gone. Bring them over from your browser, Karakeep or Linkwarden in a single import. |
| notes | Notes right next to your links | Jot down ideas on colourful notes, sorted into categories, with photos, files and places, and put them on any dashboard. |
| todos | Get things done, without another app | Plan in projects with sections, subtasks, due dates and priorities, as a list or a board. Everything new lands in your inbox. |
| feeds | News and podcasts in one stream | Follow RSS, Atom and JSON feeds, search them, and listen to episodes that pick up where you stopped. |
| radio | Your radio, one click away | Collect stations, podcasts and Spotify playlists and play them from any page, while you keep browsing. |
| sharing | Share with the people you choose | Share dashboards, folders, notes and todo projects with friends or groups, to view or to edit together. Or make a dashboard public. |
| apps | Works with the apps you already use | Save links with the Karakeep or Linkwarden extensions and apps, write notes in MoeMemos, sync bookmarks with Floccus, and todos with any CalDAV app such as Tasks.org or Thunderbird. |
| data | Your data stays yours | On your own server, without passwords: sign in with a link or a passkey. Export everything at any time and take it with you. |

| id | DE title | DE description |
|---|---|---|
| dashboards | Deine Startseite, wie du sie willst | Stell Links, Notizen, Todos, Feeds und Radiosender auf Dashboards zusammen und ordne sie direkt im Browser an. |
| favourites | Alle Lesezeichen an einem Ort | Alle Links in einem Baum aus Ordnern, mit einer lesbaren Kopie, die bleibt, auch wenn die Seite verschwindet. Hol sie mit einem einzigen Import aus deinem Browser, Karakeep oder Linkwarden. |
| notes | Notizen direkt neben deinen Links | Halte Ideen auf farbigen Notizen fest, sortiert in Kategorien, mit Fotos, Dateien und Orten, und stell sie auf jedes Dashboard. |
| todos | Erledigt, ohne noch eine App | Plane in Projekten mit Abschnitten, Unteraufgaben, Fälligkeiten und Prioritäten, als Liste oder Board. Alles Neue landet in deiner Inbox. |
| feeds | News und Podcasts in einem Strom | Folge RSS-, Atom- und JSON-Feeds, durchsuche sie und hör Folgen, die dort weiterlaufen, wo du aufgehört hast. |
| radio | Dein Radio, einen Klick entfernt | Sammle Sender, Podcasts und Spotify-Playlists und spiel sie auf jeder Seite ab, während du weiterklickst. |
| sharing | Teile mit den Menschen, die du wählst | Teile Dashboards, Ordner, Notizen und Todo-Projekte mit Freunden oder Gruppen, zum Ansehen oder gemeinsamen Bearbeiten. Oder mach ein Dashboard öffentlich. |
| apps | Mit den Apps, die du schon nutzt | Speichere Links mit den Erweiterungen und Apps von Karakeep oder Linkwarden, schreib Notizen in MoeMemos, synchronisiere Lesezeichen mit Floccus und Todos mit jeder CalDAV-App wie Tasks.org oder Thunderbird. |
| data | Deine Daten bleiben deine | Auf deinem eigenen Server, ohne Passwörter: Anmeldung per Link oder Passkey. Exportiere jederzeit alles und nimm es mit. |

`landing.sketch`: "Illustration of a Boardly dashboard with favourites, links, a note, a todo
list and a radio widget" / "Illustration eines Boardly-Dashboards mit Favoriten, Links, einer
Notiz, einer Todo-Liste und einem Radio-Widget".

### Sketch layout: a sub-grid for the bottom row

From `sm` up the sketch keeps the favourites panel at 4 of 12 columns spanning both rows, and
wraps the links panel and a new bottom row in the remaining 8 columns. The bottom row is its own
3-column grid (note, todos, media). Alternative: a 24-column outer grid with 8-column spans for
the bottom panels. It needs no extra wrapper, but makes every span harder to read and changes all
existing spans; the nested grid only adds one element.

On phones the grid stays 2×2: favourites, links, note, todos. The media panel gets
`max-sm:hidden`, as rows already do. The accessible name stays the same at every width, because
it describes the illustration, not the viewport.

### Note and todo panels

- The note panel keeps its yellow note colour but shows text bars of varying length, without
  checkboxes, so it no longer reads as a todo list.
- A new `TodoPanel` shows five rows: a round checkbox whose ring uses the priority colour
  (`--color-priority-high` for the first, `--color-accent` for the second, muted for the rest),
  a title bar, and a small date chip on some rows (the first tinted with the priority colour as
  overdue). The last row is done and faded. Only theme tokens are used.
- The animation delays continue the sequence (note 2, todos 3, media 4).

## Risks / Trade-offs

- [Three narrow panels at `sm` (640–768px) get cramped] → Panels already scale padding, bars and
  icons with `sm:`/`lg:` steps, and rows beyond the third are hidden below `sm`. Checked at 320,
  640, 768 and 1280px: the bottom panels fit, but the links panel cut off its third row of tiles
  at 640px, so that row is hidden below `md`.
- [Nine entries make the page longer] → Descriptions stay at 1 to 2 sentences; the grid is three
  rows on desktop.
- [Named third-party apps (Tasks.org, Thunderbird, Spotify) in texts] → They are names in text,
  not product marks in the sketch, which the spec forbids only for the sketch. The README already
  documents these clients.
