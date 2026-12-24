package item

import (
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantID   string
		wantNil  bool
		wantErr  bool
		wantBody string
	}{
		{
			name: "valid frontmatter",
			input: `---
id: TK-001
title: "Test task"
type: Task
priority: Critical
points: 3
dependencies: [TK-002]
status: todo
phase: "1"
---

## Body content
Some text here.
`,
			wantID:   "TK-001",
			wantBody: "\n## Body content\nSome text here.\n",
		},
		{
			name: "no id field returns nil",
			input: `---
title: "No ID"
---

Body text.
`,
			wantNil: true,
		},
		{
			name:    "no frontmatter returns nil",
			input:   "# Just a regular markdown file\n\nNo frontmatter here.\n",
			wantNil: true,
		},
		{
			name: "empty dependencies",
			input: `---
id: SP-001
title: "Spike"
type: Spike
priority: High
points: 2
dependencies: []
status: done
phase: "0"
---
`,
			wantID: "SP-001",
		},
		{
			name: "no closing delimiter is an error",
			input: `---
id: TK-001
title: "Unclosed"
`,
			wantErr: true,
		},
		{
			name:   "CRLF line endings",
			input:  "---\r\nid: TK-001\r\ntitle: \"CRLF test\"\r\nstatus: todo\r\n---\r\n\r\nBody.\r\n",
			wantID: "TK-001",
		},
		{
			name:    "opening delimiter not followed by newline",
			input:   "---yaml\nid: TK-001\n---\n",
			wantNil: true,
		},
		{
			name:    "opening delimiter with trailing text",
			input:   "--- title\nid: TK-001\n---\n",
			wantNil: true,
		},
		{
			name:    "invalid status",
			input:   "---\nid: TK-001\nstatus: banana\n---\n",
			wantErr: true,
		},
		{
			name:    "invalid priority",
			input:   "---\nid: TK-001\npriority: critical\n---\n",
			wantErr: true,
		},
		{
			name:    "item-like frontmatter without id",
			input:   "---\ntype: Task\nstatus: todo\n---\n\nBody.\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item, err := Parse([]byte(tt.input), "test.md")

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if tt.wantNil {
				if item != nil {
					t.Fatalf("expected nil, got %+v", item)
				}
				return
			}

			if item == nil {
				t.Fatal("expected non-nil item")
			}

			if item.ID != tt.wantID {
				t.Errorf("ID = %q, want %q", item.ID, tt.wantID)
			}

			if tt.wantBody != "" && item.Body != tt.wantBody {
				t.Errorf("Body = %q, want %q", item.Body, tt.wantBody)
			}
		})
	}
}

