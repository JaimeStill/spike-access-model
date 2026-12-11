package document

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

const documents = "/api/documents"

// Commands builds the document command, whose subcommands each send one
// request through client. The reads print the service's JSON, and create
// and rename print one line naming the document and its version. Rename
// takes the version from the user and never reads it, so the service
// refuses a stale one. The label command's add and remove print one line
// naming the label and the document; the service refuses a label the
// document already includes, or one it does not include.
func Commands(client *graph.Node[*api.Client]) []*cli.Command {
	document := &cli.Command{Name: "document", Summary: "List, read, create, rename, and label documents"}
	label := &cli.Command{Name: "label", Summary: "List, add, and remove a document's labels"}
	label.Add(
		labelListCommand(client),
		labelAddCommand(client),
		labelRemoveCommand(client),
	)
	document.Add(
		listCommand(client),
		getCommand(client),
		createCommand(client),
		renameCommand(client),
		label,
	)
	return []*cli.Command{document}
}

func listCommand(client *graph.Node[*api.Client]) *cli.Command {
	var (
		flags input.ReadFlags
		units []string
		query url.Values
	)
	cmd := &cli.Command{
		Name:    "list",
		Summary: "List documents, one page at a time, with the total",
		Args:    cli.NoArgs,
		Validate: func(inv *cli.Invocation) (err error) {
			if query, err = flags.Query(inv); err != nil {
				return err
			}
			for _, unit := range units {
				id, err := input.ID("--unit", unit)
				if err != nil {
					return err
				}
				query.Add("unit_id", id.String())
			}
			return nil
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			page, err := inv.Get(client).Get(ctx, documents, query)
			if err != nil {
				return err
			}
			return output.JSON(inv.Stdout, page)
		},
	}
	flags.Bind(cmd)
	cmd.Flags().Var(cli.StringsValue(&units, nil), "unit", "show only documents in the unit with this `id`, not in the units below it")
	return cmd.Use(client)
}

func getCommand(client *graph.Node[*api.Client]) *cli.Command {
	var id uuid.UUID
	cmd := &cli.Command{
		Name:     "get",
		Summary:  "Read one document",
		Synopsis: "<id>",
		Args:     cli.ExactArgs(1),
		Validate: func(inv *cli.Invocation) (err error) {
			id, err = input.ID("<id>", inv.Args[0])
			return err
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			document, err := inv.Get(client).Get(ctx, documents+"/"+id.String(), nil)
			if err != nil {
				return err
			}
			return output.JSON(inv.Stdout, document)
		},
	}
	return cmd.Use(client)
}

func createCommand(client *graph.Node[*api.Client]) *cli.Command {
	var (
		unit, title string
		body        CreateDocument
	)
	cmd := &cli.Command{
		Name:    "create",
		Summary: "Create a document in a unit",
		Args:    cli.NoArgs,
		Validate: func(*cli.Invocation) error {
			id, err := input.ID("--unit", unit)
			if err != nil {
				return err
			}
			body = CreateDocument{UnitID: id, Title: title}
			return input.Text("--title", title)
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			created, err := inv.Get(client).Create(ctx, documents, body)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(inv.Stdout, "created document %s at version %d\n", created.ID, created.Version)
			return err
		},
	}
	fs := cmd.Flags()
	fs.StringVar(&unit, "unit", "", "the `id` of the unit to create it in")
	fs.StringVar(&title, "title", "", "the document's title")
	cmd.Require("unit", "title")
	return cmd.Use(client)
}

func renameCommand(client *graph.Node[*api.Client]) *cli.Command {
	var (
		id      uuid.UUID
		version int64
		title   string
	)
	cmd := &cli.Command{
		Name:     "rename",
		Summary:  "Replace a document's title, if it is still at the version given",
		Synopsis: "<id>",
		Args:     cli.ExactArgs(1),
		Validate: func(inv *cli.Invocation) (err error) {
			if id, err = input.ID("<id>", inv.Args[0]); err != nil {
				return err
			}
			return input.Text("--title", title)
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			renamed, err := inv.Get(client).Replace(ctx, documents+"/"+id.String(), version, RenameDocument{Title: title})
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(inv.Stdout, "renamed document %s, now at version %d\n", renamed.ID, renamed.Version)
			return err
		},
	}
	fs := cmd.Flags()
	fs.Int64Var(&version, "version", 0, "the document's current version, as get or list shows it")
	fs.StringVar(&title, "title", "", "the new title")
	cmd.Require("version", "title")
	return cmd.Use(client)
}

func labels(id uuid.UUID) string {
	return documents + "/" + id.String() + "/labels"
}

func labelListCommand(client *graph.Node[*api.Client]) *cli.Command {
	var id uuid.UUID
	cmd := &cli.Command{
		Name:     "list",
		Summary:  "List a document's labels, each with its set and the set's mode",
		Synopsis: "<id>",
		Args:     cli.ExactArgs(1),
		Validate: func(inv *cli.Invocation) (err error) {
			id, err = input.ID("<id>", inv.Args[0])
			return err
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			list, err := inv.Get(client).Get(ctx, labels(id), nil)
			if err != nil {
				return err
			}
			return output.JSON(inv.Stdout, list)
		},
	}
	return cmd.Use(client)
}

func labelAddCommand(client *graph.Node[*api.Client]) *cli.Command {
	return labelChangeCommand(client, "add", "Put a label on a document", "added label %[2]q to document %[1]s\n",
		(*api.Client).Put)
}

func labelRemoveCommand(client *graph.Node[*api.Client]) *cli.Command {
	return labelChangeCommand(client, "remove", "Take a label off a document", "removed label %[2]q from document %[1]s\n",
		(*api.Client).Delete)
}

func labelChangeCommand(client *graph.Node[*api.Client], name, summary, line string, send func(*api.Client, context.Context, string, url.Values) error) *cli.Command {
	var (
		id    uuid.UUID
		label string
	)
	cmd := &cli.Command{
		Name:     name,
		Summary:  summary,
		Synopsis: "<id> <label>",
		Args:     cli.ExactArgs(2),
		Validate: func(inv *cli.Invocation) (err error) {
			if id, err = input.ID("<id>", inv.Args[0]); err != nil {
				return err
			}
			label = inv.Args[1]
			return input.Label("<label>", label)
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			if err := send(inv.Get(client), ctx, labels(id)+"/"+url.PathEscape(label), nil); err != nil {
				return err
			}
			_, err := fmt.Fprintf(inv.Stdout, line, id, label)
			return err
		},
	}
	return cmd.Use(client)
}
