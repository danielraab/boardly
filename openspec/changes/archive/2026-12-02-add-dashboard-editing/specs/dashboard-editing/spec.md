# Spec Delta

## ADDED Requirements

### Requirement: Layout merge
A layout save SHALL keep the stored settings and owner of every widget that isn't the saver's, and take only its width and position from the request. A new widget belongs to the saver. A widget ID the dashboard doesn't have is dropped for a content widget and saved as a new section for a section. Changing the kind of someone else's widget is rejected with 400 `invalid_layout`.

#### Scenario: Settings of someone else's widget
- **WHEN** Bob saves a layout in which Ann's note widget has another note ID and width 3
- **THEN** the widget keeps Ann's stored settings and gets width 3

#### Scenario: Widget deleted in the meantime
- **WHEN** Ann deleted her widget while Bob's draft still contains it, and Bob saves with `override`
- **THEN** the widget stays deleted

### Requirement: Deleting in a layout save
A saved tree that leaves out a widget SHALL delete it when the saver owns the widget or the dashboard. When the saver may not delete it and it was in the layout version the draft was based on, the save is rejected with 403 `layout_forbidden` and nothing changes. A section left out of the tree is deleted, and each content widget in it follows the same rules.

#### Scenario: Editor leaves out someone else's widget
- **WHEN** Bob saves a tree without Ann's widget, based on the current version
- **THEN** the server responds 403 with `layout_forbidden` and the layout is unchanged

#### Scenario: Owner deletes an editor's widget
- **WHEN** Ann saves a tree without Bob's widget, based on the current version
- **THEN** the widget is deleted

### Requirement: Widgets the saver hasn't seen
A save SHALL never delete a widget that was added after the layout version the draft was based on, also with `override` and also for the dashboard's owner. Such a widget is kept: at the end of its stored section when that section is in the saved tree, otherwise at the end of the first top-level section, otherwise in a new untitled top-level section. The response contains the merged layout.

#### Scenario: Added while overriding
- **WHEN** Bob added a widget while Ann was editing, and Ann saves with `override`
- **THEN** Bob's widget is kept and the response contains it

#### Scenario: Its section was deleted
- **WHEN** Bob added a widget to the section "Tools" while Ann's draft deletes "Tools", and Ann saves with `override`
- **THEN** Bob's widget is at the end of the first top-level section

## MODIFIED Requirements

### Requirement: Dashboard actions menu for owners
When the viewer owns the dashboard, the dashboard page SHALL show an icon-only button with three dots next to the dashboard title, with the accessible name "Dashboard actions" / "Dashboard-Aktionen". Clicking it opens a menu with "Edit layout" / "Layout bearbeiten", "Share" / "Teilen" and "Settings" / "Einstellungen". "Edit layout" enters edit mode. "Share" opens the share dialog for this dashboard (see the `sharing` capability). "Settings" opens the dashboard dialog for this dashboard. This applies at `/<user-slug>/<dashboard-slug>` and at `/` when it shows the default dashboard. A viewer who can edit the dashboard through a share sees the same button, and its menu only has "Edit layout". Other visitors don't see the button. The button is not shown in edit mode.

#### Scenario: Owner
- **WHEN** Ann opens her dashboard `/ann/home`
- **THEN** a "Dashboard actions" button is shown next to the title, and no "Edit" button

#### Scenario: Open the menu
- **WHEN** Ann clicks "Dashboard actions" on `/ann/home`
- **THEN** a menu with "Edit layout", "Share" and "Settings" opens

#### Scenario: Visitor
- **WHEN** a visitor opens Ann's public dashboard `/ann/home`
- **THEN** no "Dashboard actions" button is shown

#### Scenario: Viewer of a shared dashboard
- **WHEN** Bob opens `/ann/work`, which Ann shared with Bob at the level `read`
- **THEN** no "Dashboard actions" button is shown

#### Scenario: Editor of a shared dashboard
- **WHEN** Bob opens `/ann/work`, which Ann shared with Bob at the level `edit`, and clicks "Dashboard actions"
- **THEN** the menu has only "Edit layout"

### Requirement: Edit mode in the URL
Edit mode SHALL be reflected in the URL by the search parameter `edit`. "Edit layout" adds it, and leaving edit mode removes it. Opening a dashboard URL with `edit` puts the owner, or a viewer who can edit the dashboard, in edit mode. For anyone else, the parameter is ignored and the dashboard shows in view mode.

#### Scenario: Enter edit mode
- **WHEN** Ann opens "Dashboard actions" on `/ann/home` and picks "Edit layout"
- **THEN** the URL is `/ann/home?edit=true` and the editing controls are shown

#### Scenario: Reload in edit mode
- **WHEN** Ann reloads `/ann/home?edit=true`
- **THEN** the page opens in edit mode with the saved layout

#### Scenario: Visitor with the parameter
- **WHEN** a visitor opens `/ann/home?edit=true` of a public dashboard
- **THEN** the dashboard shows in view mode without any editing controls

#### Scenario: Editor with the parameter
- **WHEN** Bob, who can edit `/ann/work`, opens `/ann/work?edit=true`
- **THEN** the page opens in edit mode

### Requirement: Delete sections
The section dialog SHALL offer a delete action. Deleting asks for confirmation, naming the section by its title (or as an untitled section) and saying that everything inside it is deleted too. Confirming removes the section and its contents from the draft. For someone other than the dashboard's owner, the delete action is not available for a section that contains, at any depth, a widget of someone else, and the dialog says why: "This section contains widgets of other people." / "Dieser Abschnitt enthält Widgets anderer Personen."

