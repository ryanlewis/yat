// Package graph builds and queries a dependency graph from items.
package graph

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/ryanlewis/yat/internal/item"
)

// ErrUnknownDependency is wrapped by the error Build returns when an item
// depends on an id no item has.
var ErrUnknownDependency = errors.New("unknown dependency")

// Graph holds the dependency relationships between items.
type Graph struct {
	items      map[string]*item.Item
	forward    map[string][]string // item -> its dependencies
	reverse    map[string][]string // item -> items that depend on it
	isDone     func(item.Status) bool
	isActive   func(item.Status) bool // optional; when set, Ready excludes active items
	phaseOrder []string               // explicit phase ordering from config; nil = lexicographic
}

// Edge represents a dependency relationship.
type Edge struct {
	From string // dependency
	To   string // dependent
}

// Item returns the item with the given ID.
func (g *Graph) Item(id string) (*item.Item, bool) {
	i, ok := g.items[id]
	return i, ok
}

// DependenciesOf returns the IDs of items the given item depends on, each listed once.
func (g *Graph) DependenciesOf(id string) []string {
	deps := g.forward[id]
	if deps == nil {
		return nil
	}

	out := make([]string, len(deps))
	copy(out, deps)

	return out
}

// DependentsOf returns the IDs of items that depend on the given item, in the
// order the items were passed to Build.
func (g *Graph) DependentsOf(id string) []string {
	deps := g.reverse[id]
	if deps == nil {
		return nil
	}

	out := make([]string, len(deps))
	copy(out, deps)

	return out
}

// Edges returns all dependency edges, sorted for stable output.
func (g *Graph) Edges() []Edge {
	var edges []Edge

	for id, deps := range g.forward {
		for _, dep := range deps {
			edges = append(edges, Edge{From: dep, To: id})
		}
	}

	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}

		return edges[i].To < edges[j].To
	})

	return edges
}

// BuildOption configures optional behavior of Build.
type BuildOption func(*Graph)

// WithIsDone sets a custom function to determine if an item's status means "done".
// A nil function is ignored, preserving the default.
func WithIsDone(fn func(item.Status) bool) BuildOption {
	return func(g *Graph) {
		if fn != nil {
			g.isDone = fn
		}
	}
}

// WithIsActive sets a function to determine if an item's status means "active/in-progress".
// When set, Ready excludes active items so it only returns items not yet started.
func WithIsActive(fn func(item.Status) bool) BuildOption {
	return func(g *Graph) {
		if fn != nil {
			g.isActive = fn
		}
	}
}

// WithPhaseOrder sets an explicit phase ordering for ActivePhase.
// When set, the active phase is the first entry with incomplete items
// instead of the lexicographically earliest.
func WithPhaseOrder(phases []string) BuildOption {
	return func(g *Graph) { g.phaseOrder = phases }
}

// Build constructs a dependency graph from a slice of items.
// Defaults to checking for item.StatusDone; use WithIsDone to override.
// Returns an error if any item references a dependency ID that does not exist,
// naming the first such item in the order given.
func Build(items []*item.Item, opts ...BuildOption) (*Graph, error) {
	g := &Graph{
		items:   make(map[string]*item.Item, len(items)),
		forward: make(map[string][]string, len(items)),
		reverse: make(map[string][]string, len(items)),
		isDone:  func(s item.Status) bool { return s == item.StatusDone },
	}

	for _, opt := range opts {
		opt(g)
	}

	ids := make([]string, 0, len(items)) // each ID once, in input order

	for _, i := range items {
		if _, seen := g.items[i.ID]; !seen {
			ids = append(ids, i.ID)
		}

		g.items[i.ID] = i
		g.forward[i.ID] = uniqueDeps(i.Dependencies)
	}

	for _, id := range ids {
		for _, dep := range g.forward[id] {
			if _, ok := g.items[dep]; !ok {
				return nil, fmt.Errorf("item %s has %w %q", id, ErrUnknownDependency, dep)
			}

			g.reverse[dep] = append(g.reverse[dep], id)
		}
	}

	if err := g.detectCycles(); err != nil {
		return nil, err
	}

	return g, nil
}

