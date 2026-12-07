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

// TestStatusOf covers which errors ask the user to sign in again, and every other error
// counting as offline, whether or not it is wrapped.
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

// TestFirstAlbums covers the query a listing of a source's albums starts with: the first order the
// source offers, or Recently added when it names none, at the source's page size or 100 rows.
func TestFirstAlbums(t *testing.T) {
	t.Parallel()

	server := Connection{Sorts: []catalog.AlbumSort{catalog.SortName, catalog.SortYear}, Paging: catalog.Paging{Rows: 500, Fill: true, Local: false}}
	assert.Equal(t, catalog.AlbumQuery{Limit: 500, Sort: catalog.SortName}, server.FirstAlbums())

	plain := Connection{}
	assert.Equal(t, catalog.AlbumQuery{Limit: catalog.DefaultPageSize, Sort: catalog.SortAdded}, plain.FirstAlbums())
}
