## Why

On a dashboard it is hard to see which widgets belong to which section, above all when a section has no border: the title floats above the content, and nothing shows where the section starts or how wide it is.

## What Changes

- A titled section draws a thin line under its heading, across the section's full width, while it is expanded. The line marks where the section's content starts and how far the section reaches.
- A collapsed section and a section without a title draw no line.
- Edit mode draws the line for titled sections as well, so the layout looks the same while editing.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `dashboard-layout`: "Section rendering" gains the line under the heading.

## Impact

- Frontend only: `frontend/src/features/dashboards/layout/SectionGrid.tsx` (`SectionFrame`) and its tests.
- No API, route or schema change; the OpenAPI documents are unaffected.
- No user data changes; export and import are unaffected.
