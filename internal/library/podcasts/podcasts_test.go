// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFind covers naming a podcast: its title in any case, a part of it that only one title
// holds, and its feed address, while a part that several titles hold is refused with the titles
// it matches, and a name nothing matches is refused.
func TestFind(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)

	_, one := addFeed(t, db, newFeedServer(t, rssWith("Song Exploder", "A=a")))
	_, two := addFeed(t, db, newFeedServer(t, rssWith("Song Exploder Extra", "B=b")))
	_, three := addFeed(t, db, newFeedServer(t, rssWith("Radiolab", "C=c")))

	tests := []struct {
		// name is what the command names.
		name string
		// want is the podcast's ID, or 0 for a refusal.
		want int64
		// err is the error expected.
		err error
	}{
		{name: "song exploder", want: one.ID, err: nil},
		{name: "  Extra ", want: two.ID, err: nil},
		{name: "radio", want: three.ID, err: nil},
		{name: three.FeedURL, want: three.ID, err: nil},
		{name: "Song", want: 0, err: ErrAmbiguous},
		{name: "nothing", want: 0, err: ErrNoPodcast},
		{name: "", want: 0, err: ErrNoPodcast},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			found, err := Find(ctx, db, tt.name)
			if tt.err != nil {
				require.ErrorIs(t, err, tt.err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, found.ID)
		})
	}

	_, err := Find(ctx, db, "Song")
	require.ErrorContains(t, err, "Song Exploder, Song Exploder Extra")
}

// TestListAndGet covers listing the podcasts by title with their episode counts, and getting
// one by its ID.
func TestListAndGet(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)

	_, zebra := addFeed(t, db, newFeedServer(t, rssWith("zebra", "A=a", "B=b")))
	_, apple := addFeed(t, db, newFeedServer(t, rssWith("Apple", "C=c")))

	all, err := List(ctx, db)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, []string{"Apple", "zebra"}, []string{all[0].Title, all[1].Title})
	assert.Equal(t, []int{1, 2}, []int{all[0].Episodes, all[1].Episodes})

	got, err := Get(ctx, db, zebra.ID)
	require.NoError(t, err)
	assert.Equal(t, "zebra", got.Title)
	assert.WithinDuration(t, time.Now(), got.Added, time.Minute)

	_, err = Get(ctx, db, apple.ID+zebra.ID)
	require.ErrorIs(t, err, ErrNoPodcast)
}

// TestCheckURL covers the addresses a feed may have.
func TestCheckURL(t *testing.T) {
	t.Parallel()

	require.NoError(t, CheckURL("https://feeds.example/show.xml"))
	require.NoError(t, CheckURL("http://192.168.1.5/feed"))
	require.ErrorIs(t, CheckURL("feeds.example/show.xml"), ErrBadURL)
	require.ErrorIs(t, CheckURL("file:///etc/passwd"), ErrBadURL)
	require.ErrorIs(t, CheckURL("http://"), ErrBadURL)
}

// TestUnixTime covers the zero time standing for an unknown time in the database.
func TestUnixTime(t *testing.T) {
	t.Parallel()

	assert.True(t, unixTime(0).IsZero())
	assert.Zero(t, unixSeconds(time.Time{}))
	assert.Equal(t, int64(1000), unixSeconds(unixTime(1000)))
}
