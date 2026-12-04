# Spec Delta

## MODIFIED Requirements

### Requirement: Layout in the dashboard lookup
`GET /api/u/{userSlug}/{dashboardSlug}` SHALL include the dashboard's desktop and mobile column counts, its mobile breakpoint, its layout version and its sections as a tree. Each widget has its `id`, `kind`, `width` and, in their stored order, its `children` if it is a section. A section also has its `height`, `title` and `border`. A content widget also has `mine`, whether the viewer owns it, and `state`: `ok`, `hidden` for a placeholder or `unavailable` (see the `widget-ownership` capability). With `ok` it has its `config` and can have read-only `data` that the server resolves for its kind. A placeholder and an unavailable widget have neither. Viewers who can edit also get the widget's `owner` (`slug`, `name`) on widgets that aren't theirs. The same visibility rules as for the dashboard itself apply, so anyone but the owner gets the layout only of dashboards they can see. A widget kind can leave its widgets out of a visitor's response. The layout version and the positions of the remaining widgets don't change because of that.

#### Scenario: Visitor loads a public dashboard
- **WHEN** a visitor opens a public dashboard that has two top-level sections, the second with one child
- **THEN** the response contains both sections in order, with the child under the second one

#### Scenario: Empty dashboard
- **WHEN** a dashboard has no sections
- **THEN** the lookup returns an empty section list

#### Scenario: Data is not stored
- **WHEN** the owner saves a layout in which a content widget has a `data` value
- **THEN** the `data` value is ignored, and the stored widget only has its kind, width and config

#### Scenario: Viewer loads a shared dashboard
- **WHEN** Bob opens a dashboard Ann shared with Bob that has two top-level sections
- **THEN** the response contains both sections in order

#### Scenario: Own and others' widgets for an editor
- **WHEN** Bob, who can edit Ann's dashboard, loads it and it has one widget of Ann's and one of Bob's
- **THEN** Bob's widget has `mine` true, and Ann's has `mine` false and Ann's slug and name as `owner`

#### Scenario: No owner for read-only viewers
- **WHEN** Carol can only view the dashboard
- **THEN** no widget in Carol's response has an `owner`
