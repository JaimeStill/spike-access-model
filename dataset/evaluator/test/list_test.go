package evaluator_test

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/evaluator"
)

const everyone = 99

func at(minute int) time.Time { return time.Date(2026, time.January, 1, 0, minute, 0, 0, time.UTC) }

func handmade(t *testing.T) *evaluator.Evaluator {
	t.Helper()
	return evaluate(t, &dataset.Dataset{
		Units: []dataset.Unit{
			{ID: id(4), Name: "c", CreatedAt: at(3), UpdatedAt: at(4)},
			{ID: id(1), Name: "d", CreatedAt: at(1), UpdatedAt: at(9)},
			{ID: id(3), ParentID: new(id(4)), Name: "a", CreatedAt: at(4), UpdatedAt: at(6)},
			{ID: id(2), ParentID: new(id(1)), Name: "b", CreatedAt: at(2), UpdatedAt: at(8)},
			{ID: id(5), ParentID: new(id(1)), Name: "e", CreatedAt: at(5), UpdatedAt: at(5)},
		},
		Documents: []dataset.Document{
			{ID: id(13), UnitID: id(1), Title: "plan1", CreatedAt: at(3), UpdatedAt: at(7)},
			{ID: id(11), UnitID: id(2), Title: "plan1", CreatedAt: at(4), UpdatedAt: at(5)},
			{ID: id(14), UnitID: id(2), Title: "memo12", CreatedAt: at(1), UpdatedAt: at(6)},
			{ID: id(12), UnitID: id(1), Title: "memo1", CreatedAt: at(2), UpdatedAt: at(8)},
			{ID: id(15), UnitID: id(1), Title: "a%b\n_", CreatedAt: at(5), UpdatedAt: at(9)},
		},
		Grants: []dataset.Grant{{SubjectID: id(everyone), Role: "reader"}},
	})
}

func lastDigits(ids []uuid.UUID) string {
	var b strings.Builder
	for _, id := range ids {
		b.WriteByte('0' + id[15]%10)
	}
	return b.String()
}

