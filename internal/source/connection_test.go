// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestStatusOf covers which errors ask the user to sign in again, and every other error counting as
// offline, wrapped or not.
func TestStatusOf(t *testing.T) {
	t.Parallel()

	// tests lists each call outcome and the status it gives a source.
	tests := []struct {
		// err is the call's error.
		err error
		// name names the case.
		name string
		// want is the status.
		want Status
	}{
		{name: "success", err: nil, want: StatusConnected},
		{name: "sign in again", err: fmt.Errorf("albums: %w", ErrSignIn), want: StatusSignIn},
		{name: "keyring out of reach", err: fmt.Errorf("open secrets: %w", secrets.ErrUnavailable), want: StatusSignIn},
		{name: "no track listing", err: fmt.Errorf("tracks: %w", ErrNoTrackListing), want: StatusConnected},
		{name: "not allowed", err: fmt.Errorf("stream: %w", ErrNotAllowed), want: StatusConnected},
		{name: "scanning", err: fmt.Errorf("marker: %w", ErrLibraryBusy), want: StatusConnected},
		{name: "timed out", err: fmt.Errorf("albums: %w", context.DeadlineExceeded), want: StatusOffline},
		{name: "unreachable", err: errors.New("dial tcp: connection refused"), want: StatusOffline},
		{name: "unknown source", err: errUnknownSource, want: StatusOffline},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, StatusOf(tt.err))
		})
	}
}

// TestMarkSignIn covers marking the failures that signing in again fixes, and leaving the rest.
func TestMarkSignIn(t *testing.T) {
	t.Parallel()

	signedOut := errors.New("signed out")
	renew := fmt.Errorf("renew: %w", signedOut)

	require.NoError(t, MarkSignIn(nil, signedOut))
	require.ErrorIs(t, MarkSignIn(renew, signedOut), ErrSignIn)
	require.ErrorIs(t, MarkSignIn(fmt.Errorf("read: %w", secrets.ErrNotFound), signedOut), ErrSignIn)
	require.EqualError(t, MarkSignIn(renew, signedOut), "sign in again: renew: signed out")

	marked := MarkSignIn(signedOut, signedOut)
	assert.Equal(t, marked, MarkSignIn(marked, signedOut), "a marked failure stays as it is")

	other := errors.New("offline")
	assert.Equal(t, other, MarkSignIn(other, signedOut))
}

// copiedServer is a server whose listings gofi copies, which lists nothing.
type copiedServer struct{}

// Albums lists no album.
//
// Returns:
//   - catalog.Page[catalog.Album]: an empty page.
//   - error: always nil.
func (copiedServer) Albums(context.Context, catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{}, nil
}

// Marker says nothing of the library.
//
// Returns:
//   - string: "".
//   - error: always nil.
func (copiedServer) Marker(context.Context) (string, error) {
	return "", nil
}

// DatedTracks lists no track.
//
// Returns:
//   - catalog.Page[catalog.DatedTrack]: an empty page.
//   - error: always nil.
func (copiedServer) DatedTracks(context.Context, catalog.ListQuery) (catalog.Page[catalog.DatedTrack], error) {
	return catalog.Page[catalog.DatedTrack]{}, nil
}

// TestPlaylistPaging covers how a source's playlists load. They load as its other listings do, but
// never from this computer for a server whose album and track listings gofi copies, since such a
// server still lists its playlists itself.
func TestPlaylistPaging(t *testing.T) {
	t.Parallel()

	own := Connection{Paging: catalog.Paging{Rows: 0, Local: true}}
	assert.Equal(t, catalog.Paging{Rows: 0, Local: true}, own.PlaylistPaging())

	copied := Connection{Paging: catalog.Paging{Rows: 500, Local: true}, Mirror: copiedServer{}}
	assert.Equal(t, catalog.Paging{Rows: 500, Local: false}, copied.PlaylistPaging())
	assert.True(t, copied.Paging.Local, "the connection's own paging stays")
}
