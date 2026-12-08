package apptest

import (
	"github.com/standards-lab/go-core/graph"

	"github.com/JaimeStill/spike-access-model/tools/warden/internal/app"
)

// Builds returns the names of the nodes a's runs build, which grows as each
// Build begins a node, one whose constructor fails included. A run that
// builds nothing adds nothing. Call it before a runs, and read it between
// runs.
func Builds(a *app.App) *[]string {
	built := new([]string)
	a.Graph().Observe(func(ref graph.Ref) { *built = append(*built, ref.Name()) })
	return built
}
