package cmd

import (
	"fmt"
	"testing"

	"github.com/ryanlewis/yat/internal/item"
)

// outputItems is a project whose load order, id order and priority order all
// differ, with ids, types and titles of different lengths, so a missing sort,
// column or blank line changes some command's text.
func outputItems() []*item.Item {
	return []*item.Item{
		{ID: "TK-10", Title: "Fix login", Type: "Bug", Priority: item.PriorityLow, Status: item.StatusInProgress,
			Points: 2, Phase: "alpha", FilePath: "spec/tk-10.md"},
		{ID: "TK-2", Title: "Write the parser", Type: "Task", Priority: item.PriorityHigh, Status: item.StatusInProgress,
			Points: 3, Phase: "beta", Dependencies: []string{"TK-1"}, FilePath: "spec/tk-2.md",
			Extra: map[string]interface{}{"owner": "sam", "epic": "io"}, Body: "Parse each file.\n"},
		{ID: "TK-3", Title: "Set up CI", Type: "Task", Priority: item.PriorityHigh, Status: item.StatusDone,
			Points: 1, Phase: "alpha"},
		{ID: "TK-1", Title: "Pick a format", Type: "Spike", Priority: item.PriorityHigh, Status: item.StatusDone,
			Points: 2, Phase: "alpha"},
		{ID: "DOC-1", Title: "Docs", Type: "Task", Status: item.StatusTodo, Points: 1, FilePath: "spec/doc-1.md",
			Body: "Write them.\n"},
		{ID: "TK-4", Title: "Load files", Type: "Story", Priority: item.PriorityCritical, Status: item.StatusTodo,
			Points: 5, Phase: "beta", Dependencies: []string{"TK-1"}, FilePath: "spec/tk-4.md"},
		{ID: "TK-5", Title: "Ship", Type: "Task", Priority: item.PriorityMedium, Status: item.StatusTodo,
			Phase: "beta", Dependencies: []string{"TK-4"}},
		{ID: "TK-11", Title: "Draw the graph", Type: "Story", Priority: item.PriorityMedium, Status: item.StatusTodo,
			Points: 8, Phase: "beta", Dependencies: []string{"TK-2", "TK-4"}},
	}
}

// tenAndOne has ten done items in one phase and a ready one in another, so the
// phase counts differ in width.
func tenAndOne() []*item.Item {
	items := make([]*item.Item, 0, 11)
	for i := range 10 {
		items = append(items, &item.Item{ID: fmt.Sprintf("A-%d", i), Type: "Task", Status: item.StatusDone, Phase: "alpha"})
	}

	return append(items, &item.Item{ID: "B-1", Type: "Task", Status: item.StatusTodo, Phase: "beta", Points: 4})
}

