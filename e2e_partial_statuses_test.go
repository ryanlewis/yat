package main

import (
	"encoding/json"
	"testing"
)

// A config that sets only some of the status groups takes the built-in
// defaults for the rest, so every command has a status to load or write.
func TestE2E_PartialStatuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, statuses            string
		started, completed, added string
	}{
		{"done only", "{done: [shipped]}", "in-progress", "shipped", "todo"},
		{"done and initial", "{done: [done], initial: [todo]}", "in-progress", "done", "todo"},
		{"active takes a default initial word", "{active: [new]}", "new", "done", "todo"},
		{"empty list", "{done: [done], active: [], initial: [idea, todo]}", "in-progress", "done", "idea"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := setupProject(t)
			writeItem(t, dir, ".yat.yaml", "statuses: "+tt.statuses+"\n")

			mustRun := func(args ...string) string {
				t.Helper()

				stdout, stderr, code := run(t, dir, args...)
				if code != 0 {
					t.Fatalf("yat %v: exit code = %d, stderr: %s", args, code, stderr)
				}

				return stdout
			}
			itemStatus := func(stdout string) string {
				t.Helper()

				var it struct {
					Status string `json:"status"`
				}
				if err := json.Unmarshal([]byte(stdout), &it); err != nil {
					t.Fatalf("invalid JSON: %v\n%s", err, stdout)
				}

				return it.Status
			}

			mustRun("status")

			mustRun("start", testItemID)
			if got := itemStatus(mustRun("show", testItemID, "--json")); got != tt.started {
				t.Errorf("status after start = %q, want %q", got, tt.started)
			}

			mustRun("complete", testItemID)
			if got := itemStatus(mustRun("show", testItemID, "--json")); got != tt.completed {
				t.Errorf("status after complete = %q, want %q", got, tt.completed)
			}

			if got := itemStatus(mustRun("add", "New item", "--type", "task", "--json")); got != tt.added {
				t.Errorf("status of added item = %q, want %q", got, tt.added)
			}
		})
	}
}
