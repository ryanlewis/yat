package graph

import (
	"testing"

	"github.com/ryanlewis/yat/internal/item"
)

// Items that only depend on a cycle, or sit between two cycles, are not part
// of one and must not be named in the cycle error.
func TestBuild_CycleErrorNamesOnlyCycleMembers(t *testing.T) {
	tests := []struct {
		name  string
		items []*item.Item
		want  string
	}{
		{
			name: "downstream of a two-node cycle",
			items: []*item.Item{
				{ID: "a", Dependencies: []string{"b"}},
				{ID: "b", Dependencies: []string{"a"}},
				{ID: "z", Dependencies: []string{"a"}},
				{ID: "z2", Dependencies: []string{"z"}},
			},
			want: "dependency cycle detected involving: a, b",
		},
		{
			name: "self-loop with a dependent",
			items: []*item.Item{
				{ID: "s", Dependencies: []string{"s"}},
				{ID: "t", Dependencies: []string{"s"}},
			},
			want: "dependency cycle detected involving: s",
		},
		{
			name: "between two cycles",
			items: []*item.Item{
				{ID: "a", Dependencies: []string{"b"}},
				{ID: "b", Dependencies: []string{"a"}},
				{ID: "m", Dependencies: []string{"a"}},
				{ID: "c", Dependencies: []string{"d", "m"}},
				{ID: "d", Dependencies: []string{"c"}},
			},
			want: "dependency cycle detected involving: a, b, c, d",
		},
		{
			name: "two separate cycles",
			items: []*item.Item{
				{ID: "a", Dependencies: []string{"b"}},
				{ID: "b", Dependencies: []string{"a"}},
				{ID: "c", Dependencies: []string{"d"}},
				{ID: "d", Dependencies: []string{"c"}},
				{ID: "e"},
			},
			want: "dependency cycle detected involving: a, b, c, d",
		},
		{
			name: "five-node cycle",
			items: []*item.Item{
				{ID: "a", Dependencies: []string{"e"}},
				{ID: "b", Dependencies: []string{"a"}},
				{ID: "c", Dependencies: []string{"b"}},
				{ID: "d", Dependencies: []string{"c"}},
				{ID: "e", Dependencies: []string{"d"}},
			},
			want: "dependency cycle detected involving: a, b, c, d, e",
		},
		{
			name: "members list an item off the cycle first",
			items: []*item.Item{
				{ID: "root"},
				{ID: "a", Dependencies: []string{"root", "b"}},
				{ID: "b", Dependencies: []string{"root", "a"}},
			},
			want: "dependency cycle detected involving: a, b",
		},
		{
			name: "done items",
			items: []*item.Item{
				{ID: "a", Status: item.StatusDone, Dependencies: []string{"b"}},
				{ID: "b", Status: item.StatusDone, Dependencies: []string{"a"}},
			},
			want: "dependency cycle detected involving: a, b",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The search starts from a random item, so build more than once.
			for range orderBuilds {
				if _, err := Build(tt.items); err == nil || err.Error() != tt.want {
					t.Fatalf("Build error = %v, want %s", err, tt.want)
				}
			}
		})
	}
}
