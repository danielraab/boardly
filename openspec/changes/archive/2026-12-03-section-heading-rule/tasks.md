## 1. Line under the heading

- [x] 1.1 In `SectionFrame`, give the heading row `border-b border-line pb-2` when the section has a title and is not collapsed (edit mode included)
- [x] 1.2 Test in `DashboardLayout.test.tsx`: an expanded titled section's heading row has the line; an untitled section in edit mode and a collapsed section don't (a `data-section-heading` attribute marks the row; a `section-` test id would be picked up as a child section by other tests)

## 2. Check

- [x] 2.1 Run the frontend checks and tests (`cd frontend && pnpm check && pnpm exec tsc --noEmit && pnpm test`)
