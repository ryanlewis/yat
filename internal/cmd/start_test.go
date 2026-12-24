package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryanlewis/yat/internal/config"
	"github.com/ryanlewis/yat/internal/item"
)

func TestStartCmd_ReadOnly(t *testing.T) {
	items := makeTestItems()
	rc, _ := newTestContext(t, items, false)
	rc.ReadOnly = true

	cmd := &StartCmd{ID: "TK-003"}
	err := cmd.Run(rc)
	if err == nil {
		t.Fatal("expected error for read-only project")
	}
	if !strings.Contains(err.Error(), "read-only") {
		t.Errorf("expected 'read-only' in error, got: %v", err)
	}
}

func TestStartCmd_Blocked(t *testing.T) {
	items := makeTestItems()
	// ST-001 depends on TK-001 (done) and TK-003 (todo) → blocked
	rc, _ := newTestContext(t, items, false)

	cmd := &StartCmd{ID: "ST-001"}
	err := cmd.Run(rc)
	if err == nil {
		t.Fatal("expected error for blocked item")
	}
	if !strings.Contains(err.Error(), "blocked") {
		t.Errorf("expected 'blocked' in error, got: %v", err)
	}
}

func TestStartCmd_AlreadyDone(t *testing.T) {
	items := makeTestItems()
	rc, _ := newTestContext(t, items, false)

	cmd := &StartCmd{ID: "SP-001"}
	err := cmd.Run(rc)
	if err == nil {
		t.Fatal("expected error for already-done item")
	}
	if !strings.Contains(err.Error(), "already done") {
		t.Errorf("expected 'already done' in error, got: %v", err)
	}
}

func TestStartCmd_AlreadyInProgress(t *testing.T) {
	items := makeTestItems()
	items[3].Status = item.StatusInProgress // TK-003, deps are done
	rc, buf := newTestContext(t, items, false)

	cmd := &StartCmd{ID: "TK-003"}
	if err := cmd.Run(rc); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(buf.String(), "already in progress") {
		t.Errorf("expected 'already in progress' message, got:\n%s", buf.String())
	}
}

func TestStartCmd_NotFound(t *testing.T) {
	items := makeTestItems()
	rc, _ := newTestContext(t, items, false)

	cmd := &StartCmd{ID: "NONEXISTENT"}
	err := cmd.Run(rc)
	if err == nil {
		t.Fatal("expected error for unknown ID")
	}
}

func TestStartCmd_HappyPath_Text(t *testing.T) {
	dir := t.TempDir()
	path := writeItemFile(t, dir, "tk-002.md", `---
id: TK-002
title: "Abstraction"
type: Task
priority: High
status: todo
dependencies: [TK-001]
---

Task body.
`)
	items := []*item.Item{
		{ID: "TK-001", Title: "Scaffolding", Status: item.StatusDone},
		{ID: "TK-002", Title: "Abstraction", Status: item.StatusTodo, Dependencies: []string{"TK-001"}, FilePath: path, Body: "Task body.\n"},
	}
	rc, buf := newTestContext(t, items, false)

	cmd := &StartCmd{ID: "TK-002"}
	if err := cmd.Run(rc); err != nil {
		t.Fatalf("Run: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "Started TK-002") {
		t.Errorf("expected 'Started TK-002', got:\n%s", out)
	}
	if !strings.Contains(out, "Task body.") {
		t.Errorf("expected body in output, got:\n%s", out)
	}

	// Verify file was updated on disc
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading back: %v", err)
	}
	if !strings.Contains(string(data), "status: in-progress") {
		t.Errorf("file not updated, got:\n%s", string(data))
	}
}

