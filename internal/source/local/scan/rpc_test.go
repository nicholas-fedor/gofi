// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// fakeScanner scans as its run says.
type fakeScanner struct {
	// run is each scan.
	run func(ctx context.Context, progress func(found, total int)) (source.ScanResult, error)
}

// errScanDown is the failure of a scan that cannot read the index.
var errScanDown = errors.New("down")

// ScanLibrary scans as run says.
//
// Parameters:
//   - ctx: bounds the scan.
//   - progress: receives how far the scan has come.
//
// Returns:
//   - source.ScanResult: what run found.
//   - error: run's failure.
func (s fakeScanner) ScanLibrary(ctx context.Context, progress func(found, total int)) (source.ScanResult, error) {
	return s.run(ctx, progress)
}

// serveScan serves the scan method of scanner on a socket until the test ends, and returns the
// socket's path.
//
// Parameters:
//   - t: the test.
//   - scanner: indexes the music folders.
//
// Returns:
//   - string: the socket's path.
func serveScan(t *testing.T, scanner LibraryScanner) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Log: &log})
	Serve(srv, scanner)

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})

	return path
}

// dial connects a client to the socket at path, closed when the test ends.
//
// Parameters:
//   - t: the test.
//   - path: the socket's path.
//
// Returns:
//   - *ipc.Client: the client.
func dial(t *testing.T, path string) *ipc.Client {
	t.Helper()

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	return client
}

// TestRPCScan covers local.scan crossing the socket:
//   - the progress arrives as notes ahead of the result, at most once every 250 ms, so a second
//     report right after the first is dropped.
//   - the result comes back with each failure's message.
//   - no music folders to scan is the caller's mistake.
//   - any other failure is the running gofi's.
func TestRPCScan(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	scans := []func(ctx context.Context, progress func(found, total int)) (source.ScanResult, error){
		func(_ context.Context, progress func(found, total int)) (source.ScanResult, error) {
			progress(1, 3)
			progress(2, 3)

			return source.ScanResult{
				Errors: []error{errors.New("read /music/broken.flac: bad header")}, Missing: []string{"/gone"},
				Added: 2, Updated: 1, Removed: 0, Unchanged: 0, Failed: 1,
			}, nil
		},
		func(context.Context, func(found, total int)) (source.ScanResult, error) {
			return source.ScanResult{}, fmt.Errorf("%w: none set", errNoFolders)
		},
		func(context.Context, func(found, total int)) (source.ScanResult, error) {
			return source.ScanResult{}, errScanDown
		},
	}

	var mu sync.Mutex

	path := serveScan(t, fakeScanner{run: func(ctx context.Context, progress func(found, total int)) (source.ScanResult, error) {
		mu.Lock()
		next := scans[0]
		scans = scans[1:]
		mu.Unlock()

		return next(ctx, progress)
	}})
	remote := Remote{Client: dial(t, path)}

	var reports [][2]int

	res, err := remote.ScanLibrary(ctx, func(found, total int) { reports = append(reports, [2]int{found, total}) })
	require.NoError(t, err)
	assert.Equal(t, [][2]int{{1, 3}}, reports)
	assert.Equal(t, []string{"/gone"}, res.Missing)
	assert.Equal(t, []int{2, 1, 0, 0, 1}, []int{res.Added, res.Updated, res.Removed, res.Unchanged, res.Failed})
	require.Len(t, res.Errors, 1)
	require.EqualError(t, res.Errors[0], "read /music/broken.flac: bad header")

	_, err = remote.ScanLibrary(ctx, func(int, int) {})
	assert.Equal(t, &ipc.Error{Message: errNoFolders.Error() + ": none set", Code: ipc.CodeInvalidParams}, err)

	_, err = remote.ScanLibrary(ctx, func(int, int) {})
	var rpcErr *ipc.Error

	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, "scan library: down", rpcErr.Message)
	assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")
}

// TestRPCScanStopsWhenClientLeaves covers a client that hangs up while the running gofi scans. A
// progress note fails and cancels the scan. The scan sends notes until then, because a system may
// still take the first note after the hang-up.
func TestRPCScanStopsWhenClientLeaves(t *testing.T) {
	t.Parallel()

	started, left, stopped := make(chan struct{}), make(chan struct{}), make(chan error, 1)

	path := serveScan(t, fakeScanner{run: func(ctx context.Context, progress func(found, total int)) (source.ScanResult, error) {
		close(started)
		<-left

		for range 1000 {
			progress(1, 1)

			select {
			case <-ctx.Done():
				stopped <- ctx.Err()

				return source.ScanResult{}, ctx.Err()
			case <-time.After(10 * time.Millisecond):
			}
		}

		stopped <- errScanDown

		return source.ScanResult{}, ctx.Err()
	}})
	remote := Remote{Client: dial(t, path)}

	ctx, cancel := context.WithCancel(t.Context())

	var (
		wg      sync.WaitGroup
		scanErr error
	)

	wg.Go(func() { _, scanErr = remote.ScanLibrary(ctx, func(int, int) {}) })

	<-started
	cancel()
	wg.Wait()
	require.ErrorIs(t, scanErr, context.Canceled, "canceling the call hangs up")
	close(left)

	require.ErrorIs(t, <-stopped, context.Canceled)
}