// uniqueDeps returns deps with repeated IDs removed, keeping first-seen order,
// so a dependency listed twice does not produce duplicate edges.
func uniqueDeps(deps []string) []string {
	seen := make(map[string]bool, len(deps))
	out := make([]string, 0, len(deps))

	for _, d := range deps {
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}

	return out
}

// detectCycles verifies all nodes appear in the topological sort.
// Nodes left out are on a cycle or depend on one; the error names only the
// ones on a cycle.
func (g *Graph) detectCycles() error {
	layers := g.TopologicalLayers()

	var visited int
	for _, layer := range layers {
		visited += len(layer)
	}

	if visited == len(g.items) {
		return nil
	}

	inLayer := make(map[string]bool, visited)
	for _, layer := range layers {
		for _, id := range layer {
			inLayer[id] = true
		}
	}

	var cyclic []string
	for id := range g.onCycle(inLayer) {
		cyclic = append(cyclic, id)
	}

	sort.Strings(cyclic)

	return fmt.Errorf("dependency cycle detected involving: %s", strings.Join(cyclic, ", "))
}

// onCycle returns the items, outside sorted, that lie on a dependency cycle.
func (g *Graph) onCycle(sorted map[string]bool) map[string]bool {
	t := &tarjan{
		g:       g,
		sorted:  sorted,
		index:   make(map[string]int),
		low:     make(map[string]int),
		onStack: make(map[string]bool),
		cyclic:  make(map[string]bool),
	}

	for id := range g.items {
		if _, seen := t.index[id]; !seen && !sorted[id] {
			t.visit(id)
		}
	}

	return t.cyclic
}

// tarjan finds strongly connected components among the items outside sorted
// (Tarjan's algorithm). An item is on a cycle when its component has two or
// more items, or when it depends on itself.
type tarjan struct {
	g       *Graph
	sorted  map[string]bool
	index   map[string]int
	low     map[string]int
	onStack map[string]bool
	stack   []string
	cyclic  map[string]bool
}

func (t *tarjan) visit(id string) {
	t.index[id], t.low[id] = len(t.index), len(t.index)
	t.stack = append(t.stack, id)
	t.onStack[id] = true

	for _, dep := range t.g.forward[id] {
		if t.sorted[dep] {
			continue
		}

		if _, seen := t.index[dep]; !seen {
			t.visit(dep)
			t.low[id] = min(t.low[id], t.low[dep])
		} else if t.onStack[dep] {
			t.low[id] = min(t.low[id], t.index[dep])
		}
	}

	if t.low[id] == t.index[id] {
		t.popComponent(id)
	}
}

// popComponent pops the component rooted at id off the stack and records its
// members that are on a cycle.
func (t *tarjan) popComponent(id string) {
	start := len(t.stack) - 1
	for t.stack[start] != id {
		start--
	}

	component := t.stack[start:]
	t.stack = t.stack[:start]

	for _, member := range component {
		t.onStack[member] = false

		if len(component) > 1 || slices.Contains(t.g.forward[member], member) {
			t.cyclic[member] = true
		}
	}
}

// Ready returns items not yet started whose dependencies are all done.
// When isActive is configured via WithIsActive, active (in-progress) items are
// excluded so that only initial/todo items appear. Without WithIsActive, Ready
// behaves like ReadyAll. Results are sorted by: phase match, priority, critical
// path depth (descending), unblock impact (descending), then ID.
func (g *Graph) Ready() []*item.Item {
	return g.readyItems(false)
}

// ReadyAll returns all non-done items whose dependencies are all done,
// including items that are already in progress.
func (g *Graph) ReadyAll() []*item.Item {
	return g.readyItems(true)
}

func (g *Graph) readyItems(includeActive bool) []*item.Item {
	ready := g.readyCandidates(includeActive)
	if len(ready) <= 1 {
		return ready
	}

	g.sortReady(ready)

	return ready
}

// readyCandidates returns the non-done items whose dependencies are all done,
// leaving out active items unless includeActive is set.
func (g *Graph) readyCandidates(includeActive bool) []*item.Item {
	var ready []*item.Item

	for _, i := range g.items {
		if g.isDone(i.Status) {
			continue
		}

		if !includeActive && g.isActive != nil && g.isActive(i.Status) {
			continue
		}

		if g.AllDepsDone(i.ID) {
			ready = append(ready, i)
		}
	}

	return ready
}

