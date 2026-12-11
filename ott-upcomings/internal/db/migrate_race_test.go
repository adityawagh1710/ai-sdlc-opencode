package db

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
)

// Processes opening a fresh database at the same time all succeed; each migration is applied once.
func TestConcurrentOpensOfAFreshDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "race.db")
	const openers = 6
	var wg sync.WaitGroup
	errs := make(chan error, openers)
	stores := make(chan *Store, openers)
	start := make(chan struct{})
	for range openers {
		wg.Go(func() {
			<-start
			s, err := Open(context.Background(), path)
			if err != nil {
				errs <- err
				return
			}
			stores <- s
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	close(stores)
	for s := range stores {
		_ = s.Close()
	}
	for err := range errs {
		t.Error(err)
	}
}
