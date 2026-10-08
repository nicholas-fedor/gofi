// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// SyncReport says what a sync did.
type SyncReport struct {
	// Result counts what changed in the library.
	Result library.SyncResult
	// UpToDate reports that the server had not rescanned since the last sync, so nothing was
	// fetched.
	UpToDate bool
}

// Progress receives how many songs a sync has fetched so far. Calls come one at a time.
type Progress func(fetched int)

// fetcher pulls a server's song pages on several goroutines.
type fetcher struct {
	// server is the server being fetched.
	server Server
	// progress receives the running count, or nil.
	progress Progress
	// pages holds each fetched page by its index.
	pages map[int][]library.Track
	// next is the index of the next page to fetch.
	next atomic.Int64
	// last is the index of the first short page found, which ends the fetch.
	last atomic.Int64
	// mu guards pages and fetched, and serializes progress calls.
	mu sync.Mutex
	// fetched counts the songs fetched.
	fetched int
	// size is how many songs one request asks for.
	size int
}

// Sync tuning for servers that answer page requests in parallel.
const (
	// pageSize is how many songs one request asks for.
	pageSize = 500
	// workers is how many page requests are in flight at once.
	workers = 4
)

// Sync copies every song of an account into the library, writing only what changed. When the
// server reports that it has not rescanned since the last sync, nothing is fetched.
//
// Parameters:
//   - ctx: bounds the requests and the write.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the account.
//   - client: the HTTP client.
//   - progress: receives the running song count, or nil.
//
// Returns:
//   - SyncReport: what changed, or that the source was up to date.
//   - error: the credentials, request or write failure.
func Sync(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, client *http.Client,
	progress Progress,
) (SyncReport, error) {
	server, err := Connect(ctx, creds, acct, client)
	if err != nil {
		return SyncReport{}, err
	}

	report, err := syncServer(ctx, db, server, acct, progress)
	if err != nil {
		return SyncReport{}, fmt.Errorf("sync %s: %w", acct.Name, err)
	}

	return report, nil
}

// syncServer copies a connected server's songs into the library.
//
// Parameters:
//   - ctx: bounds the requests and the write.
//   - db: the database.
//   - server: the server.
//   - acct: the account.
//   - progress: receives the running song count, or nil.
//
// Returns:
//   - SyncReport: what changed, or that the source was up to date.
//   - error: the request or write failure.
func syncServer(
	ctx context.Context, db *store.Store, server Server, acct *accounts.Account, progress Progress,
) (SyncReport, error) {
	err := recordServer(ctx, db, server, acct)
	if err != nil {
		return SyncReport{}, err
	}

	scan, err := server.Scan(ctx)
	if err != nil {
		return SyncReport{}, err //nolint:wrapcheck // Sync names the source.
	}

	if scan.LastScan != "" && scan.LastScan == acct.SyncedScan {
		return upToDate(ctx, db, acct)
	}

	tracks, err := fetchAll(ctx, server, progress)
	if err != nil {
		return SyncReport{}, err
	}

	res, err := library.SyncSource(ctx, db, acct.ID, tracks)
	if err != nil {
		return SyncReport{}, err //nolint:wrapcheck // Sync names the source.
	}

	err = recordScan(ctx, db, acct, &scan)
	if err != nil {
		return SyncReport{}, err
	}

	return SyncReport{Result: res, UpToDate: false}, nil
}

// fetchAll fetches every song of a server, as many pages at a time as the server's paging
// allows, and drops repeats that a server whose order shifted between pages may send.
//
// Parameters:
//   - ctx: bounds the requests.
//   - server: the server.
//   - progress: receives the running song count, or nil.
//
// Returns:
//   - []library.Track: the songs as tracks, in page order.
//   - error: the first request failure.
func fetchAll(ctx context.Context, server Server, progress Progress) ([]library.Track, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	paging := server.Paging()

	work := &fetcher{
		server: server, progress: progress, pages: map[int][]library.Track{}, next: atomic.Int64{},
		last: atomic.Int64{}, mu: sync.Mutex{}, fetched: 0, size: paging.Size,
	}
	work.last.Store(math.MaxInt64)

	var wg sync.WaitGroup

	for range paging.Workers {
		wg.Go(func() {
			err := work.run(ctx)
			if err != nil {
				cancel(err)
			}
		})
	}

	wg.Wait()

	err := context.Cause(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // The cause is a request failure that already says what failed.
	}

	return work.tracks(), nil
}

