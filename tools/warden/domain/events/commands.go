package events

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"

	"github.com/standards-lab/go-cli-sdk"
	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/go-core/graph"

	"github.com/JaimeStill/spike-access-model/tools/warden/api"
	"github.com/JaimeStill/spike-access-model/tools/warden/output"
)

const accessEvents = "/api/access-events"

// Commands builds the events command, which follows the service's event
// stream through client and prints each event on one line: its cursor, then
// its CloudEvents JSON document. --type, which repeats, narrows the follow
// to those types; --after resumes it after a cursor an earlier follow
// printed; and --limit ends it once it has printed that many events. The
// follow otherwise lasts until the service closes the stream or the command
// is interrupted. Only a caller who manages access service-wide may follow;
// the service refuses any other with 403, and a cursor it does not know
// with 400.
func Commands(client *graph.Node[*api.Client]) []*cli.Command {
	var (
		types []string
		after string
		limit int
		query url.Values
	)
	cmd := &cli.Command{
		Name:    "events",
		Summary: "Follow the service's events, one line each, from the oldest or after a cursor",
		Args:    cli.NoArgs,
		Validate: func(inv *cli.Invocation) error {
			query = url.Values{}
			for _, t := range types {
				if err := event.CheckType(t); err != nil {
					return fmt.Errorf("--type: %w", err)
				}
				query.Add("type", t)
			}
			if inv.Changed("after") && after == "" {
				return errors.New("--after must not be empty")
			}
			if inv.Changed("limit") && limit < 1 {
				return errors.New("--limit must be at least 1")
			}
			return nil
		},
		Run: func(ctx context.Context, inv *cli.Invocation) error {
			return follow(ctx, inv, inv.Get(client), query, after, limit)
		},
	}
	fs := cmd.Flags()
	fs.Var(cli.StringsValue(&types, nil), "type", "follow only events of this `type`, such as spike.database.reset")
	fs.StringVar(&after, "after", "", "follow from the event after this `cursor`, one a follow printed")
	fs.IntVar(&limit, "limit", 0, "the most events to print before exiting; no bound when not given")
	return []*cli.Command{cmd.Use(client)}
}

func follow(ctx context.Context, inv *cli.Invocation, client *api.Client, query url.Values, after string, limit int) error {
	stream, err := client.Follow(ctx, accessEvents, query, after)
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()
	for printed := 0; limit == 0 || printed < limit; printed++ {
		e, err := stream.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("read the event stream: %w", err)
		}
		if err := output.Event(inv.Stdout, e.ID, e.Data); err != nil {
			return fmt.Errorf("event %s: %w", e.ID, err)
		}
	}
	return nil
}