#### Scenario: Delete with contents
- **WHEN** Ann deletes the section "Work", which contains two sections, and confirms
- **THEN** "Work" and both of its child sections are gone from the draft

#### Scenario: Delete cancelled
- **WHEN** Ann chooses delete and then cancels the confirmation
- **THEN** the section and its contents stay

#### Scenario: Editor and a section with others' widgets
- **WHEN** Bob, who can edit Ann's dashboard, opens the dialog of a section that contains one of Ann's widgets
- **THEN** the delete action is not available and the dialog says the section contains widgets of other people

#### Scenario: Owner deletes a section with an editor's widget
- **WHEN** Ann deletes a section that contains Bob's widget and confirms
- **THEN** the section and Bob's widget are gone from the draft

### Requirement: Layout save API
`PUT /api/dashboards/{id}/layout` SHALL replace the layout of a dashboard that the signed-in user owns or can edit with the submitted section tree, the layout version it was based on and an optional `override` (default `false`). Widgets new in the draft are sent with an empty `id`. The server merges the tree with the stored layout as the "Layout merge" requirement describes. A valid request responds 200 with the stored layout and the new layout version. The ID of a dashboard the user can neither own nor edit gets 404 `not_found`, a change the user may not make gets 403 `layout_forbidden` with nothing changed, a request without a session gets 401, and an invalid tree gets 400 `invalid_layout` with nothing changed.

#### Scenario: Save
- **WHEN** Ann sends a valid tree with the current layout version for her dashboard
- **THEN** the server responds 200 with the stored tree and a higher layout version

#### Scenario: Foreign dashboard
- **WHEN** Ann sends a layout for Bob's dashboard ID
- **THEN** the server responds 404 with `not_found` and Bob's layout is unchanged

#### Scenario: Editor saves
- **WHEN** Bob, who can edit Ann's dashboard, sends a valid tree with a new widget with an empty `id`
- **THEN** the server responds 200 and the new widget belongs to Bob

#### Scenario: Viewer can't save
- **WHEN** Bob can only view Ann's dashboard and sends a layout for it
- **THEN** the server responds 404 with `not_found` and the layout is unchanged

### Requirement: Conflicting saves
A save based on a layout version that is no longer current SHALL be rejected with 409 and `layout_conflict`, and the stored layout stays unchanged. The page then keeps edit mode and the draft, and asks: "This dashboard was changed while you were editing. Save your version anyway?" / "Dieses Dashboard wurde geändert, während du es bearbeitet hast. Deine Version trotzdem speichern?" with "Save anyway" / "Trotzdem speichern", "Discard my changes" / "Meine Änderungen verwerfen" and "Keep editing" / "Weiter bearbeiten". "Save anyway" sends the same draft and base version again with `override` set, which skips the version check. On success, the page leaves edit mode and shows the merged layout. "Discard my changes" drops the draft and loads the current layout. "Keep editing" closes the question and keeps the draft. Changes to the dashboard's title, slug, flags or column settings don't change the layout version.

#### Scenario: Two tabs
- **WHEN** Ann saves a layout in one tab and then saves a different draft in a second tab that was opened before
- **THEN** the second save gets 409, and the second tab asks whether to save anyway

#### Scenario: Save anyway
- **WHEN** the second tab got the conflict and Ann chooses "Save anyway"
- **THEN** the draft is saved without a conflict and the page shows the merged layout

#### Scenario: Discard after a conflict
- **WHEN** Ann chooses "Discard my changes" after a conflict
- **THEN** edit mode ends and the current layout is shown

#### Scenario: Rename doesn't conflict
- **WHEN** Ann renames the dashboard on `/dashboards` while editing its layout in another tab, and then saves the layout
- **THEN** the layout is saved

### Requirement: Edit and delete widgets
A content widget's edit button SHALL open its kind's settings dialog with the widget's current values, including its width. For a widget of someone else (see the `widget-ownership` capability), the dialog only offers the width and says "This widget belongs to <name>. Only they can change its settings." / "Dieses Widget gehört <name>. Nur diese Person kann seine Einstellungen ändern.", with the owner's name or slug. The width is chosen from "Full width" / "Volle Breite" and the column counts up to the dashboard's desktop column count, and a stored width of 12 is shown as "Full width". The dialog SHALL NOT offer a height. Confirming applies the changes to the draft, and cancelling leaves it unchanged. The dialog offers a delete action for the user's own widgets, and for every widget when the user owns the dashboard. Deleting asks for confirmation and then removes the widget from the draft.

#### Scenario: Edit a widget
- **WHEN** Ann opens the edit dialog of a content widget, changes its width to 2 columns and confirms
- **THEN** the widget is 2 columns wide in the draft

#### Scenario: Delete a widget
- **WHEN** Ann chooses delete in a widget's dialog and confirms
- **THEN** the widget is gone from the draft

#### Scenario: No height choice
- **WHEN** Ann opens the edit dialog of a content widget of any kind
- **THEN** the dialog offers the width but no height

#### Scenario: Someone else's widget
- **WHEN** Bob, who can edit Ann's dashboard, opens the edit dialog of Ann's widget
- **THEN** the dialog offers only the width, says that the widget belongs to Ann, and has no delete action

#### Scenario: Owner deletes an editor's widget
- **WHEN** Ann opens the edit dialog of Bob's widget on her dashboard
- **THEN** the dialog offers the width and the delete action, and no other settings
