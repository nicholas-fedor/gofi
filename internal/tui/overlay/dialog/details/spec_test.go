// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/mock"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/details/mocks"
)

// testRuntime returns a runtime that runs work at once under the test's context.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *dialog.Runtime: the runtime.
func testRuntime(t *testing.T) *dialog.Runtime {
	t.Helper()

	return &dialog.Runtime{Ctx: t.Context(), Run: func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}, Now: time.Now}
}

// TestSpec covers the spec opening the dialog for a details ask and no other message. With nothing
// to count plays with, it counts none. Counts that land once the dialog closed are dropped.
func TestSpec(t *testing.T) {
	t.Parallel()

	spec := Spec(Deps{History: nil, Sources: nil})

	opened, cmd, ok := spec.Open(testRuntime(t), boardAsk())
	require.True(t, ok)
	assert.Nil(t, cmd, "nothing to count with")
	assert.IsType(t, &detailsDialog{}, opened)

	_, _, ok = spec.Open(testRuntime(t), ask.StopMsg{})
	assert.False(t, ok)

	assert.True(t, spec.Stray(countedMsg{}, nil), "a count that strays is dropped")
	assert.False(t, spec.Stray(ask.StopMsg{}, nil))
}

// TestSpecCounts covers the counts the dialog reads as it opens. They come from gofi's history by
// the track's source and Ref, and from the server of a source that counts.
//
// A server that does not have the track counts nothing there, and one that fails is left out. A
// source gofi does not list has no server count.
func TestSpecCounts(t *testing.T) {
	t.Parallel()

	ask := boardAsk()
	key := history.Key{Source: ask.Track.Source, Ref: ask.Track.Ref}
	played := time.Date(2026, time.December, 1, 20, 0, 0, 0, time.UTC)

	// tests lists what the server returns with the counts the dialog should then receive.
	tests := []struct {
		name   string
		err    error
		want   countedMsg
		listed bool
	}{
		{
			name: "both", listed: true, err: nil,
			want: countedMsg{
				ref: ask.Track.Ref, gofi: catalog.PlayCount{Last: played, Count: 12},
				server: catalog.PlayCount{Last: played, Count: 48}, served: true,
			},
		},
		{
			name: "unknown to the server", listed: true, err: source.ErrUnknownTrack,
			want: countedMsg{
				ref: ask.Track.Ref, gofi: catalog.PlayCount{Last: played, Count: 12},
				server: catalog.PlayCount{}, served: true,
			},
		},
		{
			name: "server fails", listed: true, err: errors.New("down"),
			want: countedMsg{
				ref: ask.Track.Ref, gofi: catalog.PlayCount{Last: played, Count: 12},
				server: catalog.PlayCount{}, served: false,
			},
		},
		{
			name: "not listed", listed: false, err: nil,
			want: countedMsg{
				ref: ask.Track.Ref, gofi: catalog.PlayCount{Last: played, Count: 12},
				server: catalog.PlayCount{}, served: false,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			plays := mocks.NewMockHistory(t)
			plays.EXPECT().PlayCount(mock.Anything, key).Return(catalog.PlayCount{Last: played, Count: 12}, nil).Once()

			srcs := mocks.NewMockSources(t)
			conn := source.Connection{PlayCount: func(context.Context, *catalog.Track) (catalog.PlayCount, error) {
				if tt.err != nil {
					return catalog.PlayCount{}, tt.err
				}

				return catalog.PlayCount{Last: played, Count: 48}, nil
			}}
			srcs.EXPECT().ByKey(ask.Track.Source).Return(conn, tt.listed).Once()

			_, cmd, ok := Spec(Deps{History: plays, Sources: srcs}).Open(testRuntime(t), ask)
			require.True(t, ok)
			require.NotNil(t, cmd)
			assert.Equal(t, tt.want, cmd())
		})
	}
}
