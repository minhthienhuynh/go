// Package testutil holds test-only helpers shared across plancomparison test packages.
package testutil

import (
	"context"
)

// FakeFetcher is a stub Fetcher for tests: per-URL errors take precedence,
// then the global Err, then per-URL bodies; missing URLs return an empty
// JSON object body. It is safe for concurrent use (read-only after construction).
type FakeFetcher struct {
	Bodies map[string][]byte
	Errs   map[string]error
	Err    error
}

func (f FakeFetcher) Get(_ context.Context, url string) ([]byte, error) {
	if err := f.Errs[url]; err != nil {
		return nil, err
	}
	if f.Err != nil {
		return nil, f.Err
	}
	if body, ok := f.Bodies[url]; ok {
		return body, nil
	}
	return []byte(`{}`), nil
}
