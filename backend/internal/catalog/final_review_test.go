package catalog_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// A valid but empty price list from 5SIM must not wipe the catalogue.
func TestRefreshEmptyPriceListKeepsCatalogue(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.refresh(t)
	p := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(p, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	e.fake.ServePricesFile(p)
	if _, err := e.store.Refresh(ctx, e.src); err == nil {
		t.Fatal("expected an error for an empty price list")
	}
	ss, err := e.store.Services(ctx, "", false, 20)
	if err != nil || len(ss) != 3 {
		t.Fatalf("catalogue wiped: %v %v", ss, err)
	}
}

// An admin re-price (Rebuild) running at the same moment as a Refresh must
// not fail: both rewrite the listings table.
func TestConcurrentRefreshAndRebuild(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.refresh(t)
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); _, err := e.store.Refresh(ctx, e.src); errs <- err }()
		go func() { defer wg.Done(); errs <- e.store.Rebuild(ctx) }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent refresh/rebuild failed: %v", err)
		}
	}
}
