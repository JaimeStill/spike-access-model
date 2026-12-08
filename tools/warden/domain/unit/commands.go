package unit

import (
	"context"
	"fmt"
	"net/url"
	"uuid"

	"github.com/standards-lab/go-cli-sdk"
	"github.com/standards-lab/go-core/graph"

	"github.com/JaimeStill/spike-access-model/tools/warden/api"
	"github.com/JaimeStill/spike-access-model/tools/warden/input"
	"github.com/JaimeStill/spike-access-model/tools/warden/output"
)

const units = "/api/units"

// Commands builds the unit command, whose subcommands each send one request
// through client. The reads print the service's JSON, and create prints one
// line naming the unit and its version.
func Commands(client *graph.Node[*api.Client]) []*cli.Command {
	unit := &cli.Command{Name: "unit", Summary: "List, read, and create units"}
	unit.Add(
		listCommand(client),
		getCommand(client),
		createCommand(client),
	)
	return []*cli.Command{unit}
}

func listCommand(client *graph.Node[*api.Client]) *cli.Command {
	var (
		flags input.ReadFlags
		query url.Values
	)
	cmd := &cli.Command{
		Name:    "list",
		Summary: "List units, one page at a time, with the total",
		Args:    cli.NoArgs,
		Validate: func(inv *cli.Invocation) (err error) {
			query, err = flags.Query(inv)
			return err
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			page, err := inv.Get(client).Get(ctx, units, query)
			if err != nil {
				return err
			}
			return output.JSON(inv.Stdout, page)
		},
	}
	flags.Bind(cmd)
	return cmd.Use(client)
}

func getCommand(client *graph.Node[*api.Client]) *cli.Command {
	var id uuid.UUID
	cmd := &cli.Command{
		Name:     "get",
		Summary:  "Read one unit",
		Synopsis: "<id>",
		Args:     cli.ExactArgs(1),
		Validate: func(inv *cli.Invocation) (err error) {
			id, err = input.ID("<id>", inv.Args[0])
			return err
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			unit, err := inv.Get(client).Get(ctx, units+"/"+id.String(), nil)
			if err != nil {
				return err
			}
			return output.JSON(inv.Stdout, unit)
		},
	}
	return cmd.Use(client)
}

func createCommand(client *graph.Node[*api.Client]) *cli.Command {
	var (
		parent, name string
		body         CreateUnit
	)
	cmd := &cli.Command{
		Name:    "create",
		Summary: "Create a unit, at the root or under a parent",
		Args:    cli.NoArgs,
		Validate: func(inv *cli.Invocation) error {
			body = CreateUnit{Name: name}
			if inv.Changed("parent") {
				id, err := input.ID("--parent", parent)
				if err != nil {
					return err
				}
				body.ParentID = &id
			}
			return input.Text("--name", name)
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			created, err := inv.Get(client).Create(ctx, units, body)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(inv.Stdout, "created unit %s at version %d\n", created.ID, created.Version)
			return err
		},
	}
	fs := cmd.Flags()
	fs.StringVar(&name, "name", "", "the unit's name, which no sibling has")
	fs.StringVar(&parent, "parent", "", "the `id` of the unit to create it under; a root when not given")
	cmd.Require("name")
	return cmd.Use(client)
}