func TestStartCmd_HappyPath_JSON(t *testing.T) {
	dir := t.TempDir()
	path := writeItemFile(t, dir, "tk-002.md", `---
id: TK-002
title: "Abstraction"
type: Task
priority: High
status: todo
dependencies: [TK-001]
---

Task body.
`)
	items := []*item.Item{
		{ID: "TK-001", Title: "Scaffolding", Status: item.StatusDone},
		{ID: "TK-002", Title: "Abstraction", Status: item.StatusTodo, Dependencies: []string{"TK-001"}, FilePath: path, Body: "Task body.\n"},
	}
	rc, buf := newTestContext(t, items, true)

	cmd := &StartCmd{ID: "TK-002"}
	if err := cmd.Run(rc); err != nil {
		t.Fatalf("Run: %v", err)
	}

	var result startJSON
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("JSON unmarshal: %v", err)
	}
	if result.ID != "TK-002" {
		t.Errorf("ID = %q, want TK-002", result.ID)
	}
	if result.Title != "Abstraction" {
		t.Errorf("Title = %q, want Abstraction", result.Title)
	}
	if result.Body != "Task body.\n" {
		t.Errorf("Body = %q", result.Body)
	}
}

func TestStartCmd_CustomStatuses_AlreadyDone(t *testing.T) {
	items := []*item.Item{
		{ID: "A", Title: "Item A", Status: "shipped"},
	}
	rc, _ := newCustomTestContext(t, items, false)

	cmd := &StartCmd{ID: "A"}
	err := cmd.Run(rc)
	if err == nil {
		t.Fatal("expected error for already-done item with custom status")
	}
	if !strings.Contains(err.Error(), "already done") {
		t.Errorf("expected 'already done', got: %v", err)
	}
}

func TestStartCmd_CustomStatuses_AlreadyActive(t *testing.T) {
	items := []*item.Item{
		{ID: "A", Title: "Item A", Status: "review"},
	}
	rc, buf := newCustomTestContext(t, items, false)

	cmd := &StartCmd{ID: "A"}
	if err := cmd.Run(rc); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(buf.String(), "already in progress") {
		t.Errorf("expected 'already in progress', got:\n%s", buf.String())
	}
}

// With status aliased to state, start must write the key the file uses,
// whichever spelling that is, quoted or spaced.
func TestStartCmd_FieldAlias(t *testing.T) {
	for _, key := range []string{"status", "state", `"status"`, "'state'", "status ", `"state" `} {
		t.Run(key, func(t *testing.T) {
			dir := t.TempDir()
			writeItemFile(t, dir, "a.md", "---\nid: A\n"+key+": todo\n---\n")

			cfg := &config.Config{FieldAliases: map[string]string{"status": "state"}}
			cfg.Defaults()

			rc, err := NewRunContext(dir, false, cfg)
			if err != nil {
				t.Fatalf("NewRunContext: %v", err)
			}
			var out bytes.Buffer
			rc.Stdout = &out

			if err = (&StartCmd{ID: "A"}).Run(rc); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if out.String() != "Started A: \n" {
				t.Errorf("output = %q, want one line for an item with no body", out.String())
			}

			data, err := os.ReadFile(filepath.Join(dir, "a.md"))
			if err != nil {
				t.Fatalf("reading back: %v", err)
			}
			if want := "---\nid: A\n" + key + ": in-progress\n---\n"; string(data) != want {
				t.Errorf("got:\n%s\nwant:\n%s", data, want)
			}
		})
	}
}

