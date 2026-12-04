# Spec Delta

## MODIFIED Requirements

### Requirement: Dashboard address
A dashboard SHALL be shown at `/<user-slug>/<dashboard-slug>`. Both parts are matched ignoring case. The page shows the dashboard's title and its sections, or a translated placeholder that says the dashboard is empty when it has none. The owner can always see their dashboards. Anyone else can see a dashboard only if the owner's account isn't scheduled for deletion and the dashboard is public or, for a signed-in viewer, shared with them directly or through a group they belong to (see the `sharing` capability). In every other case (unknown user, unknown dashboard, a dashboard of another user that is neither public nor shared with the viewer, any dashboard of another user whose account is scheduled for deletion) the page shows the not-found page. Fixed routes of the app, such as `/login/verify`, always take precedence over this route.

The web app loads it with `GET /api/u/{userSlug}/{dashboardSlug}`. This works with or without a session and responds 404 `not_found` in exactly the cases above. The response contains the dashboard (`slug`, `title`), its column settings and layout, whether the viewer is the owner, the viewer's `access` (`owner`, `edit`, `read` or `public`, the highest that applies), the owner's slug, and the switcher entries (`slug`, `title`): all of the owner's dashboards for the owner, only the ones the viewer can see for everyone else. For the owner, the response also contains the dashboard's `id`, `isDefault` and `isPublic`. A viewer who can edit the dashboard also gets its `id`, which they need to save the layout. For anyone else, these fields are left out.

#### Scenario: Owner opens private dashboard
- **WHEN** Ann opens `/ann/work`, which isn't public and has no sections
- **THEN** she sees the title "Work" and the empty-dashboard placeholder

#### Scenario: Visitor opens public dashboard
- **WHEN** a signed-out visitor opens `/ann/home`, which is public and has sections
- **THEN** they see the title and the sections

#### Scenario: Visitor opens private dashboard
- **WHEN** Bob opens `/ann/work`, which isn't public and isn't shared with Bob
- **THEN** the not-found page is shown, the same as for `/ann/no-such-dashboard`

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann's account is scheduled for deletion and a signed-out visitor opens her public dashboard `/ann/home`
- **THEN** the not-found page is shown, while Ann herself still sees the dashboard

#### Scenario: Deletion cancelled
- **WHEN** Ann cancels her scheduled deletion and a signed-out visitor opens `/ann/home`
- **THEN** they see the dashboard again

#### Scenario: Case-insensitive address
- **WHEN** Ann opens `/Ann/Work`
- **THEN** the dashboard "Work" is shown

#### Scenario: Owner fields
- **WHEN** Ann requests `GET /api/u/ann/home` for her public default dashboard
- **THEN** the response contains its `id`, `isDefault` true and `isPublic` true

#### Scenario: Visitor fields
- **WHEN** a signed-out visitor requests `GET /api/u/ann/home`
- **THEN** the response contains no `id`, `isDefault` or `isPublic`

#### Scenario: Viewer opens a shared dashboard
- **WHEN** Ann shared her private dashboard `/ann/work` with Bob and Bob opens it
- **THEN** Bob sees the title and the sections

#### Scenario: Shared dashboard signed out
- **WHEN** a signed-out visitor opens `/ann/work`, which is shared with Bob but isn't public
- **THEN** the not-found page is shown

#### Scenario: Fields for a shared viewer
- **WHEN** Bob requests `GET /api/u/ann/work` for a dashboard shared with Bob at the level `read`
- **THEN** the response contains `access` `read` and no `id`, `isDefault` or `isPublic`

#### Scenario: Fields for an editor
- **WHEN** Bob requests `GET /api/u/ann/work` for a dashboard shared with Bob at the level `edit`
- **THEN** the response contains `access` `edit` and the dashboard's `id`, and no `isDefault` or `isPublic`
