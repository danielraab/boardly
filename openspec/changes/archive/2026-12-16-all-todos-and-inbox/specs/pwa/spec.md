## MODIFIED Requirements

### Requirement: Save link page
`/share` SHALL require a signed-in user and show a switch between "Link" / "Link", "Note" / "Notiz" and "Todo" / "Todo" above the form. The switch never starts on "Todo". The switch starts on "Note" when a title or text was shared but no URL is found in the query parameters (see below), and on "Link" otherwise, so the "Add link" shortcut, which opens `/share` without parameters, starts on "Link". Switching keeps the values entered in all forms.

With "Link", the page SHALL show a "Save link" form with the title, the URL, tags and a folder choice, in the order of the link form (see "Link form" in the favourites spec) and with its hint about the description and preview image, prefilled from the query parameters:
- The URL is `url` if it is an absolute http or https URL. Otherwise it is the first http or https URL in `text`. Otherwise the field is empty.
- The title is `title` if present. Otherwise it is `text` without the URL taken from it, trimmed. It is cut to the link title limit.
- The folder is the user's default folder for new links (see "Default folder for new links" in the user-profile spec) if it is set and still exists, otherwise the root folder. Choosing another folder on the page SHALL apply only to that save and SHALL NOT change the default folder or be remembered.
Saving SHALL create a link in the chosen folder, with the same validation as the favourites page, and then show a confirmation with ways to open the favourites and to save another link.

With "Note", the page SHALL show the form described in "Save note from a share". With "Todo", it SHALL show the form described in "Save todo from a share".

"Cancel" SHALL return to `/`. All text SHALL be translated (English and German).

#### Scenario: URL in the url parameter
- **WHEN** a signed-in user opens `/share?title=Docs&url=https%3A%2F%2Fexample.org%2Fdocs`
- **THEN** the switch is on "Link", and the form shows the URL `https://example.org/docs` and the title "Docs"

#### Scenario: URL inside the text
- **WHEN** a signed-in user opens `/share?text=Read%20this%20https%3A%2F%2Fexample.org%2Fa`
- **THEN** the switch is on "Link", and the form shows the URL `https://example.org/a` and the title "Read this"

#### Scenario: Nothing shared
- **WHEN** a signed-in user opens `/share` without parameters
- **THEN** the switch is on "Link", the form is empty and the folder is the default folder, or the root

#### Scenario: Title before URL and hint
- **WHEN** a signed-in user opens `/share`
- **THEN** the title field comes before the URL field, and the page shows the hint that the description and preview image are loaded in the background

#### Scenario: Save
- **WHEN** the user picks the folder "Work", adds the tag "docs" and saves a link
- **THEN** "Work" contains the link with the tag "docs", and the page shows the confirmation

#### Scenario: Default folder preselected
- **WHEN** the user's default folder is "Inbox" and they open `/share` with a URL
- **THEN** "Inbox" is preselected

#### Scenario: Folder remembered
- **WHEN** the default folder is "Inbox", the user saves a link into "Work" and opens `/share` again
- **THEN** "Inbox" is preselected again: the folder last used on this page is no longer remembered

#### Scenario: No default folder
- **WHEN** the user has no default folder set and opens `/share` with a URL
- **THEN** the root folder is preselected

#### Scenario: Invalid URL
- **WHEN** the user tries to save with the URL `javascript:alert(1)`
- **THEN** nothing is saved and the form shows the translated validation message

#### Scenario: Switch keeps values
- **WHEN** the user opens `/share` with a URL, edits the link title, switches to "Note" and back to "Link"
- **THEN** the edited link title is still there

#### Scenario: Signed-out visitor
- **WHEN** a signed-out visitor opens `/share?url=https%3A%2F%2Fexample.org`
- **THEN** the browser shows `/login`, and after signing in on the login page the visitor is back on `/share?url=https%3A%2F%2Fexample.org`

#### Scenario: Switch to Todo
- **WHEN** a signed-in user opens `/share?title=Docs&url=https%3A%2F%2Fexample.org%2Fdocs`
- **THEN** the switch offers "Link", "Note" and "Todo", and starts on "Link"

## ADDED Requirements

### Requirement: Save todo from a share
With "Todo" on the share page, the page SHALL show a "Save todo" / "Todo speichern" form with a title, a multi-line description, a project choice, a due date and a priority (default `normal`), prefilled from the query parameters like "Save note from a share": the title from `title`, or else the first line of `text`, cut to the todo title limit, and the description from the rest of `text` and the URL. The project is the inbox if one is set, and otherwise empty.

#### Scenario: Prefilled from the share
- **WHEN** the user opens `/share?title=Docs&url=https%3A%2F%2Fexample.org%2Fdocs` and switches to "Todo"
- **THEN** the title is "Docs", the description is `https://example.org/docs`, and the priority is "Normal"

#### Scenario: Title from the text
- **WHEN** the user opens `/share?text=Call%20plumber%0Aabout%20the%20sink` and switches to "Todo"
- **THEN** the title is "Call plumber" and the description is "about the sink"

#### Scenario: Inbox preselected
- **WHEN** "Errands" is the user's inbox and they switch to "Todo"
- **THEN** "Errands" is preselected

### Requirement: Saving a todo from a share
Saving the share page's todo form SHALL create the todo at the end of the chosen project's todos without a section, with the description as plain text (see "Content from plain text" in the note-document spec), or none when it is empty, and show a confirmation with ways to open the todo and to save something else. Saving is disabled without a project or with an empty title. A failed save shows a translated error and keeps the form.

#### Scenario: Save a todo
- **WHEN** the user saves "Docs" due tomorrow with priority "High" in "Errands"
- **THEN** "Errands" ends with the todo "Docs", due tomorrow, `high`, with a paragraph holding the URL as its description, and the page shows the confirmation with a way to open it at `/todos/<id of Errands>?todo=<id of Docs>`

### Requirement: Project choice for a shared todo
The project choice of the share page's todo form SHALL offer the user's projects and the shared projects they can edit, as trees. Choosing a project applies only to that save and doesn't change the inbox. A user without projects they can add to sees a hint with a link to `/todos` in place of the form.

#### Scenario: No inbox
- **WHEN** the user has no inbox and switches to "Todo"
- **THEN** no project is chosen and "Save" is disabled until they pick one

#### Scenario: No projects
- **WHEN** a user without projects switches to "Todo"
- **THEN** the page says that a project is needed and links to `/todos`
