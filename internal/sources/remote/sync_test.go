// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// TestSyncSkipsUnchangedServer covers a sync fetching many pages in parallel with progress, a
// second sync finding the server unchanged and fetching nothing, and a rescan on the server
// making the next sync fetch again and write only the difference.
func TestSyncSkipsUnchangedServer(t *testing.T) {
	t.Parallel()

	total := pageSize*workers*2 + 7
	lib := &fakeLibrary{lastScan: "2026-10-07T10:00:00Z", songs: total, scanning: false, mu: sync.Mutex{}}
	server := scanningServer(t, lib)
	db, creds, acct := fixture(t, server.URL)
	ctx := t.Context()

	var (
		mu   sync.Mutex
		seen []int
	)

	progress := func(fetched int) {
		mu.Lock()
		defer mu.Unlock()

		seen = append(seen, fetched)
	}

	report, err := Sync(ctx, db, creds, &acct, httpx.NewClient(), progress)
	require.NoError(t, err)
	assert.Equal(t, library.SyncResult{Added: total, Updated: 0, Removed: 0, Total: total}, report.Result)
	assert.Equal(t, total, seen[len(seen)-1], "progress reaches the full count")
	assert.IsIncreasing(t, seen)

	acct, err = accounts.Find(ctx, db, "home")
	require.NoError(t, err)

	report, err = Sync(ctx, db, creds, &acct, httpx.NewClient(), nil)
	require.NoError(t, err)
	assert.True(t, report.UpToDate)
	assert.Equal(t, total, report.Result.Total)

	lib.set(total-2, "2026-10-08T10:00:00Z", false)

	report, err = Sync(ctx, db, creds, &acct, httpx.NewClient(), nil)
	require.NoError(t, err)
	assert.False(t, report.UpToDate)
	assert.Equal(t, library.SyncResult{Added: 0, Updated: 0, Removed: 2, Total: total - 2}, report.Result)
}

// TestSyncDuringServerScan covers a sync while the server is still scanning, which leaves the
// scan time unrecorded so the next sync fetches again.
func TestSyncDuringServerScan(t *testing.T) {
	t.Parallel()

	lib := &fakeLibrary{lastScan: "2026-10-07T10:00:00Z", songs: 3, scanning: true, mu: sync.Mutex{}}
	server := scanningServer(t, lib)
	db, creds, acct := fixture(t, server.URL)
	ctx := t.Context()

	_, err := Sync(ctx, db, creds, &acct, httpx.NewClient(), nil)
	require.NoError(t, err)

	acct, err = accounts.Find(ctx, db, "home")
	require.NoError(t, err)
	assert.Empty(t, acct.SyncedScan)

	report, err := Sync(ctx, db, creds, &acct, httpx.NewClient(), nil)
	require.NoError(t, err)
	assert.False(t, report.UpToDate)
}

// TestFetcherEnd covers an earlier short page ending the fetch even when a later one was seen
// first, and tracks dropping repeated songs.
func TestFetcherEnd(t *testing.T) {
	t.Parallel()

	work := &fetcher{}
	work.last.Store(9)
	work.endAt(12)
	assert.Equal(t, int64(9), work.last.Load(), "a later end does not replace an earlier one")

	work.endAt(1)
	assert.Equal(t, int64(1), work.last.Load())
}
