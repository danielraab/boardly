# Proposal

## Why

Dashboards can be shared, but only to view. People who share a dashboard with family or a team want others to add their own widgets and rearrange it too. This is the fourth change of the sharing roadmap in the archived `add-sharing-groups-dashboards` design, brought forward because it is the one users will miss most. It has to work without letting anyone read another person's private data through a widget.

## What Changes

- Shares and invitations get the level `edit` besides `read`. The owner picks the level when inviting or sharing with a group and can change it on an existing share. Accepting an invitation with a higher level than an existing share raises the share.
- People with edit access can edit the layout tree of the dashboard: add sections and their own widgets, change sections, move and resize every widget, and delete their own widgets. Title, slug, columns, "Public", default, sharing and deleting the dashboard stay with its owner.
- Every content widget has an owner: whoever added it. Existing widgets belong to the dashboard's owner. A widget reads the data of its owner, and only its owner can change its settings or use its data (tick a task, open details). This also applies to the dashboard's owner.
- The dashboard's owner can delete any widget. Editors can't delete a section that contains someone else's widget.
- A widget of someone other than the dashboard's owner is never shown to public visitors, only to people with a share. Its "Show to other viewers" hint says so.
- People who can edit see a placeholder with the owner's name for widgets whose data isn't shown to them, so they can still move them. When a widget's owner loses edit access, the widget shows "This content isn't available" and the people who can edit see whose it was.
- A save based on an older layout version asks: "Save anyway", "Discard my changes" or "Keep editing". "Save anyway" saves again with an override, which skips the version check but never deletes widgets the saver hasn't seen and never brings back widgets deleted in the meantime. **BREAKING** for API clients of `PUT /api/dashboards/{id}/layout`: new widgets are sent without an ID, and an unknown widget ID is no longer turned into a new widget.
- When an account is deleted, its widgets on other people's dashboards are deleted with it. While it is only scheduled for deletion, they keep working.

## Capabilities

### New Capabilities

- `widget-ownership`: who owns a content widget, whose data it shows, who may change or use it, its visibility to editors, viewers and public visitors, placeholders, and widgets whose owner lost access.

### Modified Capabilities

- `sharing`: the level `edit`, changing a share's level, the level in the share dialog and on the "Shared with me" page, and who may edit a shared dashboard.
- `invitations`: invitations at the level `edit`, the wording of the email, and raising an existing share when accepting.
- `dashboard-editing`: the actions menu and edit mode for editors, the layout save API for editors with the merge rules, the override after a conflict, and what the widget and section dialogs allow for others' widgets.
- `dashboards`: the lookup tells each viewer their `access` and gives editors the dashboard's ID.
- `dashboard-layout`: per widget in the lookup, whether it is the viewer's, its owner and its state.
- `account-deletion`: widgets on others' dashboards are deleted with the account.
- `data-export`: widgets the user owns on others' dashboards are left out of the export, and a dashboard's export only contains the widgets its owner owns.

## Impact

- **Backend:** a migration rebuilds `dashboard_widgets` with `owner_id` (filled from the dashboard's owner) and `added_version`. Layout saving in `dashboards` becomes a merge with permission checks, `Lookup` resolves each widget as its owner, `shares` and `invitations` accept `edit`, and there is a new route to change a share's level.
- **API:** `PUT /api/dashboards/{id}/layout` accepts editors and `override`, and answers 403 `layout_forbidden` for changes the saver may not make. The lookup response gets `access`, and widgets get `mine`, `owner` and `state`. `PATCH /api/shares/dashboard/{id}/{shareId}` is new, and `level` accepts `edit`. All of it is documented in `boardly.yaml`.
- **Frontend:** widgets decide by `mine` instead of the dashboard-wide `isOwner`, the actions menu and edit mode for editors, placeholders, locked settings dialogs for others' widgets, the conflict dialog with "Save anyway", new widgets saved without an ID, the level picker in the share dialog, and translations in en and de.
- **Export and import:** the export format is unchanged and stays at its version. A dashboard's export only contains the sections and the widgets its owner owns, and widgets a user owns on other people's dashboards aren't exported, because they belong to someone else's dashboard. Import is unaffected: imported widgets belong to the importing user.
- **Connected apps:** Karakeep, Linkwarden and Memos are unaffected.
