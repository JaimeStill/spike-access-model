package data

import (
	"context"
	"slices"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
)

// Read runs a projection's collection read as the request addressed it:
// continued past a cursor a previous page returned when the query names
// one, and by page number otherwise. A filter with no operator is equality
// for one value and membership for several; a bracketed operator is the
// library's operator of the same name. Every refusal of the query, such as
// an unknown field, a value the field's type cannot read, a like filter on
// a field that is not text, or a cursor another read issued, is the
// request's error: a *web.QueryError or one that unwraps to
// query.ErrDirectives. args binds the parameters of the projection's base,
// which no part of the query can reach.
func Read[T any](ctx context.Context, s sqlate.Session, p query.Projection[T], q web.Query, args query.Args) (query.Collection[T], error) {
	d, err := directives(p.Statement().Fields(), q)
	if err != nil {
		return query.Collection[T]{}, err
	}
	if q.Cursor != "" {
		return p.Continue(ctx, s, d, query.Cursor(q.Cursor), q.Size, args)
	}
	return p.List(ctx, s, d, query.Page{Number: q.Page, Size: q.Size}, args)
}

// Paging reports a collection read's outcome in the envelope's terms: the
// total (nil for query.NoTotal, an empty page past the first), whether a
// further page exists, and the cursor to it.
func Paging[T any](c query.Collection[T]) web.Paging {
	p := web.Paging{More: c.More, Next: string(c.Next)}
	if c.Total != query.NoTotal {
		p.Total = new(c.Total)
	}
	return p
}

func directives(fields []query.Field, q web.Query) (query.Directives, error) {
	var d query.Directives
	for _, s := range q.Sort {
		d.Sort = append(d.Sort, query.Sort{Field: s.Field, Descending: s.Descending})
	}
	for _, f := range q.Filters {
		if query.Op(f.Op) == query.OpLike && !matchesText(fields, f.Field) {
			return d, &web.QueryError{Param: f.Field + "[" + f.Op + "]", Value: f.Values[0], Reason: "like applies to a text field"}
		}
		d.Filters = append(d.Filters, filters(f)...)
	}
	return d, nil
}

func matchesText(fields []query.Field, name string) bool {
	i := slices.IndexFunc(fields, func(f query.Field) bool { return f.Name == name })
	return i < 0 || fields[i].Type == "text"
}

func filters(f web.Filter) []query.Filter {
	op := query.Op(f.Op)
	if f.Op == "" {
		op = query.OpEq
		if len(f.Values) > 1 {
			op = query.OpIn
		}
	}
	switch op {
	case query.OpIn:
		values := make([]any, len(f.Values))
		for i, v := range f.Values {
			values[i] = v
		}
		return []query.Filter{{Field: f.Field, Op: op, Value: values}}
	case query.OpIsNull, query.OpIsNotNull:
		return []query.Filter{{Field: f.Field, Op: op}}
	}
	out := make([]query.Filter, len(f.Values))
	for i, v := range f.Values {
		out[i] = query.Filter{Field: f.Field, Op: op, Value: v}
	}
	return out
}