func TestParseWithOptions_Aliases(t *testing.T) {
	input := "---\nid: TK-001\ntitle: \"Test\"\nstate: backlog\n---\n\nBody.\n"
	opts := ParseOptions{
		Aliases:       map[string]string{"state": "status"},
		ValidStatuses: NewStatusSet([]string{"backlog", "in-progress", "done"}),
		DefaultStatus: "backlog",
	}

	item, err := ParseWithOptions([]byte(input), "test.md", opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item == nil {
		t.Fatal("expected non-nil item")
	}
	if item.Status != "backlog" {
		t.Errorf("Status = %q, want backlog", item.Status)
	}
}

func TestParseWithOptions_CustomStatusValidation(t *testing.T) {
	input := "---\nid: TK-001\nstatus: review\n---\n"
	opts := ParseOptions{
		ValidStatuses: NewStatusSet([]string{"backlog", "review", "shipped"}),
		DefaultStatus: "backlog",
	}

	item, err := ParseWithOptions([]byte(input), "test.md", opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item.Status != "review" {
		t.Errorf("Status = %q, want review", item.Status)
	}
}

func TestParseWithOptions_CustomStatusRejected(t *testing.T) {
	input := "---\nid: TK-001\nstatus: banana\n---\n"
	opts := ParseOptions{
		ValidStatuses: NewStatusSet([]string{"backlog", "review", "shipped"}),
	}

	_, err := ParseWithOptions([]byte(input), "test.md", opts)
	if err == nil {
		t.Fatal("expected error for invalid custom status")
	}
}

func TestParseWithOptions_DefaultStatusApplied(t *testing.T) {
	input := "---\nid: TK-001\ntitle: \"No status\"\n---\n\nBody.\n"
	opts := ParseOptions{
		ValidStatuses: NewStatusSet([]string{"backlog", "done"}),
		DefaultStatus: "backlog",
	}

	item, err := ParseWithOptions([]byte(input), "test.md", opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item.Status != "backlog" {
		t.Errorf("Status = %q, want backlog", item.Status)
	}
}

func TestParseWithOptions_BackwardCompat(t *testing.T) {
	input := "---\nid: TK-001\nstatus: todo\n---\n"
	item, err := ParseWithOptions([]byte(input), "test.md", ParseOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item.Status != StatusTodo {
		t.Errorf("Status = %q, want todo", item.Status)
	}
}

func TestParse_EmptyStatusNormalizedToTodo(t *testing.T) {
	input := "---\nid: TK-001\ntitle: \"No status\"\n---\n\nBody.\n"
	item, err := Parse([]byte(input), "test.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if item.Status != StatusTodo {
		t.Errorf("Status = %q, want %q", item.Status, StatusTodo)
	}
}

func TestParseFields(t *testing.T) {
	input := `---
id: ST-001
title: "CLI command parsing"
type: Story
priority: Critical
points: 5
dependencies: [TK-001, TK-003]
status: in-progress
phase: "2"
---

Body.
`
	item, err := Parse([]byte(input), "test.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if item.Title != "CLI command parsing" {
		t.Errorf("Title = %q", item.Title)
	}
	if item.Type != "Story" {
		t.Errorf("Type = %q", item.Type)
	}
	if item.Priority != PriorityCritical {
		t.Errorf("Priority = %q", item.Priority)
	}
	if item.Points != 5 {
		t.Errorf("Points = %d", item.Points)
	}
	if len(item.Dependencies) != 2 || item.Dependencies[0] != "TK-001" || item.Dependencies[1] != "TK-003" {
		t.Errorf("Dependencies = %v", item.Dependencies)
	}
	if item.Status != StatusInProgress {
		t.Errorf("Status = %q", item.Status)
	}
	if item.Phase != "2" {
		t.Errorf("Phase = %q", item.Phase)
	}
	if item.FilePath != "test.md" {
		t.Errorf("FilePath = %q", item.FilePath)
	}
}

// --- extractHeading ---

func TestExtractHeading(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"h1", "# Hello", "Hello"},
		{"h2", "## Hello", "Hello"},
		{"h3", "### Hello", "Hello"},
		{"h4 ignored", "#### Hello", ""},
		{"h1 with whitespace", "#  Spaced Out  ", "Spaced Out"},
		{"no heading", "Just some text\nMore text", ""},
		{"empty body", "", ""},
		{"first heading wins", "## Second\n# First", "Second"},
		{"text before heading", "Some intro text\n\n# Title", "Title"},
		{"not a heading without space", "#NoSpace", ""},
		{"heading inside code block", "```\n# Not a heading\n```\n## Real Title", "Real Title"},
		{"heading inside code block with lang", "```python\n# Comment\n```\n# Title", "Title"},
		{"unclosed code block hides all", "```\n# Hidden", ""},
		{"heading inside tilde fence", "~~~\n# Not a heading\n~~~\n## Real Title", "Real Title"},
		{"backticks do not close tilde fence", "~~~\n```\n# Hidden\n~~~\n# Title", "Title"},
		{"shorter fence does not close longer one", "~~~~\n~~~\n# Hidden\n~~~~\n# Title", "Title"},
		{"info string does not close fence", "```\n```go\n# Hidden\n```\n# Title", "Title"},
		{"indented code is not a heading", "    # Code\n# Title", "Title"},
		{"tab-indented code is not a heading", "\t# Code\n# Title", "Title"},
		{"three-space indent is a heading", "   # Title", "Title"},
		{"indented code does not open a fence", "    ```\n# Title", "Title"},
		{"indented fence does not close fence", "```\n    ```\n# Hidden\n```\n# Title", "Title"},
		{"backtick in info string is not a fence", "```foo`bar\n# Title", "Title"},
		{"backtick in tilde info string still fences", "~~~foo`bar\n# Hidden\n~~~\n# Title", "Title"},
		{"heading under list item", "- step one\n\n    # Real Title", "Real Title"},
		{"heading under ordered list item", "1. step one\n\n     # Real Title", "Real Title"},
		{"heading under nested list item", "- a\n  - b\n\n      # Real Title", "Real Title"},
		{"code under list item is not a heading", "- step one\n\n      # Code\n# Title", "Title"},
		{"code after text is not a heading", "Example:\n\n    # not a heading\n\n# Title", "Title"},
		{"list ends on dedent", "- step one\n\nText\n\n    # Code\n# Title", "Title"},
		{"thematic break is not a list item", "- - -\n\n    # Code\n# Title", "Title"},
		{"tab after list marker", "-\tstep\n\n    # Real Title", "Real Title"},
		{"closing a list item closes its fence", "- step\n\n  ```\n  code\n\n# Title", "Title"},
		{"lazy line keeps list item open", "- step\ncontinued\n\n    # Title", "Title"},
		{"list item after text must start at 1", "Text\n2. x\n\n     # Code\n# Title", "Title"},
		{"sibling list item need not start at 1", "1. a\n2. b\n\n     # Title", "Title"},
		{"fence under list item", "- step\n\n  ```\n  # Hidden\n  ```\n# Title", "Title"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractHeading([]byte(tt.body))
			if got != tt.want {
				t.Errorf("extractHeading() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParse_TitleFromBody(t *testing.T) {
	data := []byte("---\nid: TK-001\nstatus: todo\n---\n# My Title\n\nBody content.\n")
	item, err := Parse(data, "test.md")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if item.Title != "My Title" {
		t.Errorf("Title = %q, want My Title", item.Title)
	}
}

func TestParse_FrontmatterTitleTakesPrecedence(t *testing.T) {
	data := []byte("---\nid: TK-001\ntitle: Explicit\nstatus: todo\n---\n# Body Title\n")
	item, err := Parse(data, "test.md")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if item.Title != "Explicit" {
		t.Errorf("Title = %q, want Explicit", item.Title)
	}
}

func TestParse_ExtraFields(t *testing.T) {
	data := []byte("---\nid: TK-001\nstatus: todo\njira: PROJ-123\nteam: backend\n---\nBody\n")
	item, err := Parse(data, "test.md")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if item.Extra == nil {
		t.Fatal("Extra is nil, want map with jira and team")
	}
	if item.Extra["jira"] != "PROJ-123" {
		t.Errorf("Extra[jira] = %v, want PROJ-123", item.Extra["jira"])
	}
	if item.Extra["team"] != "backend" {
		t.Errorf("Extra[team] = %v, want backend", item.Extra["team"])
	}
}

func TestParse_NoExtraFieldsWhenNone(t *testing.T) {
	data := []byte("---\nid: TK-001\nstatus: todo\n---\nBody\n")
	item, err := Parse(data, "test.md")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if item.Extra != nil {
		t.Errorf("Extra = %v, want nil", item.Extra)
	}
}

func TestParseWithOptions_StatusKey(t *testing.T) {
	chain := map[string]string{"state": "status", "status": "priority"} // status: state, priority: status

	tests := []struct {
		name       string
		fm         string
		aliases    map[string]string
		wantKey    string
		wantStatus Status
	}{
		{name: "plain", fm: "id: A\nstatus: done\n", wantKey: "status", wantStatus: StatusDone},
		{name: "double-quoted", fm: "id: A\n\"status\": done\n", wantKey: "status", wantStatus: StatusDone},
		{name: "single-quoted", fm: "id: A\n'status': done\n", wantKey: "status", wantStatus: StatusDone},
		{name: "spaced", fm: "id: A\nstatus : done\n", wantKey: "status", wantStatus: StatusDone},
		{name: "empty value", fm: "id: A\nstatus:\n", wantKey: "status", wantStatus: StatusTodo},
		{name: "absent", fm: "id: A\n", wantKey: "", wantStatus: StatusTodo},
		{
			name: "alias", fm: "id: A\n\"state\": done\n", aliases: map[string]string{"state": "status"},
			wantKey: "state", wantStatus: StatusDone,
		},
		{
			name: "file's own status wins", fm: "id: A\nstate: todo\nstatus: done\n",
			aliases: map[string]string{"state": "status"}, wantKey: "status", wantStatus: StatusDone,
		},
		{name: "chain", fm: "id: A\nstate: done\nstatus: High\n", aliases: chain, wantKey: "state", wantStatus: StatusDone},
		{
			name: "status key is another field's", fm: "id: A\nstatus: High\n",
			aliases: map[string]string{"status": "priority"}, wantKey: "", wantStatus: StatusTodo,
		},
		{
			name: "anchored alias", fm: "id: A\n&k state: done\nx: *k\n", aliases: map[string]string{"state": "status"},
			wantKey: "state", wantStatus: StatusDone,
		},
		// An alias used as a key (*s) reads as its anchor's value, not its name.
		{name: "alias node key", fm: "id: A\nx: &s status\n*s : done\n", wantKey: "status", wantStatus: StatusDone},
		{name: "alias node named status", fm: "id: A\nx: &status foo\n*status : done\n", wantKey: "", wantStatus: StatusTodo},
		{
			name: "alias node key is an alias", fm: "id: A\nx: &s state\n*s : done\n",
			aliases: map[string]string{"state": "status"}, wantKey: "state", wantStatus: StatusDone,
		},
		{
			name: "alias node named for an alias", fm: "id: A\nx: &state foo\n*state : done\n",
			aliases: map[string]string{"state": "status"}, wantKey: "", wantStatus: StatusTodo,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Run repeatedly: map order must not change the result.
			for range 50 {
				it, err := ParseWithOptions([]byte("---\n"+tt.fm+"---\n"), "a.md", ParseOptions{Aliases: tt.aliases})
				if err != nil {
					t.Fatalf("ParseWithOptions: %v", err)
				}

				if it.StatusKey != tt.wantKey || it.Status != tt.wantStatus {
					t.Fatalf("StatusKey, Status = %q, %q, want %q, %q", it.StatusKey, it.Status, tt.wantKey, tt.wantStatus)
				}
			}
		})
	}
}

// With a chain of aliases, every key is renamed at once from the file's own
// keys, whatever order the aliases map yields them in.
func TestParseWithOptions_AliasChainIsDeterministic(t *testing.T) {
	aliases := map[string]string{"state": "status", "status": "priority", "kind": "type", "sev": "points"}
	data := []byte("---\nid: A\nstate: done\nstatus: High\nkind: Bug\nsev: 3\n---\n")

	for range 100 {
		it, err := ParseWithOptions(data, "a.md", ParseOptions{Aliases: aliases})
		if err != nil {
			t.Fatalf("ParseWithOptions: %v", err)
		}

		if it.Status != StatusDone || it.Priority != PriorityHigh || it.Type != "Bug" || it.Points != 3 {
			t.Fatalf("got status %q priority %q type %q points %d", it.Status, it.Priority, it.Type, it.Points)
		}
	}
}

// Two fields aliased to each other's names swap.
func TestParseWithOptions_AliasSwap(t *testing.T) {
	aliases := map[string]string{"status": "phase", "phase": "status"}
	data := []byte("---\nid: A\nstatus: build\nphase: done\n---\n")

	for range 50 {
		it, err := ParseWithOptions(data, "a.md", ParseOptions{Aliases: aliases})
		if err != nil {
			t.Fatalf("ParseWithOptions: %v", err)
		}

		if it.Status != StatusDone || it.Phase != "build" || it.StatusKey != "phase" {
			t.Fatalf("got status %q phase %q key %q", it.Status, it.Phase, it.StatusKey)
		}
	}
}

// A key that is an alias is never read as its own name, even when the file also
// has the own key of the field it is an alias for.
func TestParseWithOptions_AliasKeyNeverReadAsItself(t *testing.T) {
	aliases := map[string]string{"state": "status", "status": "priority"} // status: state, priority: status
	data := []byte("---\nid: A\nstate: done\nstatus: High\npriority: Low\n---\n")

	for range 50 {
		it, err := ParseWithOptions(data, "a.md", ParseOptions{Aliases: aliases})
		if err != nil {
			t.Fatalf("ParseWithOptions: %v", err)
		}

		if it.Status != StatusDone || it.StatusKey != "state" || it.Priority != PriorityLow {
			t.Fatalf("got status %q key %q priority %q", it.Status, it.StatusKey, it.Priority)
		}
	}
}
