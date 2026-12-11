package app

import (
	"github.com/standards-lab/go-cli-sdk"

	"github.com/JaimeStill/spike-access-model/tools/warden/domain/access"
	"github.com/JaimeStill/spike-access-model/tools/warden/domain/document"
	"github.com/JaimeStill/spike-access-model/tools/warden/domain/events"
	"github.com/JaimeStill/spike-access-model/tools/warden/domain/unit"
)

func mountDomain(root *cli.Command, n *Nodes) {
	root.Add(unit.Commands(n.Client)...)
	root.Add(document.Commands(n.Client)...)
	root.Add(access.Commands(n.Client)...)
	root.Add(events.Commands(n.Client)...)
}
