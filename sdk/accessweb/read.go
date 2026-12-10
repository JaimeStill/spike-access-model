package accessweb

import (
	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func readOf(q web.Query) access.Read {
	read := access.Read{Page: query.Page{Number: q.Page, Size: q.Size}, After: query.Cursor(q.Cursor)}
	for _, s := range q.Sort {
		read.Directives.Sort = append(read.Directives.Sort, query.Sort{Field: s.Field, Descending: s.Descending})
	}
	for _, f := range q.Filters {
		read.Directives.Filters = append(read.Directives.Filters, filters(f)...)
	}
	return read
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

func paging[T any](c query.Collection[T]) web.Paging {
	return web.Paging{Total: new(c.Total), More: c.More, Next: string(c.Next)}
}
