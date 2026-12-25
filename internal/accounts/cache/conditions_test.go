// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestWhile covers the tracks of an album that a source can read in several ways, where only the first one is
// slow:
//   - A late answer read in an earlier way leaves the kept one in place.
//   - A kept answer is not given again once the way changes.
//   - A read without a cache works.
func TestWhile(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var (
			way, reads atomic.Int32
			wg         sync.WaitGroup
		)

		cached := newBrowser(newFakeBrowser(), DefaultTTL, DefaultRows)

		read := func(ctx context.Context, _ string) ([]catalog.Track, error) {
			chosen := way.Load()

			While(ctx, func() bool { return way.Load() == chosen })
			reads.Add(1)

			if chosen == 0 {
				time.Sleep(time.Second)
			}

			return []catalog.Track{{Number: int(chosen)}}, nil
		}

		// opened returns the way the album's tracks were read.
		opened := func() int {
			tracks, err := cached.trackList(t.Context(), kindAlbumTracks, "album", read)
			if err != nil || len(tracks) != 1 {
				t.Errorf("got %d tracks and the error %v", len(tracks), err)

				return -1
			}

			return tracks[0].Number
		}

		wg.Go(func() { assert.Equal(t, 0, opened()) })
		synctest.Wait()

		way.Store(1)
		assert.Equal(t, 1, opened())
		wg.Wait()
		assert.Equal(t, 1, opened())
		assert.Equal(t, int32(2), reads.Load(), "the late answer leaves the kept one in place")

		way.Store(2)
		assert.Equal(t, 2, opened())
		assert.Equal(t, 2, opened())
		assert.Equal(t, int32(3), reads.Load())

		_, err := read(t.Context(), "album")
		require.NoError(t, err)
	})
}