// When another field is aliased to status, a status key holds that field, so
// start must write the status alias and leave it alone.
func TestStartCmd_FieldAliasStatusIsOtherFieldsAlias(t *testing.T) {
	dir := t.TempDir()
	writeItemFile(t, dir, "a.md", "---\nid: A\nstate: todo\nstatus: High\n---\n")

	cfg := &config.Config{FieldAliases: map[string]string{"status": "state", "priority": "status"}}
	cfg.Defaults()

	rc, err := NewRunContext(dir, false, cfg)
	if err != nil {
		t.Fatalf("NewRunContext: %v", err)
	}
	rc.Stdout = &bytes.Buffer{}

	if err = (&StartCmd{ID: "A"}).Run(rc); err != nil {
		t.Fatalf("Run: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "a.md"))
	if err != nil {
		t.Fatalf("reading back: %v", err)
	}
	if want := "---\nid: A\nstate: in-progress\nstatus: High\n---\n"; string(data) != want {
		t.Errorf("got:\n%s\nwant:\n%s", data, want)
	}
}

// When a file has no status key, or its status key holds another field, there
// is no status to write: start and complete name the keys they looked for and
// leave the file alone.
func TestStartComplete_NoStatusKey(t *testing.T) {
	for _, tt := range []struct {
		name    string
		aliases map[string]string
		field   string
		want    string
	}{
		{name: "no aliases", want: "status"},
		{name: "status aliased", aliases: map[string]string{"status": "state"}, want: "status or state"},
		{name: "status key holds priority", aliases: map[string]string{"priority": "status"},
			field: "status: High\n", want: "status"},
		{name: "status aliased and its key holds priority",
			aliases: map[string]string{"status": "state", "priority": "status"}, field: "status: High\n", want: "state"},
	} {
		for _, c := range []runner{&StartCmd{ID: "A"}, &CompleteCmd{ID: "A"}} {
			t.Run(fmt.Sprintf("%s/%T", tt.name, c), func(t *testing.T) {
				content := "---\nid: A\n" + tt.field + "---\n"
				path := writeItemFile(t, t.TempDir(), "a.md", content)

				cfg := defaultConfig()
				cfg.FieldAliases = tt.aliases
				rc, _ := newAddContext(t, filepath.Dir(path), cfg, false)

				want := "no " + tt.want + " field found in frontmatter of " + path
				if err := c.Run(rc); err == nil || err.Error() != want {
					t.Errorf("err = %v, want %s", err, want)
				}

				if got := readFile(t, path); got != content {
					t.Errorf("file changed:\n%s", got)
				}
			})
		}
	}
}

// When the item's file cannot be saved, start and complete report the error,
// print nothing, and leave the item's status as it was.
func TestStartComplete_SaveFails(t *testing.T) {
	for _, c := range []runner{&StartCmd{ID: "A"}, &CompleteCmd{ID: "A"}} {
		t.Run(fmt.Sprintf("%T", c), func(t *testing.T) {
			path := writeItemFile(t, t.TempDir(), "a.md", "---\nid: A\nstatus: todo\n---\n")
			rc, buf := newAddContext(t, filepath.Dir(path), defaultConfig(), false)

			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}

			if err := c.Run(rc); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("err = %v, want the missing file", err)
			}

			if buf.Len() != 0 {
				t.Errorf("output after a failed save: %q", buf)
			}

			if got := rc.Items[0].Status; got != item.StatusTodo {
				t.Errorf("status = %s, want todo", got)
			}
		})
	}
}

// A start that waits for the lock while another command completes the item
// must not start it again: it loads under the lock and sees it is done.
func TestStartCmd_SeesItemCompletedWhileWaiting(t *testing.T) {
	dir := t.TempDir()
	writeItemFile(t, dir, "a.md", "---\nid: A\nstatus: todo\n---\n")

	err := runWhileLocked(t, dir, func() {
		other, _ := newAddContext(t, dir, defaultConfig(), false)
		if err := (&CompleteCmd{ID: "A"}).Run(other); err != nil {
			t.Errorf("complete: %v", err)
		}
	}, &StartCmd{ID: "A"})
	if err == nil || !strings.Contains(err.Error(), "already done") {
		t.Fatalf("err = %v, want already done", err)
	}

	if got := readFile(t, filepath.Join(dir, "a.md")); got != "---\nid: A\nstatus: done\n---\n" {
		t.Errorf("file changed:\n%s", got)
	}
}

// A dependency reopened while start waits for the lock blocks start.
func TestStartCmd_SeesDependencyReopenedWhileWaiting(t *testing.T) {
	dir := t.TempDir()
	writeItemFile(t, dir, "a.md", "---\nid: A\nstatus: done\n---\n")
	writeItemFile(t, dir, "b.md", "---\nid: B\nstatus: todo\ndependencies: [A]\n---\n")

	err := runWhileLocked(t, dir, func() {
		writeItemFile(t, dir, "a.md", "---\nid: A\nstatus: todo\n---\n")
	}, &StartCmd{ID: "B"})
	if err == nil || !strings.Contains(err.Error(), "blocked by A") {
		t.Fatalf("err = %v, want blocked by A", err)
	}

	if got := readFile(t, filepath.Join(dir, "b.md")); !strings.Contains(got, "status: todo") {
		t.Errorf("file changed:\n%s", got)
	}
}
