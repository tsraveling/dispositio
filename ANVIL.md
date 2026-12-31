## BACKLOG

- Selecting blocks with shift V and then moving them deleting them the same way as normal
    * [ ] Plus individual selection by just tapping v
- Add vim style numbered movement, e.g. 10k to jump 10 up.

## FIXES

- The "current week" logic, e.g. if an item needs to extend into a week, or the next item moves up into a week, is a bit unpredictable.
- `splitCompletionDate` strips any trailing `[dd.dd.dd]` from a completed task title, so a hand-written `- [x] ship by [12.25.26]` loses that text and records Dec 25 2026 as its completion date. That date then feeds `velocity()` and the weekly pace counters. A guard rejecting future-dated stamps would cover it. No `testdata/completions.md` case for a completed task with a bracketed non-stamp.
- `composePlannerView` windows the planner by logical lines, but `View()` renders the column through a lipgloss `Width(cfg.ww/2)` that wraps any row wider than the panel. A 100x20 terminal in velocity mode with ~45-char titles windows to exactly 20 lines and renders 25, so the pinned `Projected Completion Date` footer and its rule fall below the viewport. The cursor-centering offset is counted the same way. `getBody` already solves this by expanding wrapped lines before it windows (`detail.go:876`); the planner does not.
- `(*project).tasksCompletedInWeek` in `weeks.go` has no caller outside tests. `milestoneStatusLine` uses the `*milestone` method of the same name.
- `actualWeeks` counts whole elapsed 7-day spans while `weeksInto` counts the week you are in, so every Monday they disagree by one. A milestone starting Mon Jan 5 reads "Week 6/3" directly above "Actual: 5w" all of Mon Feb 9, and the planner draws one row short, putting the current-week highlight on the next milestone. Aligning them breaks about ten existing assertions in `project_test.go`, so it is a decision about week semantics, not a patch. `projectedEnd` sidesteps it with `weeksInto`.
- `threeColumn` drops to its 4-space join whenever the centre cell cannot be centred, even when all three cells would fit side by side, and the join is then wider than the width asked for and wraps. At width 39 with cells of 14, 7 and 16 columns (39 exactly) the status line under the progress bar wraps onto two lines.
- In velocity mode `itemStartDate` clamps a finished milestone back to its own finish week, which makes it non-monotonic: with finish dates walked out of order using `-`/`_`, item 1 can start after item 2. The planner still draws them in list order from the layout spans, so the rows and the detail pane disagree and the pane reports "Duration: <1w" for a milestone drawn across many rows.
- The detail help modal renders 33 lines and `modalView` crops the composite to the terminal height without a word, so on 24 rows it loses its border, its title and its `any key to close` hint. Needs scrolling or two columns; the planner help is at 22 and has a test holding it inside 24.

## IMPROVEMENTS

- Add the number of subtasks and icon for description on the right end of the items rows
- If I hit 'a' and cancel, return cursor to previous location
- When adding subtasks, enter to next one
- Movement shortcuts e.g. G, gg etc.
- Give detail description a max width that looks good
- `i` should start editing the item but with the cursor at the beginning

## NEXT


## CURRENT


## DOING


## DONE

- Add sub-subtasks; accordion view. Goal is to get entire project management moved in here.
- Make the visual distinction better when switching between panels, e.g. dim the left items when moving and add some arrows to show that the cursor item is open
- q to exit instead of esc
    * [ ] With confirm if we are in a subview
- Give left side column a max width that works well
- Add a due date to detail view to make it clear when this item is expected to be done by
- Remove item / subtask length constraints
