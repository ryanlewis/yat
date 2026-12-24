package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryanlewis/yat/internal/config"
	"github.com/ryanlewis/yat/internal/item"
)

// Whatever add's flags and body hold, the file it renders reads back as the
// same item and body.
func FuzzAddRender(f *testing.F) {
	for _, s := range []struct{ title, typ, phase, dep, body string }{
		{"Fix login", "Task", "p1", "TK-001", "# Heading\n\nBody."},
		{"", "", "", "", ""},
		{"a: b # c", "~", "007", "- x", "---\nid: B\n---\n"},
		{"two\nlines\n", "  padded  ", " true ", "a, b]", "\r\n\r\n"},
		{"\"quoted\" 'title'", "{a: 1}", "\t", "*ref", "\n---\n"},
		{"ünïcode \u0085 \u2028", "\xff\xfe", "\x00\x1b[0m", "é", "\xef\xbb\xbf---\n"},
	} {
		f.Add(s.title, s.typ, s.phase, s.dep, s.body)
	}

	f.Fuzz(func(t *testing.T, title, typ, phase, dep, body string) {
		rc, _ := newTestContext(t, []*item.Item{{ID: dep, Status: item.StatusTodo}}, false)
		add := &AddCmd{Title: title, Type: typ, Phase: phase, Dep: []string{dep, dep}, Body: &body}

		it, err := add.newItem(rc)
		if err != nil {
			if strings.TrimSpace(title) != "" {
				t.Errorf("refused: %v", err)
			}

			return
		}

		it.ID, it.FilePath = "TK-002", "TK-002.md"

		if it.Body, err = add.body(); err != nil {
			t.Fatal(err)
		}

		data, err := rc.renderItem(it)
		if err != nil {
			// yaml.v3 does not write every value that holds a line break so
			// that it reads back.
			if !strings.Contains(title+typ+phase+dep, "\n") {
				t.Errorf("refused: %v", err)
			}

			return
		}

		got, err := item.Parse(data, it.FilePath)
		if err != nil || got == nil {
			t.Fatalf("file does not load: item %v, error %v, file %q", got, err, data)
		}

		want := &item.Item{
			ID: "TK-002", Title: strings.TrimSpace(title), Type: typ, Phase: phase,
			Dependencies: []string{dep}, Status: item.StatusTodo,
		}
		if field := differingField(got, want); field != "" {
			t.Errorf("%s differs: got %+v, want %+v", field, got, want)
		}

		if gotBody := strings.TrimSuffix(strings.TrimPrefix(got.Body, "\n"), "\n"); gotBody != strings.TrimSuffix(body, "\n") {
			t.Errorf("body = %q, want %q", got.Body, body)
		}
	})
}

// Any config yat loads gives a project whose read-only commands all run.
func FuzzConfig(f *testing.F) {
	for _, seed := range []string{
		"",
		"dir: items\nreadonly: true\nphases: [p2, p1]\n",
		"statuses:\n  done: [shipped]\n  active: [review]\n  initial: [todo, done]\n",
		"statuses: {done: [todo, draft, backlog, new]}\n",
		"field_aliases:\n  status: state\n  id: key\n  dependencies: needs\n",
		"field_aliases: {title: status, status: title}\n",
		"dir: ~/x\n--- \ndir: [\n",
		"a: &a [*a]\n",
		"<<: {readonly: true}\n? [x]\n: 1\n", // makes yaml.v3 panic
	} {
		f.Add([]byte(seed))
	}

	dir := f.TempDir()
	itemsDir := filepath.Join(dir, "items")

	if err := os.Mkdir(itemsDir, 0o700); err != nil {
		f.Fatal(err)
	}

	writeItemFile(f, itemsDir, "a.md", "---\nid: A\nstatus: done\nphase: p1\n---\n# First\n")
	writeItemFile(f, itemsDir, "b.md", "---\nid: B\ndependencies: [A, C]\nphase: p2\n---\n")
	// Loads under the field_aliases seeds too, which read the status from state or title.
	writeItemFile(f, itemsDir, "c.md", "---\nid: C\ntitle: todo\npriority: High\nstate: todo\n---\nBody\n")
	writeItemFile(f, itemsDir, "d.md", "---\nkey: D\nneeds: [A]\n---\n")
	f.Setenv("HOME", dir)

	f.Fuzz(func(t *testing.T, data []byte) {
		// Not f.Chdir: go test finds testdata/fuzz from the working directory.
		t.Chdir(dir)
		writeItemFile(t, dir, config.DefaultConfigFile, string(data))

		cfg, err := config.LoadWithFallback("")
		// With "" as the default status, an item without one can load with a
		// status in no group, which the status command refuses.
		if err != nil || cfg.Statuses.DefaultInitial() == "" {
			return
		}

		for _, jsonMode := range []bool{false, true} {
			// Not cfg.Dir, which may be any directory on the machine.
			rc, err := NewRunContext(itemsDir, jsonMode, &cfg)
			if err != nil {
				return
			}

			rc.Stdout = io.Discard

			for _, c := range []interface{ Run(*RunContext) error }{
				&DashboardCmd{}, &ListCmd{}, &ListCmd{Phase: "active"}, &StatusCmd{},
				&ReadyCmd{All: true}, &NextCmd{}, &BlockedCmd{}, &GraphCmd{},
			} {
				if err := c.Run(rc); err != nil {
					t.Errorf("%T: %v", c, err)
				}
			}
		}
	})
}
