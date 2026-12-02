# Design

## Context

A dashboard's layout is stored in `dashboard_widgets` and saved as a whole by `PUT /api/dashboards/{id}/layout`: `SaveLayout` checks `layout_version`, deletes every widget of the dashboard and inserts the submitted tree. An ID that isn't one of the dashboard's becomes a new UUID. The frontend gives new widgets a random UUID right away (`LayoutEditor`), so a new widget and one deleted in the meantime look the same to the server.

`Lookup` resolves every widget with `Viewer{OwnerID: dashboard owner, IsOwner}`, and the frontend uses the dashboard-wide `isOwner` for three different things: may edit the layout, whose data a widget loads in edit mode, and may use the data (tick tasks, open details). Since `add-sharing-groups-dashboards`, the `shares` and `invitations` tables already allow the level `edit`. Only the API rejects it.

## Goals / Non-Goals

**Goals:**
- Split "may edit the layout", "whose data" and "may use the data" so each widget answers them for itself.
- Make the layout save a merge that can't be used to read, change or delete what the saver may not.
- Keep the override after a conflict safe without per-user drafts on the server.

**Non-Goals:**
- Live collaboration or a diff of what changed in the meantime.
- Editing the dashboard's settings (title, slug, columns, flags) or its shares as an editor.
- Sharing notes, categories or favourite folders (the other roadmap changes).

## Decisions

### Owner per content widget, sections belong to the dashboard's owner

`dashboard_widgets.owner_id` is set for every row. A content widget gets its creator, and a section always gets the dashboard's owner. Sections hold no data, so their owner never decides anything, and giving them the dashboard's owner means that deleting an editor's account can't cascade into a section with other people's widgets in it. The column is `NOT NULL REFERENCES users ON DELETE CASCADE`, so the account deletion removes an editor's widgets without any extra step.

SQLite can't add a `NOT NULL` column with a foreign key by `ALTER TABLE`, so the migration rebuilds the table as `0008` did, filling `owner_id` from `dashboards.user_id` and `added_version` with `0`. An index on `owner_id` keeps the cascade cheap.

Alternative: a nullable column meaning "the dashboard's owner" when empty. Rejected because every query would need the fallback, and forgetting it fails open.

### Resolve each widget as its owner

`Viewer` becomes `{OwnerID, IsOwner, ViewerID}` per widget: `OwnerID` is the widget's owner, and `IsOwner` is "the viewer owns this widget". The kinds don't change: they already read `viewer.OwnerID`, decide with `viewer.IsOwner`, and redact with `VisitorConfig`. On top of the kind's own rule, the lookup applies, per content widget:

```
 widget owner          viewer                         result
 ───────────────────────────────────────────────────────────────────────────
 has no edit access*   anyone with edit access        state "unavailable", owner shown
                       anyone else with access        state "unavailable"
 other than the        public visitor (no share)      left out
 dashboard's owner
 anyone                the widget's owner             resolved as today for the owner
 anyone                kind hides it, viewer can edit  state "hidden" placeholder: id, kind, width, owner
 anyone                kind hides it, viewer can't     left out
 anyone                kind shows it                  data and visitor config, mine=false
```

\* The dashboard's owner always has access. Anyone else needs an `edit` share, directly or through a group. An account scheduled for deletion keeps its access.

Placeholders carry no config and no data. Whether a viewer "can edit" and which widget owners still have edit access is computed once per lookup: one query for the viewer, one for the set of owners in the tree.

Alternative: resolving all widgets as the dashboard's owner and storing a copy of the editor's data. Rejected, because it would copy private data into someone else's dashboard.

### The layout save is a merge

Who may save: the dashboard's owner and anyone with edit access. Anyone else gets 404, as today. The request gets `override` (default `false`). New widgets are sent with an empty `id`. The frontend keeps its local UUIDs for dragging and clears the IDs of widgets that weren't in the layout it started from just before sending.

Matching the submitted tree against the stored one by ID:

