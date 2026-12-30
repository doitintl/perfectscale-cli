package api

import (
	"errors"
	"fmt"
)

const defaultPageCap = 50

// ErrPageCap is wrapped by the error fetchAllPages returns when the page cap stops the walk before the last page. The
// items collected up to that point are returned alongside it.
var ErrPageCap = errors.New("page cap reached")

// fetchAllPages walks a single opaque forward cursor until the server returns
// no next token, collecting every page's items into one slice.
//
// This is the pagination contract used by the newer public API endpoints
// (node-groups, unevictable-pods): a single direction-encoded pageToken, with
// a nil or empty-string next signaling the last page — unlike the older
// automation audit-logs endpoint's separate after/before/has_next shape (see
// automation.go).
//
// pageCap bounds the number of pages fetched as a safety net (set <=0 to use
// the default of 50).
func fetchAllPages[T any](pageCap int, fetch func(pageToken *string) ([]T, *string, error)) ([]T, error) {
	if pageCap <= 0 {
		pageCap = defaultPageCap
	}

	var (
		all   []T
		token *string
	)

	for page := 0; page < pageCap; page++ {
		items, next, err := fetch(token)
		if err != nil {
			return nil, err
		}

		all = append(all, items...)
		if next == nil || *next == "" {
			return all, nil
		}
		token = next
	}

	return all, fmt.Errorf("%w: %d pages fetched; refine filters or pass a higher page cap to lift the limit", ErrPageCap, pageCap)
}
