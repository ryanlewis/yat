package item

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// These tests pin parser branches that the other parse tests cover but do not
// assert on, so a refactor that changes their outcome fails a test.

func TestParse_TitlePins(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"heading straight after a list item", "- a\n# T", "T"},
		{"star marker opens a list item", "* a\n    # T", "T"},
		{"plus marker opens a list item", "+ a\n    # T", "T"},
		{"ordered item not at 1 opens a list after a blank", "2. a\n    # T", "T"},
		{"ordered item not at 1 interrupts a list paragraph", "- a\n10. b\n      # T", "T"},
		{"empty item has no paragraph to continue", "-\ntext\n    # T", ""},
		{"lone tilde is not a fence", "~\n# T", "T"},
		{"two tildes are not a fence", "~~\n# T", "T"},
		{"fence ends the paragraph above it", "Text\n```\ncode\n```\n2. a\n\n     # T", "T"},
		{"marker without a gap continues the item", "- a\n-b\n\n    # T", "T"},
		{"bullet interrupts a paragraph", "Text\n- a\n\n    # T", "T"},
		{"1. interrupts a paragraph", "Text\n1. a\n\n     # T", "T"},
		{"10. does not interrupt a paragraph", "Text\n10. a\n\n      # Code\n# T", "T"},
		{"empty item does not interrupt a paragraph", "Text\n*\n\n    # Code\n# T", "T"},
		{"letter is not an ordered marker", "a. b\n\n     # Code\n# T", "T"},
		{"wide gap after an indented marker", "  -   a\n\n        # T", "T"},
		{"two marks are not a thematic break", "- -\n    # T", "T"},
		{"marks among text are not a thematic break", "- a-b-c\n\n    # T", "T"},
		{"thematic break of stars", "* * *\n\n    # Code\n# T", "T"},
		{"thematic break with tabs", "-\t-\t-\n\n    # Code\n# T", "T"},
		{"plus signs are not a thematic break", "+ + +\n    # T", "T"},
		{"tab after a space goes to the next tab stop", "- a\n\n \t# T", "T"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item, err := Parse([]byte("---\nid: A\n---\n"+tt.body), "a.md")
			if err != nil || item == nil {
				t.Fatalf("Parse() = %v, %v", item, err)
			}

			if item.Title != tt.want {
				t.Errorf("title of %q = %q, want %q", tt.body, item.Title, tt.want)
			}
		})
	}
}

func TestListMarker_Pins(t *testing.T) {
	tests := []struct {
		line string
		want int
	}{
		{"", 0},
		{"-", 1},
		{"* a", 1},
		{"+ a", 1},
		{"1. a", 2},
		{"1) a", 2},
		{"0.", 2},
		{"9.", 2},
		{"123456789. a", 10},
		{"1234567890. a", 0},
		{". a", 0},
		{"1", 0},
		{"12x", 0},
		{"a", 0},
	}

	for _, tt := range tests {
		if got := listMarker([]byte(tt.line)); got != tt.want {
			t.Errorf("listMarker(%q) = %d, want %d", tt.line, got, tt.want)
		}
	}
}

func TestListContentColumn_Pins(t *testing.T) {
	tests := []struct {
		line  string
		start int
		want  int
	}{
		{"- a", 0, 2},
		{"-", 0, 2},
		{"-", 3, 5},
		{"-\ta", 0, 4},
		{"-    a", 0, 5},
		{"-     a", 0, 2},
		{"- - -", 0, 0},
		{"-a", 0, 0},
		{"a", 0, 0},
	}

	for _, tt := range tests {
		if got := listContentColumn([]byte(tt.line), tt.start); got != tt.want {
			t.Errorf("listContentColumn(%q, %d) = %d, want %d", tt.line, tt.start, got, tt.want)
		}
	}
}

func TestFrontmatterBounds_Pins(t *testing.T) {
	tests := []struct {
		data                      string
		fmStart, fmEnd, bodyStart int
		ok                        bool
	}{
		{"---", 0, 0, 0, false},
		{"---\na: 1\n---\r\nbody", 3, 8, 14, true},
		{"---\na: 1\n---\rbody", 3, 8, 13, true},
		{"---\na: 1\n---", 3, 8, 12, true},
	}

	for _, tt := range tests {
		fmStart, fmEnd, bodyStart, ok := frontmatterBounds([]byte(tt.data))
		if fmStart != tt.fmStart || fmEnd != tt.fmEnd || bodyStart != tt.bodyStart || ok != tt.ok {
			t.Errorf("frontmatterBounds(%q) = %d, %d, %d, %v, want %d, %d, %d, %v", tt.data,
				fmStart, fmEnd, bodyStart, ok, tt.fmStart, tt.fmEnd, tt.bodyStart, tt.ok)
		}
	}
}

func TestParse_CRLFAfterClosingDelimiter(t *testing.T) {
	item, err := Parse([]byte("---\nid: A\n---\r\nbody"), "a.md")
	if err != nil || item == nil {
		t.Fatalf("Parse() = %v, %v", item, err)
	}

	if item.Body != "body" {
		t.Errorf("Body = %q, want %q", item.Body, "body")
	}
}

func TestParse_YatDirectiveIsNotAnExtraField(t *testing.T) {
	tests := []struct {
		input string
		want  map[string]any
	}{
		{"---\nid: A\nyat: notrack\n---\n", nil},
		{"---\nid: A\nyat: notrack\nfoo: 1\n---\n", map[string]any{"foo": 1}},
	}

	for _, tt := range tests {
		item, err := Parse([]byte(tt.input), "a.md")
		if err != nil || item == nil {
			t.Fatalf("Parse(%q) = %v, %v", tt.input, item, err)
		}

		if !reflect.DeepEqual(item.Extra, tt.want) {
			t.Errorf("Parse(%q).Extra = %#v, want %#v", tt.input, item.Extra, tt.want)
		}
	}
}

