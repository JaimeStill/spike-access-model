package access

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"

	"github.com/standards-lab/go-cli-sdk"
	"github.com/standards-lab/go-core/graph"

	"github.com/JaimeStill/spike-access-model/tools/warden/api"
	"github.com/JaimeStill/spike-access-model/tools/warden/input"
	"github.com/JaimeStill/spike-access-model/tools/warden/output"
)

const subjects = "/api/subjects"

var kinds = []string{"human", "machine", "group"}

// Commands builds the access command, whose subcommands each send one
// request through client. The lists print the service's JSON, and the
// creates print one line naming the kind and the ID the service gave the
// subject. Only a caller who manages access service-wide may create a
// subject; the service refuses any other with 403, and lists it no subject.
func Commands(client *graph.Node[*api.Client]) []*cli.Command {
	access := &cli.Command{Name: "access", Summary: "Manage who holds access: subjects and groups"}
	subject := &cli.Command{Name: "subject", Summary: "Create and list people, machines, and groups"}
	subject.Add(
		subjectCreateCommand(client),
		subjectListCommand(client),
	)
	group := &cli.Command{Name: "group", Summary: "Create and list groups"}
	group.Add(
		groupCreateCommand(client),
		groupListCommand(client),
	)
	access.Add(subject, group)
	return []*cli.Command{access}
}

func validKind(what, kind string) error {
	if !slices.Contains(kinds, kind) {
		return fmt.Errorf("%s %q is not human, machine, or group", what, kind)
	}
	return nil
}

func subjectCreateCommand(client *graph.Node[*api.Client]) *cli.Command {
	var kind string
	cmd := &cli.Command{
		Name:    "create",
		Summary: "Create a person, a machine, or a group, under an ID the service gives it",
		Args:    cli.NoArgs,
		Validate: func(*cli.Invocation) error {
			return validKind("--kind", kind)
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			return create(ctx, inv, client, kind)
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "the subject's `kind`: human, machine, or group")
	cmd.Require("kind")
	return cmd.Use(client)
}

func groupCreateCommand(client *graph.Node[*api.Client]) *cli.Command {
	cmd := &cli.Command{
		Name:    "create",
		Summary: "Create a group, under an ID the service gives it",
		Args:    cli.NoArgs,
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			return create(ctx, inv, client, "group")
		},
	}
	return cmd.Use(client)
}

func create(ctx context.Context, inv *cli.Invocation, client *graph.Node[*api.Client], kind string) error {
	created, err := inv.Get(client).Create(ctx, subjects, CreateSubject{Kind: kind})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(inv.Stdout, "created %s %s\n", kind, created.ID)
	return err
}

func subjectListCommand(client *graph.Node[*api.Client]) *cli.Command {
	var (
		flags input.ReadFlags
		only  []string
		query url.Values
	)
	cmd := &cli.Command{
		Name:    "list",
		Summary: "List people, machines, and groups, one page at a time, with the total",
		Args:    cli.NoArgs,
		Validate: func(inv *cli.Invocation) (err error) {
			if query, err = flags.Query(inv); err != nil {
				return err
			}
			for _, kind := range only {
				if err := validKind("--kind", kind); err != nil {
					return err
				}
				query.Add("kind", kind)
			}
			return nil
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			return list(ctx, inv, client, query)
		},
	}
	flags.Bind(cmd)
	cmd.Flags().Var(cli.StringsValue(&only, nil), "kind", "show only subjects of this `kind`: human, machine, or group")
	return cmd.Use(client)
}

func groupListCommand(client *graph.Node[*api.Client]) *cli.Command {
	var (
		flags input.ReadFlags
		query url.Values
	)
	cmd := &cli.Command{
		Name:    "list",
		Summary: "List groups, one page at a time, with the total",
		Args:    cli.NoArgs,
		Validate: func(inv *cli.Invocation) (err error) {
			if query, err = flags.Query(inv); err != nil {
				return err
			}
			if query.Has("kind") {
				return errors.New("--filter on kind: group list lists groups alone; use subject list --kind")
			}
			query.Set("kind", "group")
			return nil
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			return list(ctx, inv, client, query)
		},
	}
	flags.Bind(cmd)
	return cmd.Use(client)
}

func list(ctx context.Context, inv *cli.Invocation, client *graph.Node[*api.Client], query url.Values) error {
	page, err := inv.Get(client).Get(ctx, subjects, query)
	if err != nil {
		return err
	}
	return output.JSON(inv.Stdout, page)
}
