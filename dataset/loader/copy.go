package loader

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/JaimeStill/spike-access-model/dataset"
)

// ErrDriver is a database whose pool isn't pgx's database/sql driver, which
// alone can copy in bulk.
var ErrDriver = errors.New("loader: the database is not reached through pgx")

type flat struct {
	table   string
	columns []string
	rows    pgx.CopyFromSource
}

func flatten[T any](table string, rows []T, columns []string, values func(T) []any) flat {
	return flat{table, columns, pgx.CopyFromSlice(len(rows), func(i int) ([]any, error) { return values(rows[i]), nil })}
}

func (p parts) flats() []flat {
	return []flat{
		flatten("access_subject", p.others, []string{"id", "kind"}, func(s dataset.Subject) []any {
			return []any{id(s.ID), string(s.Kind)}
		}),
		flatten("access_membership", p.joins, []string{"group_id", "member_id"}, func(m dataset.Membership) []any {
			return []any{id(m.GroupID), id(m.MemberID)}
		}),
		flatten("unit", p.Units, []string{"id", "parent_id", "name", "created_at", "updated_at"}, func(u dataset.Unit) []any {
			return []any{id(u.ID), nullable(u.ParentID), u.Name, u.CreatedAt, u.UpdatedAt}
		}),
		flatten("access_resource", p.Documents, []string{"id", "parent_id", "container"}, func(d dataset.Document) []any {
			return []any{id(d.ID), id(d.UnitID), false}
		}),
		flatten("document", p.Documents, []string{"id", "unit_id", "title", "created_at", "updated_at"}, func(d dataset.Document) []any {
			return []any{id(d.ID), id(d.UnitID), d.Title, d.CreatedAt, d.UpdatedAt}
		}),
		flatten("access_grant", p.Grants, []string{"subject_id", "role", "resource_id"}, func(g dataset.Grant) []any {
			return []any{id(g.SubjectID), g.Role, nullable(g.ResourceID)}
		}),
		flatten("access_subject_label", p.SubjectLabels, []string{"subject_id", "label"}, func(l dataset.SubjectLabel) []any {
			return []any{id(l.SubjectID), l.Label}
		}),
		flatten("access_resource_label", p.ResourceLabels, []string{"resource_id", "label"}, func(l dataset.ResourceLabel) []any {
			return []any{id(l.ResourceID), l.Label}
		}),
	}
}

func id(u uuid.UUID) [16]byte { return u }

func nullable(u *uuid.UUID) any {
	if u == nil {
		return nil
	}
	return id(*u)
}

func (l *Loader) copyFlat(ctx context.Context, p parts) error {
	return l.onPgx(ctx, func(conn *pgx.Conn) error {
		return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			for _, f := range p.flats() {
				if _, err := tx.CopyFrom(ctx, pgx.Identifier{f.table}, f.columns, f.rows); err != nil {
					return fmt.Errorf("loader: copy %s: %w", f.table, l.db.MapError(err))
				}
			}
			return nil
		})
	})
}

func (l *Loader) onPgx(ctx context.Context, do func(*pgx.Conn) error) error {
	conn, err := l.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	return conn.Raw(func(driver any) error {
		c, ok := driver.(*stdlib.Conn)
		if !ok {
			return ErrDriver
		}
		return do(c.Conn())
	})
}
