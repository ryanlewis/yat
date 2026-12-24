package cmd

import (
	"fmt"
	"sort"
	"strings"
)

// GraphCmd renders the dependency graph as text.
type GraphCmd struct{}

type graphEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type graphJSON struct {
	Layers [][]string  `json:"layers"`
	Edges  []graphEdge `json:"edges"`
}

// Run executes the graph command.
func (g *GraphCmd) Run(rc *RunContext) error {
	layers := rc.Graph.TopologicalLayers()

	if rc.JSON {
		graphEdges := rc.Graph.Edges()
		edges := make([]graphEdge, len(graphEdges))

		for i, e := range graphEdges {
			edges[i] = graphEdge{From: e.From, To: e.To}
		}

		return rc.writeJSON(graphJSON{
			Layers: layers,
			Edges:  edges,
		})
	}

	if len(layers) == 0 {
		rc.printf("No items found.\n")

		return nil
	}

	rc.printf("▶️ ready  🔄 active  🚫 blocked  ✅ done\n\n")

	g.renderText(rc, layers)

	return nil
}

func (g *GraphCmd) renderText(rc *RunContext, layers [][]string) {
	maxIDLen := graphMaxIDLen(layers)

	for i, layer := range layers {
		if i > 0 {
			rc.printf("\n")
		}

		rc.printf("Layer %d\n", i)

		for _, id := range layer {
			it, _ := rc.Graph.Item(id) // every id in a layer has an item
			emoji := graphStatusEmoji(string(it.Status), rc.Graph.AllDepsDone(id), rc)
			deps := rc.Graph.DependentsOf(id)
			sort.Strings(deps)

			if len(deps) > 0 {
				fmt.Fprintf(rc.Stdout, "  %s %s  → %s\n", emoji, padWidth(id, maxIDLen), strings.Join(deps, ", "))
			} else {
				fmt.Fprintf(rc.Stdout, "  %s %s\n", emoji, id)
			}
		}
	}
}

func graphMaxIDLen(layers [][]string) int {
	maxLen := 0
	for _, layer := range layers {
		for _, id := range layer {
			maxLen = max(maxLen, displayWidth(id))
		}
	}

	return maxLen
}

func graphStatusEmoji(status string, allDepsDone bool, rc *RunContext) string {
	switch {
	case rc.Statuses.IsDone(status):
		return "✅"
	case rc.Statuses.IsActive(status):
		return "🔄"
	case allDepsDone:
		return "▶️"
	default:
		return "🚫"
	}
}
