package item

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// fuzzAliases is the field_aliases the fuzz targets parse with when aliased:
// status and priority swap keys with fields of other names.
var fuzzAliases = map[string]string{"state": "status", "status": "priority", "key": "id", "needs": "dependencies"}

// fuzzOptions returns the parse options for a fuzz input.
func fuzzOptions(aliased bool) ParseOptions {
	if aliased {
		return ParseOptions{Aliases: fuzzAliases}
	}

	return ParseOptions{}
}

// addFileSeeds seeds f with item files, each with and without aliases.
func addFileSeeds(f *testing.F) {
	f.Helper()

	for _, seed := range []string{
		"---\nid: TK-001\ntitle: A title\ntype: Task\npriority: High\npoints: 3\n" +
			"dependencies: [TK-002, TK-002, TK-003]\nstatus: todo\nphase: p1\nowner: sam\n---\n\n# Heading\n\nBody.\n",
		"\xef\xbb\xbf\r\n---\r\nid: 'A'\r\nstatus: \"todo\" # why\r\n---\r\n\r\n- x\r\n  ## Indented\r\n",
		"---\nid: A\nstatus:\n  todo\nnotes: |\n  status: done\n---\n```\n# code\n```\n# Real\n",
		"---\nid: A\n? status\n: todo\nextra: &x {a: [1, 2]}\nmore: *x\n--- \nbody",
		"---\nid: A\n\"st\\x61tus\": todo\n---\n---\nid: B\n---\n",
		"---\n{id: A, status: todo}\n---\n",
		"---\n{id: A,\nstatus: todo, owner: sam, points: 3\n}\n---\n",
		"---\nkey: A\nstate: in-progress\nstatus: Low\nneeds: [B, B]\n---\n",
		"---\nid: A\nstate: todo\n? priority\n: High\n---\n",
		"---\nyat: ignore\nid: A\n---\n",
		"---\nstatus: todo\n---\n",
		"---\nid: A\n",
		"---\nid: A\nstatus: todo\n<<: {phase: p1}\n? [x]\n: 1\n---\n", // makes yaml.v3 panic
	} {
		f.Add([]byte(seed), false)
		f.Add([]byte(seed), true)
	}
}

// An item Parse accepts has an id, a valid status and priority, and each
// dependency once.
func FuzzParse(f *testing.F) {
	addFileSeeds(f)

	f.Fuzz(func(t *testing.T, data []byte, aliased bool) {
		orig := bytes.Clone(data)
		it, err := ParseWithOptions(data, "x.md", fuzzOptions(aliased))

		if !bytes.Equal(data, orig) {
			t.Error("Parse changed its input")
		}

		if err != nil {
			if it != nil {
				t.Errorf("Parse returned both an item and an error: %v", err)
			}

			return
		}

		if it == nil {
			return
		}

		if it.ID == "" {
			t.Error("accepted an item with no id")
		}

		if it.Status == "" || !it.Status.Valid() {
			t.Errorf("accepted status %q", it.Status)
		}

		if !it.Priority.Valid() {
			t.Errorf("accepted priority %q", it.Priority)
		}

		seen := map[string]bool{}
		for _, dep := range it.Dependencies {
			if seen[dep] {
				t.Errorf("dependency %q repeated in %q", dep, it.Dependencies)
			}

			seen[dep] = true
		}
	})
}

// SetStatus either refuses and leaves the file alone, or changes the status and
// nothing else yat reads, and no byte outside the frontmatter.
func FuzzSetStatus(f *testing.F) {
	addFileSeeds(f)

	path := filepath.Join(f.TempDir(), "x.md")

	f.Fuzz(func(t *testing.T, data []byte, aliased bool) {
		before, err := ParseWithOptions(data, path, fuzzOptions(aliased))
		if err != nil || before == nil || before.StatusKey == "" {
			return
		}

		if err = os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}

		next := StatusDone
		if before.Status == next {
			next = StatusInProgress
		}

		setErr := SetStatusWithOptions(path, next, MutateOptions{FieldName: before.StatusKey})

		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		if setErr != nil {
			if !bytes.Equal(got, data) {
				t.Errorf("SetStatus failed (%v) but changed the file to %q", setErr, got)
			}

			return
		}

		after, err := ParseWithOptions(got, path, fuzzOptions(aliased))
		if err != nil || after == nil {
			t.Fatalf("file no longer loads: item %v, error %v, file %q", after, err, got)
		}

		want := *before
		want.Status = next

		// Printed, not DeepEqual, as an extra field may hold NaN.
		if g, w := fmt.Sprintf("%#v", *after), fmt.Sprintf("%#v", want); g != w {
			t.Errorf("item reads back as\n%s\nwant\n%s\nfile %q", g, w, got)
		}

		oldStart, oldEnd, _, _ := frontmatterBounds(data)
		newStart, newEnd, _, _ := frontmatterBounds(got)

		if !bytes.Equal(got[:newStart], data[:oldStart]) || !bytes.Equal(got[newEnd:], data[oldEnd:]) {
			t.Errorf("bytes outside the frontmatter changed: %q", got)
		}
	})
}
