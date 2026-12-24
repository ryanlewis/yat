package item

import (
	"strings"
	"testing"
)

// A status line in a {...} mapping can hold other fields too. They must never be
// lost: the status changes alone, or the file is refused and left as it was.
func TestSetStatus_FlowMapping(t *testing.T) {
	const keyForm = "status key form not supported for writing"

	tests := []struct {
		name string
		fm   string
		want string // "" when the file is refused
	}{
		{name: "fields after the status", fm: "{id: A,\nstatus: todo, owner: sam, points: 3\n}\n"},
		{name: "nested value after the status", fm: "{id: A,\nstatus: todo, tags: [a, b]\n}\n"},
		{name: "comma after the status", fm: "{\nid: A,\nstatus: todo,\nowner: sam\n}\n"},
		{name: "brace after the status", fm: "{id: A,\nstatus: todo}\n"},
		{name: "fields after an empty status", fm: "{id: A,\nstatus: , owner: sam\n}\n"},
		{
			name: "fields after a quoted status", fm: "{id: A,\nstatus: \"todo\", owner: sam\n}\n",
			want: "{id: A,\nstatus: done, owner: sam\n}\n",
		},
		{name: "status alone on its line", fm: "{id: A,\nstatus:  todo # why\n}\n", want: "{id: A,\nstatus: done # why\n}\n"},
		{name: "status on the next line", fm: "{id: A,\nstatus:\n  todo\n}\n", want: "{id: A,\nstatus: done\n}\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orig := "---\n" + tt.fm + "---\n\nBody.\n"
			path := writeMutateFixture(t, "a.md", orig)

			err := SetStatus(path, StatusDone)
			want := orig

			if tt.want != "" {
				want = "---\n" + tt.want + "---\n\nBody.\n"

				if err != nil {
					t.Errorf("SetStatus: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), keyForm) {
				t.Errorf("err = %v, want %q", err, keyForm)
			}

			if got := readMutateFile(t, path); got != want {
				t.Errorf("file = %q, want %q", got, want)
			}
		})
	}
}

// Rewriting the status drops its anchor, so *s would read as the earlier one.
func TestSetStatus_RefusesWhenAnAliasWouldChange(t *testing.T) {
	orig := "---\nid: A\nx: &s p1\nstatus: &s todo\nphase: *s\n---\n"
	path := writeMutateFixture(t, "a.md", orig)

	if err := SetStatus(path, StatusDone); err == nil {
		t.Error("expected an error")
	}

	if got := readMutateFile(t, path); got != orig {
		t.Errorf("file changed: %q", got)
	}
}
