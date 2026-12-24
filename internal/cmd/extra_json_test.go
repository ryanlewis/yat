package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// show and next --json print extra fields JSON has no form for: numbers that are
// not finite, and mapping keys that are neither text nor whole numbers.
func TestExtraJSON(t *testing.T) {
	tests := []struct {
		yaml string
		want string
	}{
		{".nan", `".nan"`},
		{".inf", `".inf"`},
		{"-.Inf", `"-.inf"`},
		{"[1, .nan, {a: -.inf}]", `[1,".nan",{"a":"-.inf"}]`},
		{"{a: {b: [.inf]}}", `{"a":{"b":[".inf"]}}`},
		{"{1: .nan, b: c}", `{"1":".nan","b":"c"}`},
		{"{.nan: a, .inf: b, -.inf: c}", `{"-.inf":"c",".inf":"b",".nan":"a"}`},
		{"{1.5: a, true: b, ~: c}", `{"1.5":"a","null":"c","true":"b"}`},

		// These print as they always have.
		{"{10: a, 9: b, x: c}", `{"10":"a","9":"b","x":"c"}`},
		{"{2020-01-01: a}", `{"2020-01-01T00:00:00Z":"a"}`},
		{"[[], {}, ~, 1.0, 1e300, 18446744073709551615]", `[[],{},null,1,1e+300,18446744073709551615]`},
		{`"<a>&"`, `"\u003ca\u003e\u0026"`},
		{`".nan"`, `".nan"`},
		{`{0x1: a, "1": a}`, `{"1":"a","1":"a"}`}, // the same value, as their order varies
	}

	for _, tt := range tests {
		for _, c := range []interface{ Run(*RunContext) error }{&ShowCmd{ID: "A"}, &NextCmd{}} {
			t.Run(fmt.Sprintf("%T %s", c, tt.yaml), func(t *testing.T) {
				dir := t.TempDir()
				writeItemFile(t, dir, "a.md", "---\nid: A\nx: "+tt.yaml+"\n---\n")
				rc, buf := newAddContext(t, dir, defaultConfig(), true)
				before := fmt.Sprintf("%#v", rc.Items[0].Extra)

				if err := c.Run(rc); err != nil {
					t.Fatalf("Run: %v", err)
				}

				var out struct {
					Extra map[string]json.RawMessage `json:"extra"`
				}
				if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
					t.Fatalf("invalid JSON: %v\n%s", err, buf)
				}

				var got bytes.Buffer
				if err := json.Compact(&got, out.Extra["x"]); err != nil {
					t.Fatal(err)
				}

				if got.String() != tt.want {
					t.Errorf("extra.x = %s, want %s", got.String(), tt.want)
				}

				if after := fmt.Sprintf("%#v", rc.Items[0].Extra); after != before {
					t.Errorf("the item's extra fields changed from %s to %s", before, after)
				}
			})
		}
	}
}

// Two keys that would print under one name fail the command, as one of the
// values would be lost.
func TestExtraJSON_KeysThatShareAName(t *testing.T) {
	for _, yaml := range []string{
		`{1.50: a, "1.5": b}`,
		`{~: a, "null": b}`,
		`{True: a, "true": b}`,
		`{.nan: a, .NaN: b}`,
		`{.Inf: a, ".inf": b}`,
		`{1: a, 1.0: b}`,
		`[{a: {1: a, 1.0: b}}]`,
	} {
		for _, c := range []interface{ Run(*RunContext) error }{&ShowCmd{ID: "A"}, &NextCmd{}} {
			t.Run(fmt.Sprintf("%T %s", c, yaml), func(t *testing.T) {
				dir := t.TempDir()
				writeItemFile(t, dir, "a.md", "---\nid: A\nx: "+yaml+"\n---\n")
				rc, buf := newAddContext(t, dir, defaultConfig(), true)

				if err := c.Run(rc); err == nil || !strings.Contains(err.Error(), "json: unsupported value") {
					t.Errorf("err = %v, want an unsupported value error", err)
				}

				if buf.Len() > 0 {
					t.Errorf("printed %s", buf)
				}
			})
		}
	}
}
