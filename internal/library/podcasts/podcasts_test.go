// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
)

// TestFind covers naming a podcast:
//   - its title in any case.
//   - a part of it that only one title holds.
//   - its feed address.
//   - a part that several titles hold, refused with the titles it matches.
//   - a name nothing matches, refused.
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
		{name: "Song", want: 0, err: errAmbiguous},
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

// TestListAndGet covers listing the podcasts by title with their episode counts. It also covers
// getting one by its ID.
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

// TestUnixTime covers the zero time standing for an unknown time in the database.
func TestUnixTime(t *testing.T) {
	t.Parallel()

	assert.True(t, unixTime(0).IsZero())
	assert.Zero(t, unixSeconds(time.Time{}))
	assert.Equal(t, int64(1000), unixSeconds(unixTime(1000)))
}

// TestShareable covers the feeds a list has by default, which are the public podcasts'. A
// private podcast and a row that still has an address with credentials in it are left out and
// counted.
func TestShareable(t *testing.T) {
	t.Parallel()

	all := []Podcast{
		{Title: "Public", FeedURL: "https://feeds.example/public.xml"},
		{Title: "Private", FeedURL: "https://feeds.example/private.xml#0123456789abcdef", Private: true},
		{Title: "Legacy", FeedURL: "https://feeds.example/legacy.xml?auth=" + testToken},
	}

	public, left := Shareable(all)
	assert.Equal(t, 2, left)
	assert.Equal(t, []feed.Outline{{Title: "Public", URL: "https://feeds.example/public.xml"}}, public)
}

// TestRevealed covers a list the user asks to hold the private feeds:
//   - each private podcast's feed gets its full address from the secrets store.
//   - a podcast whose row has its own address keeps it.
//   - the podcasts given stay as they were.
//   - a missing item fails, naming the podcast without an address.
func TestRevealed(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	creds := secretstest.NewMemory()
	require.NoError(t, creds.Set(ctx, map[string]secrets.Secret{private.FeedItem(2): secrets.New("https://feeds.example/private.xml?auth=" + testToken)}))

	all := []Podcast{
		{ID: 1, Title: "Public", FeedURL: "https://feeds.example/public.xml"},
		{ID: 2, Title: "Private", FeedURL: "https://feeds.example/private.xml#0123456789abcdef", Private: true},
	}

	revealed, err := Revealed(ctx, creds, all)
	require.NoError(t, err)
	assert.Equal(t, []feed.Outline{
		{Title: "Public", URL: "https://feeds.example/public.xml"},
		{Title: "Private", URL: "https://feeds.example/private.xml?auth=" + testToken},
	}, revealed)
	assert.Equal(t, "https://feeds.example/private.xml#0123456789abcdef", all[1].FeedURL)

	_, err = Revealed(ctx, secretstest.NewMemory(), all)
	require.ErrorIs(t, err, secrets.ErrNotFound)
	assert.Contains(t, err.Error(), "Private")
}
