package app_test

import (
	"testing"

	"github.com/standards-lab/go-cli-sdk"
	"github.com/standards-lab/go-core/graph/graphtest"

	"github.com/JaimeStill/spike-access-model/tools/warden/internal/app"
)

func TestGraph_NodesNamedByTheirFields(t *testing.T) {
	a := app.New(cli.Streams{})
	graphtest.CheckNames(t, a.Nodes())
}
