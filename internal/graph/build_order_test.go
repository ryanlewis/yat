package graph

import (
	"fmt"
	"slices"
	"testing"

	"github.com/ryanlewis/yat/internal/item"
)

// Map iteration order is random, so these tests use many items and repeated
// builds: code that ranges over a map cannot pass by luck.
const (
	orderItems  = 50
	orderBuilds = 20
)

// descendingItems returns a root item followed by orderItems items with the
// given dependencies. IDs descend, so input order differs from sorted order.
func descendingItems(deps ...string) []*item.Item {
	items := make([]*item.Item, 0, orderItems+1)
	items = append(items, &item.Item{ID: "root"})

	for n := orderItems; n > 0; n-- {
		items = append(items, &item.Item{ID: fmt.Sprintf("TK-%03d", n), Dependencies: deps})
	}

	return items
}

func TestBuild_UnknownDependencyNamesFirstInInputOrder(t *testing.T) {
	items := descendingItems("root", "missing-z", "missing-a")
	want := `item TK-050 has unknown dependency "missing-z"`

	for range orderBuilds {
		if _, err := Build(items); err == nil || err.Error() != want {
			t.Fatalf("Build error = %v, want %s", err, want)
		}
	}
}

func TestDependentsOf_InputOrder(t *testing.T) {
	items := descendingItems("root")
	want := make([]string, 0, orderItems)

	for _, i := range items[1:] {
		want = append(want, i.ID)
	}

	for range orderBuilds {
		if got := mustBuild(t, items).DependentsOf("root"); !slices.Equal(got, want) {
			t.Fatalf("DependentsOf(root) = %v, want %v", got, want)
		}
	}
}

func TestBuild_DuplicateIDLastWins(t *testing.T) {
	last := &item.Item{ID: "A", Dependencies: []string{"Y"}}
	g := mustBuild(t, []*item.Item{
		{ID: "X"},
		{ID: "Y"},
		{ID: "A", Dependencies: []string{"X"}},
		last,
		last,
	})

	if got := g.DependentsOf("X"); got != nil {
		t.Errorf("DependentsOf(X) = %v, want nil", got)
	}

	if got := g.DependentsOf("Y"); !slices.Equal(got, []string{"A"}) {
		t.Errorf("DependentsOf(Y) = %v, want [A]", got)
	}
}