// endAt marks index as the last page, unless an earlier page already ended the fetch.
//
// Parameters:
//   - index: the index of a short page.
func (f *fetcher) endAt(index int64) {
	for {
		last := f.last.Load()
		if index >= last || f.last.CompareAndSwap(last, index) {
			return
		}
	}
}

// keep stores a page and reports the running count when the page brought songs.
//
// Parameters:
//   - index: the page index.
//   - page: the songs.
func (f *fetcher) keep(index int, page []library.Track) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.pages[index] = page

	f.fetched += len(page)

	if f.progress != nil && len(page) > 0 {
		f.progress(f.fetched)
	}
}

// run fetches pages until a short page marks the end, or a request fails.
//
// Parameters:
//   - ctx: bounds the requests, canceled when another worker fails.
//
// Returns:
//   - error: the request failure.
func (f *fetcher) run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		index := f.next.Add(1) - 1
		if index > f.last.Load() {
			return nil
		}

		page, err := f.server.Page(ctx, int(index)*f.size, f.size)
		if err != nil {
			return err //nolint:wrapcheck // Sync names the source.
		}

		f.keep(int(index), page)

		if len(page) < f.size {
			f.endAt(index)
		}
	}
}

// tracks returns the fetched songs up to the last page as tracks, each song once.
//
// Returns:
//   - []library.Track: the tracks.
func (f *fetcher) tracks() []library.Track {
	f.mu.Lock()
	defer f.mu.Unlock()

	seen := make(map[string]bool, f.fetched)
	tracks := make([]library.Track, 0, f.fetched)

	for index := 0; int64(index) <= f.last.Load(); index++ {
		page, ok := f.pages[index]
		if !ok {
			break
		}

		for i := range page {
			if seen[page[i].Ref] {
				continue
			}

			seen[page[i].Ref] = true

			tracks = append(tracks, page[i])
		}
	}

	return tracks
}

// recordScan records the server's scan time after a sync, so the next sync can skip an
// unchanged server. A scan that was still running may have missed songs, so its time is not
// recorded.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - acct: the source.
//   - scan: the scan state the server reported before the fetch.
//
// Returns:
//   - error: the write failure.
func recordScan(ctx context.Context, db *store.Store, acct *accounts.Account, scan *ScanState) error {
	if scan.LastScan == "" || scan.Scanning {
		return nil
	}

	return accounts.SetSyncedScan(ctx, db, acct.ID, scan.LastScan) //nolint:wrapcheck // Sync names the source.
}

// recordServer checks the server and records the software it reports when that changed, such
// as for a source added before gofi recorded it.
//
// Parameters:
//   - ctx: bounds the check and the write.
//   - db: the database.
//   - server: the server.
//   - acct: the source.
//
// Returns:
//   - error: the check or write failure.
func recordServer(ctx context.Context, db *store.Store, server Server, acct *accounts.Account) error {
	software, err := server.Describe(ctx)
	if err != nil {
		return err //nolint:wrapcheck // Sync names the source.
	}

	if software == "" || software == acct.Server {
		return nil
	}

	return accounts.SetServer(ctx, db, acct.ID, software) //nolint:wrapcheck // Sync names the source.
}

// upToDate reports a source whose server has not rescanned since the last sync.
//
// Parameters:
//   - ctx: bounds the count.
//   - db: the database.
//   - acct: the source.
//
// Returns:
//   - SyncReport: the up-to-date report with the stored song count.
//   - error: the count failure.
func upToDate(ctx context.Context, db *store.Store, acct *accounts.Account) (SyncReport, error) {
	count, err := library.SourceCount(ctx, db, acct.ID)
	if err != nil {
		return SyncReport{}, err //nolint:wrapcheck // Sync names the source.
	}

	return SyncReport{
		Result:   library.SyncResult{Added: 0, Updated: 0, Removed: 0, Total: count},
		UpToDate: true,
	}, nil
}
