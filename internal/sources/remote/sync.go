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
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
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
	// sub is the server's client.
	sub *subsonic.Client
	// progress receives the running count, or nil.
	progress Progress
	// pages holds each fetched page by its index.
	pages map[int][]subsonic.Song
	// next is the index of the next page to fetch.
	next atomic.Int64
	// last is the index of the first short page found, which ends the fetch.
	last atomic.Int64
	// mu guards pages and fetched, and serializes progress calls.
	mu sync.Mutex
	// fetched counts the songs fetched.
	fetched int
}

// Sync tuning.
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
	sub, err := subsonicClient(ctx, creds, acct, client)
	if err != nil {
		return SyncReport{}, err
	}

	err = recordServer(ctx, db, sub, acct)
	if err != nil {
		return SyncReport{}, fmt.Errorf("sync %s: %w", acct.Name, err)
	}

	scan, err := scanStatus(ctx, sub)
	if err != nil {
		return SyncReport{}, fmt.Errorf("sync %s: %w", acct.Name, err)
	}

	if scan.LastScan != "" && scan.LastScan == acct.SyncedScan {
		return upToDate(ctx, db, acct)
	}

	tracks, err := fetchAll(ctx, sub, progress)
	if err != nil {
		return SyncReport{}, fmt.Errorf("sync %s: %w", acct.Name, err)
	}

	res, err := library.SyncSource(ctx, db, acct.ID, tracks)
	if err != nil {
		return SyncReport{}, fmt.Errorf("sync %s: %w", acct.Name, err)
	}

	err = recordScan(ctx, db, acct, &scan)
	if err != nil {
		return SyncReport{}, fmt.Errorf("sync %s: %w", acct.Name, err)
	}

	return SyncReport{Result: res, UpToDate: false}, nil
}

// fetchAll fetches every song of a server, several pages at a time, and drops repeats that a
// server whose order shifted between pages may send.
//
// Parameters:
//   - ctx: bounds the requests.
//   - sub: the server's client.
//   - progress: receives the running song count, or nil.
//
// Returns:
//   - []library.Track: the songs as tracks, in page order.
//   - error: the first request failure.
func fetchAll(ctx context.Context, sub *subsonic.Client, progress Progress) ([]library.Track, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	work := &fetcher{
		sub: sub, progress: progress, pages: map[int][]subsonic.Song{}, next: atomic.Int64{},
		last: atomic.Int64{}, mu: sync.Mutex{}, fetched: 0,
	}
	work.last.Store(math.MaxInt64)

	var wg sync.WaitGroup

	for range workers {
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
func (f *fetcher) keep(index int, page []subsonic.Song) {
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

		page, err := songs(ctx, f.sub, int(index)*pageSize)
		if err != nil {
			return err
		}

		f.keep(int(index), page)

		if len(page) < pageSize {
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
			if seen[page[i].ID] {
				continue
			}

			seen[page[i].ID] = true

			tracks = append(tracks, trackOf(&page[i]))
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
func recordScan(ctx context.Context, db *store.Store, acct *accounts.Account, scan *subsonic.ScanStatus) error {
	if scan.LastScan == "" || scan.Scanning {
		return nil
	}

	return accounts.SetSyncedScan(ctx, db, acct.ID, scan.LastScan) //nolint:wrapcheck // The caller names the source.
}

// scanStatus asks the server about its library scan within the API timeout.
//
// Parameters:
//   - ctx: the parent context.
//   - sub: the server's client.
//
// Returns:
//   - subsonic.ScanStatus: the scan state, empty when the server does not support the call.
//   - error: a transport failure. A server that refuses the call reports no scan state.
func scanStatus(ctx context.Context, sub *subsonic.Client) (subsonic.ScanStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	scan, err := sub.Scan(ctx)
	if err != nil {
		// Not every server offers getScanStatus. Without it, every sync fetches everything.
		return subsonic.ScanStatus{}, nil
	}

	return scan, nil
}

// songs fetches one page of songs within the API timeout.
//
// Parameters:
//   - ctx: the parent context.
//   - sub: the server's client.
//   - offset: how many songs to skip.
//
// Returns:
//   - []subsonic.Song: the page.
//   - error: the request failure.
func songs(ctx context.Context, sub *subsonic.Client, offset int) ([]subsonic.Song, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	page, err := sub.Songs(ctx, offset, pageSize)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	return page, nil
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
		return SyncReport{}, fmt.Errorf("sync %s: %w", acct.Name, err)
	}

	return SyncReport{
		Result:   library.SyncResult{Added: 0, Updated: 0, Removed: 0, Total: count},
		UpToDate: true,
	}, nil
}