func TestUnits_SortByEachField(t *testing.T) {
	e := handmade(t)
	for name, tc := range map[string]struct {
		sort []evaluator.Sort
		want string
	}{
		"by default":                           {nil, "12345"},
		"id descending":                        {[]evaluator.Sort{desc("id")}, "54321"},
		"parent, the missing ones last":        {[]evaluator.Sort{asc("parent_id")}, "25314"},
		"parent descending, the missing first": {[]evaluator.Sort{desc("parent_id")}, "41352"},
		"parent descending, name ascending":    {[]evaluator.Sort{desc("parent_id"), asc("name")}, "41325"},
		"name":                                 {[]evaluator.Sort{asc("name")}, "32415"},
		"version":                              {[]evaluator.Sort{asc("version")}, "12345"},
		"version descending":                   {[]evaluator.Sort{desc("version")}, "54321"},
		"created":                              {[]evaluator.Sort{asc("created_at")}, "12435"},
		"updated":                              {[]evaluator.Sort{asc("updated_at")}, "45321"},
	} {
		t.Run(name, func(t *testing.T) {
			var ids []uuid.UUID
			for _, u := range units(t, e, id(everyone), tc.sort...) {
				ids = append(ids, u.ID)
			}
			if got := lastDigits(ids); got != tc.want {
				t.Errorf("units = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestDocuments_SortAndFilter(t *testing.T) {
	e := handmade(t)
	for name, tc := range map[string]struct {
		options evaluator.DocumentOptions
		want    string
	}{
		"by default":                         {evaluator.DocumentOptions{}, "12345"},
		"id descending":                      {evaluator.DocumentOptions{Sort: []evaluator.Sort{desc("id")}}, "54321"},
		"unit":                               {evaluator.DocumentOptions{Sort: []evaluator.Sort{asc("unit_id")}}, "23514"},
		"unit descending":                    {evaluator.DocumentOptions{Sort: []evaluator.Sort{desc("unit_id")}}, "41532"},
		"title":                              {evaluator.DocumentOptions{Sort: []evaluator.Sort{asc("title")}}, "52413"},
		"title descending":                   {evaluator.DocumentOptions{Sort: []evaluator.Sort{desc("title")}}, "31425"},
		"unit descending, version ascending": {evaluator.DocumentOptions{Sort: []evaluator.Sort{desc("unit_id"), asc("version")}}, "14235"},
		"unit ascending, version descending": {evaluator.DocumentOptions{Sort: []evaluator.Sort{asc("unit_id"), desc("version")}}, "23514"},
		"unit, then title descending":        {evaluator.DocumentOptions{Sort: []evaluator.Sort{asc("unit_id"), desc("title")}}, "32514"},
		"title, then id descending":          {evaluator.DocumentOptions{Sort: []evaluator.Sort{asc("title"), desc("id")}}, "52431"},
		"version descending":                 {evaluator.DocumentOptions{Sort: []evaluator.Sort{desc("version")}}, "54321"},
		"created":                            {evaluator.DocumentOptions{Sort: []evaluator.Sort{asc("created_at")}}, "42315"},
		"updated descending":                 {evaluator.DocumentOptions{Sort: []evaluator.Sort{desc("updated_at")}}, "52341"},

		"in one unit":                     {evaluator.DocumentOptions{UnitID: id(2)}, "14"},
		"in a missing unit":               {evaluator.DocumentOptions{UnitID: id(77)}, ""},
		"titles starting with memo":       {evaluator.DocumentOptions{TitleLike: "memo%"}, "24"},
		"a title with no wildcard":        {evaluator.DocumentOptions{TitleLike: "memo1"}, "2"},
		"part of a title":                 {evaluator.DocumentOptions{TitleLike: "emo"}, ""},
		"another letter case":             {evaluator.DocumentOptions{TitleLike: "MEMO%"}, ""},
		"one more character":              {evaluator.DocumentOptions{TitleLike: "memo1_"}, "4"},
		"any title":                       {evaluator.DocumentOptions{TitleLike: "%"}, "12345"},
		"an escaped percent":              {evaluator.DocumentOptions{TitleLike: `%\%%`}, "5"},
		"an escaped underscore":           {evaluator.DocumentOptions{TitleLike: `%\_`}, "5"},
		"a regular expression's operator": {evaluator.DocumentOptions{TitleLike: "memo.*"}, ""},
		"a unit, a title, and an order": {
			evaluator.DocumentOptions{UnitID: id(1), TitleLike: "%1", Sort: []evaluator.Sort{desc("title")}}, "32",
		},
	} {
		t.Run(name, func(t *testing.T) {
			var ids []uuid.UUID
			for _, d := range documents(t, e, id(everyone), tc.options) {
				ids = append(ids, d.ID)
			}
			if got := lastDigits(ids); got != tc.want {
				t.Errorf("documents = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestLists_RefuseAnUnknownFieldAndAnUnfinishedPattern(t *testing.T) {
	e := handmade(t)
	if _, err := e.Units(id(everyone), evaluator.UnitOptions{Sort: []evaluator.Sort{asc("title")}}); err == nil {
		t.Error("units sorted by title")
	}
	if _, err := e.Documents(id(everyone), evaluator.DocumentOptions{Sort: []evaluator.Sort{asc("name")}}); err == nil {
		t.Error("documents sorted by name")
	}
	if _, err := e.Documents(id(everyone), evaluator.DocumentOptions{TitleLike: `memo\`}); err == nil {
		t.Error("a pattern ended in a backslash")
	}
}

func TestPage_CutsTheListAsTheServiceDoes(t *testing.T) {
	list := units(t, handmade(t), id(everyone))
	for _, tc := range []struct {
		number, size int
		want         []string
	}{
		{1, 2, []string{"d", "b"}},
		{2, 2, []string{"a", "c"}},
		{3, 2, []string{"e"}},
		{4, 2, nil},
		{1, 5, []string{"d", "b", "a", "c", "e"}},
		{2, 5, nil},
		{1, 100, []string{"d", "b", "a", "c", "e"}},
	} {
		equal(t, "page", names(list.Page(tc.number, tc.size)), tc.want)
	}
}

func TestPage_PanicsOnWhatTheServiceRefuses(t *testing.T) {
	list := units(t, handmade(t), id(everyone))
	for _, tc := range [][2]int{{0, 1}, {1, 0}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Page(%d, %d) returned", tc[0], tc[1])
				}
			}()
			list.Page(tc[0], tc[1])
		}()
	}
}
