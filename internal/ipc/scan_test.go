// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
)

// TestClientScanLibrary covers library.scan crossing the socket: the progress arrives as
// notifications ahead of the result, at most once each progressEvery, so a second report right
// after the first is dropped, the result comes back with each failure's message, and no music
// folders to scan is the client's mistake.
func TestClientScanLibrary(t *testing.T) {
	t.Parallel()

	client, keeper := newKeeperClient(t)
	ctx := t.Context()

	keeper.EXPECT().ScanLibrary(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, progress func(found, total int)) (scan.Result, error) {
			progress(1, 3)
			progress(2, 3)

			return scan.Result{
				Errors: []error{errors.New("read /music/broken.flac: bad header")}, Missing: []string{"/gone"},
				Added: 2, Updated: 1, Removed: 0, Unchanged: 0, Failed: 1,
			}, nil
		}).Once()
	keeper.EXPECT().ScanLibrary(mock.Anything, mock.Anything).Return(scan.Result{}, scan.ErrNoFolders).Once()

	var reports [][2]int

	res, err := client.ScanLibrary(ctx, func(found, total int) { reports = append(reports, [2]int{found, total}) })
	require.NoError(t, err)
	assert.Equal(t, [][2]int{{1, 3}}, reports)
	assert.Equal(t, []string{"/gone"}, res.Missing)
	assert.Equal(t, []int{2, 1, 0, 0, 1}, []int{res.Added, res.Updated, res.Removed, res.Unchanged, res.Failed})
	require.Len(t, res.Errors, 1)
	require.EqualError(t, res.Errors[0], "read /music/broken.flac: bad header")

	_, err = client.ScanLibrary(ctx, func(int, int) {})
	assert.Equal(t, &Error{Message: scan.ErrNoFolders.Error(), Code: CodeInvalidParams}, err)
}

// TestScanStopsWhenClientLeaves covers a client that hangs up while the instance scans: the next
// progress notification fails, which cancels the scan, as canceling gofi library scan does
// without an instance.
func TestScanStopsWhenClientLeaves(t *testing.T) {
	t.Parallel()

	left, stopped := make(chan struct{}), make(chan error, 1)

	keeper := mocks.NewMockKeeper(t)
	keeper.EXPECT().ScanLibrary(mock.Anything, mock.Anything).
		RunAndReturn(func(ctx context.Context, progress func(found, total int)) (scan.Result, error) {
			<-left

			progress(1, 1)

			select {
			case <-ctx.Done():
				stopped <- ctx.Err()
			case <-time.After(time.Minute):
				stopped <- errRefused
			}

			return scan.Result{}, ctx.Err()
		}).Once()

	ctx, cancel := context.WithCancel(t.Context())
	server, conn := net.Pipe()
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Ctrl: mocks.NewMockController(t), Player: nil, Settings: mocks.NewMockConfigurer(t), Keeper: keeper,
		Podcasts: nil, Playlists: nil, Favorites: nil, History: nil, Log: &log,
	})

	var wg sync.WaitGroup

	wg.Go(func() { srv.serveConn(ctx, server) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})

	replies := bufio.NewScanner(conn)

	_, err := conn.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":13}}` + "\n"))
	require.NoError(t, err)
	require.True(t, replies.Scan())

	_, err = conn.Write([]byte(`{"jsonrpc":"2.0","id":2,"method":"library.scan"}` + "\n"))
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	close(left)

	require.ErrorIs(t, <-stopped, context.Canceled)
}

// TestClientNotifications covers a call that receives a notification it did not ask for, and a
// scan that receives one of another method, both failing as a mismatch, and a progress
// notification that does not decode.
func TestClientNotifications(t *testing.T) {
	t.Parallel()

	// tests lists each call with the line the server writes ahead of any response.
	tests := []struct {
		// call makes the call.
		call func(ctx context.Context, client *Client) error
		// name names the case.
		name string
		// note is the raw notification.
		note string
		// want is the error the call wraps, or nil for any error.
		want error
	}{
		{
			name: "plain call", note: `{"jsonrpc":"2.0","method":"library.progress","params":{"found":1}}`,
			call: func(ctx context.Context, client *Client) error {
				_, err := Call(ctx, client, pingMethod, None{})

				return err
			},
			want: errMismatch,
		},
		{
			name: "other method", note: `{"jsonrpc":"2.0","method":"state","params":{}}`,
			call: func(ctx context.Context, client *Client) error {
				_, err := client.ScanLibrary(ctx, func(int, int) {})

				return err
			},
			want: errMismatch,
		},
		{
			name: "bad progress", note: `{"jsonrpc":"2.0","method":"library.progress","params":{"found":"x"}}`,
			call: func(ctx context.Context, client *Client) error {
				_, err := client.ScanLibrary(ctx, func(int, int) {})

				return err
			},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, conn := net.Pipe()

			go greetOnly(server, tt.note)

			client, err := greet(t.Context(), conn)
			require.NoError(t, err)

			err = tt.call(t.Context(), client)
			if tt.want != nil {
				require.ErrorIs(t, err, tt.want)

				return
			}

			require.Error(t, err)
			assert.Contains(t, err.Error(), "decode scan progress")
		})
	}
}