```
 submitted widget                   rule
 ───────────────────────────────────────────────────────────────────────────
 empty id, content                  new: owner = saver, added_version = new version,
                                    config normalized for the saver
 empty id, section                  new section, owner = dashboard's owner
 stored, content, saver's own       config from the request, normalized for the saver
 stored, content, someone else's    kind must match; config, owner and added_version
                                    from storage; width and position from the request
 stored, section                    title, border, height, width, position from the request
 unknown id, content                dropped (deleted in the meantime, or never existed)
 unknown id, section                kept as a new section with its children

 stored widget missing from the tree
 ───────────────────────────────────────────────────────────────────────────
 saver may delete it                deleted
 saver may not, added_version       kept: appended to its stored parent if that is in the
   > base version (unseen)          tree, else to the first top-level section, else to a
                                    new untitled top-level section
 saver may not, seen                403 layout_forbidden, nothing saved
```

"May delete" means: the saver owns the widget, or the saver owns the dashboard. A section counts as deleted when it is missing from the tree. Its content widgets then follow the rules above, which makes "editors can't delete a section holding others' widgets" fall out of the widget rules.

`override: true` only skips the version check. The base version is still sent and still decides what counts as unseen. For the dashboard's owner, an unseen widget is kept too, even though they could delete it: an override never deletes what the saver never saw. The response is the merged layout, resolved for the saver, so the editor shows what was kept.

`added_version` exists only to tell unseen from seen. Alternative: the client sends the IDs it started from. Rejected because the server would have to trust that list, and the version is already the base of the conflict check.

### Access in the lookup and the frontend

The lookup response gets `access` (`owner`, `edit`, `read` or `public`), and `id` for `owner` and `edit`. Each content widget gets `mine` and `state` (`ok`, `hidden`, `unavailable`). People who can edit also get `owner` (`slug`, `name`) on widgets that aren't theirs. `isOwner` stays for compatibility and still means the dashboard's owner.

In the frontend, every widget replaces `useCurrentDashboard()?.isOwner` with the widget's `mine`, both for loading the owner's data in edit mode and for interactions. The settings dialog of someone else's widget shows only the width, a note whose widget it is, and delete when the viewer owns the dashboard. The actions menu for editors has only "Edit layout".

### Level `edit` in shares and invitations

`POST /api/shares/dashboard/{id}` and the invitation routes accept `edit`. `PATCH /api/shares/dashboard/{id}/{shareId}` with `level` changes an existing share. Accepting an invitation raises an existing lower share and never lowers one. The invitation email says "edit" instead of "view" for `edit`. Lowering a share to `read` immediately turns the editor's widgets into "unavailable", which is the same path as removing the share.

### Export

The export query adds `owner_id = user_id` for widgets, and sections are always the owner's, so a user's export has their dashboards with their own widgets only. Widgets the user owns on others' dashboards are left out. The document shape doesn't change, so the format version stays.

## Risks / Trade-offs

- [The dashboard's owner deletes an editor's widget after an override without having seen a later change to it] → Changes to someone else's widget config are always taken from storage, so the only thing an override can overwrite is position and width.
- [A section deleted by an editor in a draft, with an unseen widget of someone else added to it in the meantime] → The widget is kept and moved to the first top-level section. It doesn't disappear, but it may end up somewhere unexpected.
- [Editors can make a dashboard look different without the owner noticing] → Accepted. The owner can remove any widget and change the share to read.
- [A group with edit access gives it to every member the admins add later] → The share dialog already shows the group hint, and it applies to edit too.
- [An account scheduled for deletion keeps showing its widgets on others' dashboards while its own dashboards are hidden] → Intended: nothing is lost during the grace period. The widgets go when the account is deleted.
- [API clients that send new widgets with a made-up ID lose them] → Only the Boardly frontend saves layouts. The behaviour is documented in `boardly.yaml`.

## Migration Plan

`0032_widget_owner.sql` rebuilds `dashboard_widgets` with `owner_id` from `dashboards.user_id` and `added_version = 0`, keeping IDs, parents and positions. Nothing visible changes until someone gets an `edit` share. Frontend and backend ship together in one binary, so the new save format and the new response fields arrive at the same time. The previous binary reads the rebuilt table, but its layout saves fail on the `NOT NULL` `owner_id`, so rolling back means restoring the backup taken before the upgrade and then deploying the previous version.
