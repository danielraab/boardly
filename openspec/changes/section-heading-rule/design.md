## Context

`SectionFrame` in `frontend/src/features/dashboards/layout/SectionGrid.tsx` renders a section as a flex column (`gap-3`): a heading row (drag handle, collapse toggle, title, edit button) and the grid of its children. A bordered section has a box; a borderless one has none outside edit mode, so its extent is invisible.

## Goals / Non-Goals

**Goals:**
- Show where a section's content starts and how wide the section is, for bordered and borderless sections.

**Non-Goals:**
- No new section setting; the line is not configurable.
- No change to untitled sections or to the section box.

## Decisions

### A bottom border on the heading row

The heading row gets `border-b border-line pb-2` when the section has a title and is not collapsed. The row already spans the section's full width (the section is a flex column), so the line shows the section's width without extra markup. `border-line` is the colour of section borders, so the line reads as part of the same system in light and dark mode, and a borderless section gets exactly one hint of its edge instead of a full frame.

Alternatives: an accent-coloured short underline under the title only (rejected: it shows nothing about the section's width, which is the point), or a left rule along the content (rejected: competes with nested sections and widget edges).

### No line while collapsed

A collapsed section shows only its heading; a line under nothing reads as a stray divider, and inside a bordered box it would sit against the bottom edge.

## Risks / Trade-offs

- [Nested titled sections each draw a line] → The lines sit at different widths and depths, which is what shows the nesting; one line colour keeps it quiet.
- [Slightly taller heading] → `pb-2` adds 8px plus the line; acceptable for the clarity it buys.
