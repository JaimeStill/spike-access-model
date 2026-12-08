package input

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/standards-lab/go-cli-sdk"
)

var pagingParameters = []string{"page", "cursor", "size", "sort"}

// ReadFlags holds the flags every list command takes: --page or --cursor,
// --size, --sort, and --filter, which repeats.
type ReadFlags struct {
	page, size   int
	cursor, sort string
	filters      []string
}

// Bind defines the flags on cmd. Giving both --page and --cursor is a usage
// error.
func (f *ReadFlags) Bind(cmd *cli.Command) {
	fs := cmd.Flags()
	fs.IntVar(&f.page, "page", 1, "the page to show, by number")
	fs.StringVar(&f.cursor, "cursor", "", "show the page after the one whose \"next\" is this `token`, with the same --sort and filters")
	fs.IntVar(&f.size, "size", 0, "the most items on a page; the service sets the default and the maximum")
	fs.StringVar(&f.sort, "sort", "", "the `fields` to sort by, separated by commas, each with a leading - to descend")
	fs.Var(cli.StringsValue(&f.filters, nil), "filter", "show only items that match, as field=value or field[op]=value, where op is eq, ne, gt, ge, lt, le, like, in, null, or notnull")
	cmd.Exclusive("page", "cursor")
}

// Query returns the query string the flags given in inv ask for. A flag not
// given sends nothing. It refuses a page or size under 1, an empty cursor or
// sort field, and a filter that has no field or value or that names a
// paging parameter. The service judges the rest.
func (f *ReadFlags) Query(inv *cli.Invocation) (url.Values, error) {
	query := url.Values{}
	if inv.Changed("page") {
		if f.page < 1 {
			return nil, errors.New("--page must be at least 1")
		}
		query.Set("page", strconv.Itoa(f.page))
	}
	if inv.Changed("cursor") {
		if f.cursor == "" {
			return nil, errors.New("--cursor must not be empty")
		}
		query.Set("cursor", f.cursor)
	}
	if inv.Changed("size") {
		if f.size < 1 {
			return nil, errors.New("--size must be at least 1")
		}
		query.Set("size", strconv.Itoa(f.size))
	}
	if inv.Changed("sort") {
		for field := range strings.SplitSeq(f.sort, ",") {
			if strings.TrimPrefix(field, "-") == "" {
				return nil, fmt.Errorf("--sort %q has an empty field", f.sort)
			}
		}
		query.Set("sort", f.sort)
	}
	for _, filter := range f.filters {
		name, value, valued := strings.Cut(filter, "=")
		if name == "" || !valued && !strings.HasSuffix(name, "]") {
			return nil, fmt.Errorf("--filter %q must be field=value, field[op]=value, or field[op]", filter)
		}
		if slices.Contains(pagingParameters, name) {
			return nil, fmt.Errorf("--filter %q names no field; use --%s", filter, name)
		}
		query.Add(name, value)
	}
	return query, nil
}