// readyKey holds the sort keys for one ready item, computed once per item
// rather than on every comparison.
type readyKey struct {
	item     *item.Item
	phase    int
	priority int
	depth    int
	unblocks int
}

// sortReady sorts ready items in place by phase match, priority, critical
// path depth (descending), unblock impact (descending), then ID.
func (g *Graph) sortReady(ready []*item.Item) {
	activePhase := g.ActivePhase()
	depths := g.criticalDepthMap()

	keys := make([]readyKey, len(ready))
	for n, i := range ready {
		keys[n] = readyKey{
			item:     i,
			phase:    phaseRank(i.Phase, activePhase),
			priority: item.PriorityRank(i.Priority),
			depth:    depths[i.ID],
			unblocks: g.countUnblockedBy(i.ID),
		}
	}

	sort.Slice(keys, func(a, b int) bool {
		return readyLess(keys[a], keys[b])
	})

	for n, k := range keys {
		ready[n] = k.item
	}
}

// readyLess reports whether a sorts before b.
func readyLess(a, b readyKey) bool {
	// 1. Phase match (active phase first, no phase neutral, wrong phase last)
	if a.phase != b.phase {
		return a.phase < b.phase
	}

	// 2. Priority
	if a.priority != b.priority {
		return a.priority < b.priority
	}

	// 3. Critical path depth (deeper chain = more important)
	if a.depth != b.depth {
		return a.depth > b.depth
	}

	// 4. Unblock impact (more immediate unblocks = more important)
	if a.unblocks != b.unblocks {
		return a.unblocks > b.unblocks
	}

	// 5. ID tiebreaker
	return a.item.ID < b.item.ID
}

// phaseRank returns a sort rank for an item's phase relative to the active phase.
// 0 = matches active phase, 1 = no phase set (neutral), 2 = wrong phase.
func phaseRank(itemPhase, activePhase string) int {
	if activePhase == "" {
		return 1
	}

	if itemPhase == activePhase {
		return 0
	}

	if itemPhase == "" {
		return 1
	}

	return 2
}

// Blocked returns items where status != done and at least one dependency is not done.
func (g *Graph) Blocked() []*item.Item {
	var blocked []*item.Item

	for _, i := range g.items {
		if g.isDone(i.Status) {
			continue
		}

		if !g.AllDepsDone(i.ID) {
			blocked = append(blocked, i)
		}
	}

	sort.Slice(blocked, func(a, b int) bool {
		return blocked[a].ID < blocked[b].ID
	})

	return blocked
}

// WaitingOn returns the IDs of dependencies that are not yet done for the given item.
func (g *Graph) WaitingOn(id string) []string {
	var waiting []string

	for _, dep := range g.forward[id] {
		i, ok := g.items[dep]
		if !ok || !g.isDone(i.Status) {
			waiting = append(waiting, dep)
		}
	}

	sort.Strings(waiting)

	return waiting
}

// UnblockedBy returns items that would become ready if the given item were completed.
// It checks each dependent: if all of that dependent's OTHER deps are done, it's newly unblocked.
func (g *Graph) UnblockedBy(id string) []*item.Item {
	return g.partitionDependents(id, true)
}

// StillBlocked returns items that are partially unblocked by completing the given item
// but still have other incomplete dependencies. These are items that depend on id
// but won't become ready when id is completed.
func (g *Graph) StillBlocked(id string) []*item.Item {
	return g.partitionDependents(id, false)
}

// partitionDependents returns dependents of id filtered by whether all their other
// deps are done (wantReady=true) or not (wantReady=false).
func (g *Graph) partitionDependents(id string, wantReady bool) []*item.Item {
	var result []*item.Item

	for _, depID := range g.reverse[id] {
		dep, allOthersDone, ok := g.dependentState(id, depID)
		if ok && allOthersDone == wantReady {
			result = append(result, dep)
		}
	}

	sort.Slice(result, func(a, b int) bool {
		return result[a].ID < result[b].ID
	})

	return result
}

// countUnblockedBy returns len(UnblockedBy(id)) without building or sorting a slice.
func (g *Graph) countUnblockedBy(id string) int {
	n := 0

	for _, depID := range g.reverse[id] {
		if _, allOthersDone, ok := g.dependentState(id, depID); ok && allOthersDone {
			n++
		}
	}

	return n
}

