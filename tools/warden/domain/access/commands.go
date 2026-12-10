package access

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"uuid"

	"github.com/standards-lab/go-cli-sdk"
	"github.com/standards-lab/go-core/graph"

	"github.com/JaimeStill/spike-access-model/tools/warden/api"
	"github.com/JaimeStill/spike-access-model/tools/warden/input"
	"github.com/JaimeStill/spike-access-model/tools/warden/output"
)

const (
	subjects = "/api/subjects"
	grants   = "/api/grants"
)

var kinds = []string{"human", "machine", "group"}

// Commands builds the access command, whose subcommands each send one
// request through client. The lists print the service's JSON, and the
// creates print one line naming the kind and the ID the service gave the
// subject. The group member command's add and remove print one line naming
// the member and the group, and its list prints the service's JSON. Only a
// caller who manages access service-wide may create a subject or change a
// membership; the service refuses any other with 403, and lists it no
// subject and no member. The grant command's add and remove print one line
// naming the role, the subject, and the resource or the service, and its
// list prints the service's JSON. A caller who manages access on a
// resource, or above it, may change a grant on it, and one who manages
// access service-wide may change any grant; the service answers any other
// caller 404 for a grant on a resource and 403 for a service-wide one, and
// lists it only the grants on what it manages.
func Commands(client *graph.Node[*api.Client]) []*cli.Command {
	access := &cli.Command{Name: "access", Summary: "Manage who holds access: subjects and groups"}
	subject := &cli.Command{Name: "subject", Summary: "Create and list people, machines, and groups"}
	subject.Add(
		subjectCreateCommand(client),
		subjectListCommand(client),
	)
	group := &cli.Command{Name: "group", Summary: "Create and list groups, and manage their members"}
	member := &cli.Command{Name: "member", Summary: "List, add, and remove a group's members"}
	member.Add(
		memberListCommand(client),
		memberAddCommand(client),
		memberRemoveCommand(client),
	)
	group.Add(
		groupCreateCommand(client),
		groupListCommand(client),
		member,
	)
	grant := &cli.Command{Name: "grant", Summary: "Add, remove, and list grants of a role to a subject, on a resource or service-wide"}
	grant.Add(
		grantAddCommand(client),
		grantRemoveCommand(client),
		grantListCommand(client),
	)
	access.Add(subject, group, grant)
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

func members(group uuid.UUID) string {
	return subjects + "/" + group.String() + "/members"
}

func memberListCommand(client *graph.Node[*api.Client]) *cli.Command {
	var (
		flags input.ReadFlags
		group uuid.UUID
		query url.Values
	)
	cmd := &cli.Command{
		Name:     "list",
		Summary:  "List a group's direct members, one page at a time, with the total",
		Synopsis: "<group>",
		Args:     cli.ExactArgs(1),
		Validate: func(inv *cli.Invocation) (err error) {
			if group, err = input.ID("<group>", inv.Args[0]); err != nil {
				return err
			}
			query, err = flags.Query(inv)
			return err
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			page, err := inv.Get(client).Get(ctx, members(group), query)
			if err != nil {
				return err
			}
			return output.JSON(inv.Stdout, page)
		},
	}
	flags.Bind(cmd)
	return cmd.Use(client)
}

func memberAddCommand(client *graph.Node[*api.Client]) *cli.Command {
	return memberChangeCommand(client, "add", "Make a person, a machine, or a group a member of a group", "added %[2]s to group %[1]s\n",
		(*api.Client).Put)
}

func memberRemoveCommand(client *graph.Node[*api.Client]) *cli.Command {
	return memberChangeCommand(client, "remove", "Remove a member from a group", "removed %[2]s from group %[1]s\n",
		(*api.Client).Delete)
}

func memberChangeCommand(client *graph.Node[*api.Client], name, summary, line string, send func(*api.Client, context.Context, string, url.Values) error) *cli.Command {
	var group, member uuid.UUID
	cmd := &cli.Command{
		Name:     name,
		Summary:  summary,
		Synopsis: "<group> <member>",
		Args:     cli.ExactArgs(2),
		Validate: func(inv *cli.Invocation) (err error) {
			if group, err = input.ID("<group>", inv.Args[0]); err != nil {
				return err
			}
			member, err = input.ID("<member>", inv.Args[1])
			return err
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			if err := send(inv.Get(client), ctx, members(group)+"/"+member.String(), nil); err != nil {
				return err
			}
			_, err := fmt.Fprintf(inv.Stdout, line, group, member)
			return err
		},
	}
	return cmd.Use(client)
}

func grantAddCommand(client *graph.Node[*api.Client]) *cli.Command {
	return grantChangeCommand(client, "add", "Grant a role to a person, a machine, or a group, on a resource or service-wide",
		"granted %q to %s", (*api.Client).Put)
}

func grantRemoveCommand(client *graph.Node[*api.Client]) *cli.Command {
	return grantChangeCommand(client, "remove", "Take back a role granted to a subject, on a resource or service-wide",
		"revoked %q from %s", (*api.Client).Delete)
}

func grantChangeCommand(client *graph.Node[*api.Client], name, summary, line string, send func(*api.Client, context.Context, string, url.Values) error) *cli.Command {
	var (
		subject  uuid.UUID
		role     string
		resource string
		query    url.Values
		where    string
	)
	cmd := &cli.Command{
		Name:     name,
		Summary:  summary,
		Synopsis: "<subject> <role>",
		Args:     cli.ExactArgs(2),
		Validate: func(inv *cli.Invocation) (err error) {
			if subject, err = input.ID("<subject>", inv.Args[0]); err != nil {
				return err
			}
			role = inv.Args[1]
			if err := input.Role("<role>", role); err != nil {
				return err
			}
			where = "service-wide"
			if !inv.Changed("resource") {
				return nil
			}
			id, err := input.ID("--resource", resource)
			if err != nil {
				return err
			}
			query = url.Values{"resource": {id.String()}}
			where = "on " + id.String()
			return nil
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			if err := send(inv.Get(client), ctx, grants+"/"+subject.String()+"/"+url.PathEscape(role), query); err != nil {
				return err
			}
			_, err := fmt.Fprintf(inv.Stdout, line+" %s\n", role, subject, where)
			return err
		},
	}
	cmd.Flags().StringVar(&resource, "resource", "", "the `id` of the unit or document the grant is on; service-wide when not given")
	return cmd.Use(client)
}

func grantListCommand(client *graph.Node[*api.Client]) *cli.Command {
	var (
		flags input.ReadFlags
		query url.Values
	)
	cmd := &cli.Command{
		Name:    "list",
		Summary: "List the grants on what the caller manages, one page at a time, with the total",
		Args:    cli.NoArgs,
		Validate: func(inv *cli.Invocation) (err error) {
			query, err = flags.Query(inv)
			return err
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			page, err := inv.Get(client).Get(ctx, grants, query)
			if err != nil {
				return err
			}
			return output.JSON(inv.Stdout, page)
		},
	}
	flags.Bind(cmd)
	return cmd.Use(client)
}
