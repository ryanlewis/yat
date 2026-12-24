package cmd

import (
	"os"
	"strings"
	"testing"
)

// start and complete refuse a {...} mapping whose status line holds other
// fields, rather than dropping them.
func TestStartAndComplete_KeepFieldsOnTheStatusLine(t *testing.T) {
	const content = "---\n{id: A,\nstatus: todo, owner: sam, points: 3\n}\n---\n"

	for name, c := range map[string]interface{ Run(*RunContext) error }{
		"start": &StartCmd{ID: "A"}, "complete": &CompleteCmd{ID: "A"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeItemFile(t, dir, "a.md", content)
			rc, buf := newAddContext(t, dir, defaultConfig(), false)

			err := c.Run(rc)
			if err == nil || !strings.Contains(err.Error(), "cannot update status in "+path) {
				t.Errorf("err = %v, want a refusal", err)
			}

			if buf.Len() > 0 {
				t.Errorf("printed %q", buf)
			}

			if got, err := os.ReadFile(path); err != nil || string(got) != content {
				t.Errorf("file = %q (%v), want it unchanged", got, err)
			}
		})
	}
}