func TestParseWithOptions_FrontmatterErrors(t *testing.T) {
	const (
		parsing    = "parsing frontmatter in a.md: yaml: "
		unmarshal  = parsing + "unmarshal errors:\n  "
		notMapping = "frontmatter is not a YAML mapping: a.md"
		badKey     = "runtime error: hash of unhashable type []interface {} (is a list or mapping used as a key?)"
	)

	tests := []struct {
		name string
		fm   string
		want string // "" when the file is skipped without an error
	}{
		{"unclosed list", "id: [\n", parsing + "line 2: did not find expected node content"},
		{"unclosed quote", "id: A\ntitle: \"x\n", parsing + "line 3: found unexpected end of stream"},
		{"colon in a plain value", "id: A\ntitle: a: b\n", parsing + "line 3: mapping values are not allowed in this context"},
		{"unknown anchor", "id: A\ntitle: *x\n", parsing + "unknown anchor 'x' referenced"},
		{"duplicate key", "id: A\nid: B\n", unmarshal + `line 3: mapping key "id" already defined at line 2`},
		{"text for a number", "id: A\npoints: three\n", unmarshal + "line 3: cannot unmarshal !!str `three` into int"},
		{"list for text", "id: A\ntitle: [a]\n", unmarshal + "line 3: cannot unmarshal !!seq into string"},
		{
			"two wrong types", "id: A\npoints: three\ndependencies: B\n",
			unmarshal + "line 3: cannot unmarshal !!str `three` into int\n" +
				"  line 4: cannot unmarshal !!str `B` into []string",
		},
		{"list", "- a\n", notMapping},
		{"scalar", "text\n", notMapping},
		{"ignored, wrong type", "yat: ignore\nid: A\npoints: three\n", ""},
		{"ignored, invalid status", "yat: ignore\nid: A\nstatus: bogus\n", ""},
		{"ignored, invalid YAML", "yat: ignore\nid: [\n", parsing + "line 3: did not find expected node content"},
		{
			"ignored, duplicate key", "yat: ignore\nid: A\nid: B\n",
			unmarshal + `line 4: mapping key "id" already defined at line 3`,
		},
		{"ignored, key is a list", "yat: ignore\n? [a]\n: b\n", unmarshal + "line 3: cannot unmarshal !!seq into string"},
		{"ignored, in a list", "- yat: ignore\n", notMapping},
		// yaml.v3 panics on these.
		{"list as a key, with a merge key", "id: A\n? [a]\n: b\n<<: {x: 1}\n", parsing + badKey},
		{"ignored, list as a key, with a merge key", "yat: ignore\n? [a]\n: b\n<<: {x: 1}\n", parsing + badKey},
	}

	for _, tt := range tests {
		for _, aliases := range []map[string]string{nil, {"state": "status"}} {
			t.Run(fmt.Sprintf("%s, %d aliases", tt.name, len(aliases)), func(t *testing.T) {
				item, err := ParseWithOptions([]byte("---\n"+tt.fm+"---\n"), "a.md", ParseOptions{Aliases: aliases})
				if item != nil {
					t.Fatalf("item = %+v, want nil", item)
				}

				if tt.want == "" {
					if err != nil {
						t.Fatalf("err = %v, want nil", err)
					}

					return
				}

				if err == nil {
					t.Fatal("expected an error")
				}

				if errors.Is(err, ErrNotMapping) != (tt.want == notMapping) {
					t.Errorf("errors.Is(%v, ErrNotMapping) = %v", err, errors.Is(err, ErrNotMapping))
				}

				var typeErr *yaml.TypeError
				if errors.As(err, &typeErr) != strings.HasPrefix(tt.want, unmarshal) {
					t.Errorf("errors.As(%v, *yaml.TypeError) = %v", err, typeErr != nil)
				}

				if err.Error() != tt.want {
					t.Errorf("err = %q, want %q", err, tt.want)
				}
			})
		}
	}
}

func TestParseWithOptions_RenamedKeyKeepsItsLine(t *testing.T) {
	opts := ParseOptions{Aliases: map[string]string{"state": "status"}}
	want := "parsing frontmatter in a.md: yaml: unmarshal errors:\n" +
		`  line 5: mapping key "status" already defined at line 4`

	_, err := ParseWithOptions([]byte("---\nid: A\nx: &s state\n*s : todo\nstate: done\n---\n"), "a.md", opts)
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestParseWithOptions_IdentityAliasOwnsItsField(t *testing.T) {
	opts := ParseOptions{Aliases: map[string]string{"status": "status", "state": "status"}}

	item, err := ParseWithOptions([]byte("---\nid: A\nstatus: todo\nstate: done\n---\n"), "a.md", opts)
	if err != nil || item == nil {
		t.Fatalf("ParseWithOptions() = %v, %v", item, err)
	}

	if item.Status != StatusTodo || item.StatusKey != statusField {
		t.Errorf("Status, StatusKey = %q, %q, want todo, status", item.Status, item.StatusKey)
	}

	if want := map[string]any{"state": "done"}; !reflect.DeepEqual(item.Extra, want) {
		t.Errorf("Extra = %#v, want %#v", item.Extra, want)
	}
}
