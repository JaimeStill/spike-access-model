//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"
)

func pagesByNumber[T any](t *testing.T, c *webtest.Client, list string, size, total int) []T {
	t.Helper()
	var items []T
	last := (total + size - 1) / size
	for number := 1; number <= last; number++ {
		p := webtest.Decode[web.Page[T]](t, c.Get(t, fmt.Sprintf("%s&size=%d&page=%d", list, size, number), asCaller), http.StatusOK)
		if p.Total == nil || *p.Total != total || p.Page != number || p.More != (number < last) {
			t.Errorf("%s page %d = %+v, want a total of %d", list, number, p, total)
		}
		items = append(items, p.Items...)
	}
	return items
}

func pagesByCursor[T any](t *testing.T, c *webtest.Client, list string, size, total int) []T {
	t.Helper()
	var items []T
	last := (total + size - 1) / size
	cursor := ""
	for number := 1; number <= last; number++ {
		p := webtest.Decode[web.Page[T]](t, c.Get(t, fmt.Sprintf("%s&size=%d&cursor=%s", list, size, url.QueryEscape(cursor)), asCaller), http.StatusOK)
		if p.Total == nil || *p.Total != total || p.More != (number < last) || (p.Next != "") != p.More {
			t.Fatalf("%s cursor page %d = %+v, want a total of %d", list, number, p, total)
		}
		items = append(items, p.Items...)
		cursor = p.Next
	}
	return items
}