// dependentState looks up depID, a dependent of id. ok is false when it is missing or done.
// allOthersDone reports whether every dependency of depID other than id is done.
func (g *Graph) dependentState(id, depID string) (dep *item.Item, allOthersDone, ok bool) {
	dep, found := g.items[depID]
	if !found || g.isDone(dep.Status) {
		return nil, false, false
	}

	for _, otherDep := range g.forward[depID] {
		if otherDep == id {
			continue
		}

		other, exists := g.items[otherDep]
		if !exists || !g.isDone(other.Status) {
			return dep, false, true
		}
	}

	return dep, true, true
}

// TopologicalLayers returns items grouped into layers using Kahn's algorithm.
// Layer 0 has no dependencies, layer 1 depends only on layer 0 items, etc.
func (g *Graph) TopologicalLayers() [][]string {
	inDegree, current := g.computeInDegree()

	layers := make([][]string, 0, len(g.items))

	for len(current) > 0 {
		layers = append(layers, current)

		var next []string

		for _, id := range current {
			for _, depID := range g.reverse[id] {
				inDegree[depID]--

				if inDegree[depID] == 0 {
					next = append(next, depID)
				}
			}
		}

		sort.Strings(next)
		current = next
	}

	return layers
}

// computeInDegree calculates the in-degree for each node and returns the initial
// set of nodes with no dependencies (roots).
func (g *Graph) computeInDegree() (inDegree map[string]int, roots []string) {
	inDegree = make(map[string]int, len(g.items))
	for id := range g.items {
		inDegree[id] = 0
	}

	for id, deps := range g.forward {
		if _, ok := g.items[id]; !ok {
			continue
		}

		inDegree[id] += len(deps)
	}

	for id, deg := range inDegree {
		if deg == 0 {
			roots = append(roots, id)
		}
	}

	sort.Strings(roots)

	return inDegree, roots
}

// ActivePhase returns the first phase that still has at least one non-done item.
// If a phase order was configured via WithPhaseOrder, it uses that order.
// Otherwise it falls back to lexicographic order.
// Returns "" if no items have a phase set or all phased items are done.
func (g *Graph) ActivePhase() string {
	incomplete := make(map[string]struct{})

	for _, it := range g.items {
		if it.Phase != "" && !g.isDone(it.Status) {
			incomplete[it.Phase] = struct{}{}
		}
	}

	if len(incomplete) == 0 {
		return ""
	}

	// Use explicit order if configured.
	if len(g.phaseOrder) > 0 {
		for _, p := range g.phaseOrder {
			if _, ok := incomplete[p]; ok {
				return p
			}
		}

		return ""
	}

	// Fall back to lexicographic order.
	phases := make([]string, 0, len(incomplete))
	for p := range incomplete {
		phases = append(phases, p)
	}

	sort.Strings(phases)

	return phases[0]
}

// DeepestLayer returns the last layer index and the items in it.
func (g *Graph) DeepestLayer() (depth int, items []string) {
	layers := g.TopologicalLayers()
	if len(layers) == 0 {
		return 0, nil
	}

	last := len(layers) - 1

	return last, layers[last]
}

// criticalDepthMap computes, for each non-done item, the longest chain of
// non-done transitive dependents below it. Leaf items (no non-done dependents)
// have depth 0.
func (g *Graph) criticalDepthMap() map[string]int {
	layers := g.TopologicalLayers()
	depth := make(map[string]int, len(g.items))

	for i := len(layers) - 1; i >= 0; i-- {
		for _, id := range layers[i] {
			if g.isDone(g.items[id].Status) {
				continue
			}

			maxChild := 0

			for _, depID := range g.reverse[id] {
				dep, ok := g.items[depID]
				if !ok || g.isDone(dep.Status) {
					continue
				}

				if depth[depID]+1 > maxChild {
					maxChild = depth[depID] + 1
				}
			}

			depth[id] = maxChild
		}
	}

	return depth
}

// AllDepsDone reports whether all dependencies of the given item are done.
func (g *Graph) AllDepsDone(id string) bool {
	for _, dep := range g.forward[id] {
		i, ok := g.items[dep]
		if !ok || !g.isDone(i.Status) {
			return false
		}
	}

	return true
}
