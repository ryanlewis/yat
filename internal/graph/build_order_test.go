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

// setMixedStatuses gives the TK items done, in-progress and todo in turn and
// returns, in sorted order, the IDs left todo and the IDs left not done.
func setMixedStatuses(items []*item.Item) (todo, open []string) {
	statuses := []item.Status{item.StatusDone, item.StatusInProgress, item.StatusTodo}

	for n, i := range items[1:] {
		i.Status = statuses[n%len(statuses)]

		if i.Status == item.StatusTodo {
			todo = append(todo, i.ID)
		}

		if i.Status != item.StatusDone {
			open = append(open, i.ID)
		}
	}

	slices.Sort(todo)
	slices.Sort(open)

	return todo, open
}

func TestReady_MixedStatuses(t *testing.T) {
	items := descendingItems()
	items[0].Status = item.StatusDone
	todo, open := setMixedStatuses(items)
	isActive := func(s item.Status) bool { return s == item.StatusInProgress }

	for range orderBuilds {
		g, err := Build(items, WithIsActive(isActive))
		if err != nil {
			t.Fatalf("Build: %v", err)
		}

		if got := idsOf(g.Ready()); !slices.Equal(got, todo) {
			t.Fatalf("Ready() = %v, want %v", got, todo)
		}

		if got := idsOf(g.ReadyAll()); !slices.Equal(got, open) {
			t.Fatalf("ReadyAll() = %v, want %v", got, open)
		}
	}
}

func TestBlocked_MixedStatuses(t *testing.T) {
	items := descendingItems("root", "alt")
	_, open := setMixedStatuses(items)
	items = append(items, &item.Item{ID: "alt"})

	for range orderBuilds {
		g := mustBuild(t, items)

		if got := idsOf(g.Blocked()); !slices.Equal(got, open) {
			t.Fatalf("Blocked() = %v, want %v", got, open)
		}

		// Every open item still waits on alt.
		if got := idsOf(g.StillBlocked("root")); !slices.Equal(got, open) {
			t.Fatalf("StillBlocked(root) = %v, want %v", got, open)
		}
	}
}

func TestTopologicalLayers_SortsEachLayer(t *testing.T) {
	items := descendingItems("root")

	want := make([]string, 0, orderItems)
	for _, i := range items[1:] {
		want = append(want, i.ID)
	}

	slices.Sort(want)

	if _, got := mustBuild(t, items).DeepestLayer(); !slices.Equal(got, want) {
		t.Errorf("DeepestLayer() = %v, want %v", got, want)
	}
}