// TestTextOutput compares each command's whole output, so a dropped line, a
// missing blank line, a wrong order or a misaligned column fails.
func TestTextOutput(t *testing.T) {
	tests := []struct {
		name  string
		cmd   runner
		items []*item.Item
		dir   string
		json  bool
		want  string
	}{
		{name: "status", cmd: &StatusCmd{}, items: outputItems(), want: `8 items: 1 spike, 4 tasks, 2 stories, 1 bug
Total points: 22

  done:     2  (3 pts)
  active:   2  (5 pts)
  initial:  4  (14 pts)

Phases:
  alpha:  3  (5 pts) *
  beta:   4  (16 pts)

Ready now: DOC-1, TK-4
Deepest layer: 2 (TK-11, TK-5)
`},
		{name: "status with one phase and one ready item", cmd: &StatusCmd{}, items: tenAndOne()[10:], want: `1 item: 1 task
Total points: 4

  done:     0  (0 pts)
  active:   0  (0 pts)
  initial:  1  (4 pts)

Phases:
  beta:  1  (4 pts) *

Ready now: B-1
Deepest layer: 0 (B-1)
`},
		{name: "status with phase counts of different widths", cmd: &StatusCmd{}, items: tenAndOne(), want: `11 items: 11 tasks
Total points: 4

  done:     10  (0 pts)
  active:   0   (0 pts)
  initial:  1   (4 pts)

Phases:
  alpha:  10  (0 pts)
  beta:   1   (4 pts) *

Ready now: B-1
Deepest layer: 0 (A-0, A-1, A-2, A-3, A-4, A-5, A-6, A-7, A-8, A-9, B-1)
`},
		{name: "show", cmd: &ShowCmd{ID: "TK-2"}, items: outputItems(), want: `TK-2: Write the parser
Priority: High  |  Type: Task  |  Points: 3  |  Phase: beta  |  in-progress
epic: io  |  owner: sam
Dependencies: TK-1
File: spec/tk-2.md

Parse each file.
`},
		{name: "show with no dependencies, extra fields or body", cmd: &ShowCmd{ID: "TK-10"}, items: outputItems(),
			want: `TK-10: Fix login
Priority: Low  |  Type: Bug  |  Points: 2  |  Phase: alpha  |  in-progress
File: spec/tk-10.md
`},
		{name: "next", cmd: &NextCmd{}, items: outputItems(), want: `DOC-1: Docs
Priority:   |  Type: Task  |  Points: 1  |  Phase: ` + `
File: spec/doc-1.md

Write them.
`},
		{name: "next with no body", cmd: &NextCmd{}, items: outputItems()[3:6], want: `TK-4: Load files
Priority: Critical  |  Type: Story  |  Points: 5  |  Phase: beta
File: spec/tk-4.md
`},
		{name: "ready", cmd: &ReadyCmd{}, items: outputItems(), want: `READY
  DOC-1            Task   Docs
  TK-4   Critical  Story  Load files
`},
		{name: "list", cmd: &ListCmd{}, items: outputItems(), want: `ACTIVE
  TK-2   High  Task  Write the parser
  TK-10  Low   Bug   Fix login

READY
  TK-4   Critical  Story  Load files
  DOC-1            Task   Docs

BLOCKED
  TK-11  Medium  Story  Draw the graph  waiting on: TK-2, TK-4
  TK-5   Medium  Task   Ship            waiting on: TK-4

DONE
  TK-1  High  Spike  Pick a format
  TK-3  High  Task   Set up CI
`},
		{name: "list --json with no matches", cmd: &ListCmd{Phase: "99"}, items: outputItems(), json: true, want: "[]\n"},
		{name: "graph", cmd: &GraphCmd{}, items: outputItems(), want: `▶️ ready  🔄 active  🚫 blocked  ✅ done

Layer 0
  ▶️ DOC-1
  ✅ TK-1   → TK-2, TK-4
  🔄 TK-10
  ✅ TK-3

Layer 1
  🔄 TK-2   → TK-11
  ▶️ TK-4   → TK-11, TK-5

Layer 2
  🚫 TK-11
  🚫 TK-5
`},
		{name: "dashboard", cmd: &DashboardCmd{}, items: outputItems(), dir: "spec",
			want: `yat · spec/ · 8 items (2 in progress, 2 ready, 2 blocked, 2 done)

In progress:
  TK-2   Write the parser  [High]
  TK-10  Fix login         [Low]

Up next (ready):
  DOC-1  Docs
  TK-4   Load files  [Critical]

Phase: alpha (3/5 pts done)
`},
		{name: "dashboard with nothing to do", cmd: &DashboardCmd{}, items: tenAndOne()[:10], dir: "spec/",
			want: `yat · spec/ · 10 items (0 in progress, 0 ready, 0 blocked, 10 done)

Up next (ready):
  No items are ready.
`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rc, buf := newTestContext(t, tt.items, tt.json)
			rc.Dir = tt.dir

			// Repeated, as some output comes from maps, which Go walks in random order.
			for range 100 {
				buf.Reset()

				if err := tt.cmd.Run(rc); err != nil {
					t.Fatalf("Run: %v", err)
				}

				if got := buf.String(); got != tt.want {
					t.Fatalf("output:\n%s\nwant:\n%s", got, tt.want)
				}
			}
		})
	}
}
