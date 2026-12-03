## MODIFIED Requirements

### Requirement: Section rendering
A section SHALL render its title as a heading when it has one, and a visible border only when its border flag is on. While a titled section is expanded, a thin line SHALL be drawn under its heading across the section's full width, in edit mode as well; a collapsed section and a section without a title SHALL draw no such line. With a fixed height of N rows, a section is N row units tall. One row unit is `4rem`, and the gaps between rows are included. Content that is taller than a fixed height scrolls vertically inside the section, and the section is the only part of its content that scrolls vertically. A content widget that is the section's only child fills the height that is left below the heading of a fixed-height section. With several children, each child keeps its natural height.

#### Scenario: Borderless section
- **WHEN** a section has the border turned off and the dashboard is not in edit mode
- **THEN** no border is drawn around it

#### Scenario: Line under the heading
- **WHEN** the borderless section "News" with a width of 6 columns is expanded
- **THEN** a thin line is drawn under the heading "News", 6 columns wide

#### Scenario: No line without a title or while collapsed
- **WHEN** a section has no title, or the section "News" is collapsed
- **THEN** no line is drawn under its heading

#### Scenario: Fixed height with overflow
- **WHEN** a section has a height of 3 rows and its content is taller than that
- **THEN** the section is 3 rows tall and shows a vertical scrollbar

#### Scenario: Only child fills the section
- **WHEN** a section with a height of 6 rows has one content widget as its only child, and the widget's content is shorter than the section
- **THEN** the widget is as tall as the section's area below its heading

#### Scenario: Several children overflow
- **WHEN** a section with a height of 4 rows has two content widgets that together need more than 4 rows
- **THEN** each widget has its natural height, the section stays 4 rows tall, and the section shows a vertical scrollbar

#### Scenario: Only child is a section
- **WHEN** a section with a height of 6 rows has one section as its only child
- **THEN** the inner section keeps its own height
