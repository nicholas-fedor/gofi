// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/listenbrainztest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestSubmitDropsListensPastBounds covers a play whose listen breaks the bounds ListenBrainz
// documents for one listen.
//
// It is dropped alone and the others go out in one submission. A batch of such plays alone sends
// nothing.
func TestSubmitDropsListensPastBounds(t *testing.T) {
	t.Parallel()

	fake := listenbrainztest.New(t, testToken, testUser)

	sender, err := NewService(fake.URL()).Open([]secrets.Secret{secrets.New(testToken)}, httpx.NewClient())
	require.NoError(t, err)

	play := func(title string, at time.Time) scrobble.Play {
		return scrobble.Play{At: at, Track: scrobble.Track{
			Source: "local", Ref: "/music/" + title, Artist: "Massive Attack", Title: title, Album: "",
			Length: time.Minute, Radio: false,
		}}
	}
	huge := play(strings.Repeat("a", maxListenSize), angel.At)
	endless := play("Teardrop", angel.At)
	endless.Track.Length = (maxDurationMS + 1) * time.Millisecond

	outcomes, err := sender.Submit(t.Context(), []scrobble.Play{
		play("Angel", angel.At), huge, endless,
		play("Dissolved Girl", angel.At),
	})
	require.NoError(t, err)
	assert.Equal(t, []scrobble.Outcome{
		scrobble.OutcomeSent, scrobble.OutcomeDropped, scrobble.OutcomeDropped, scrobble.OutcomeSent,
	}, outcomes)

	got := fake.Submissions()
	require.Len(t, got, 1)
	require.Len(t, got[0].Listens, 2)
	assert.Equal(t, "Angel", got[0].Listens[0].Title)
	assert.Equal(t, "Dissolved Girl", got[0].Listens[1].Title)

	outcomes, err = sender.Submit(t.Context(), []scrobble.Play{huge, endless})
	require.NoError(t, err)
	assert.Equal(t, []scrobble.Outcome{scrobble.OutcomeDropped, scrobble.OutcomeDropped}, outcomes)
	assert.Len(t, fake.Submissions(), 1, "a batch with nothing within the bounds sends nothing")
}

// TestListenBrainzService covers what ListenBrainz declares:
//   - its names and its setting.
//   - its one credential.
//   - the most plays one submission takes.
//   - the plays it takes.
//
// The scrobbler knows it by those names, and the plays are any with an artist and a title, even a
// stream title's.
//
// Its sender needs a root it can call.
func TestListenBrainzService(t *testing.T) {
	t.Parallel()

	service := NewService(DefaultURL)

	assert.Equal(t, scrobble.ListenBrainz, service.Name())
	assert.Equal(t, "ListenBrainz", service.Label())
	assert.Equal(t, scrobble.LabelOf(scrobble.ListenBrainz), service.Label())
	assert.Equal(t, settings.ListenBrainz, service.Setting())
	assert.Equal(t, []string{itemListenBrainzToken}, service.Items())
	assert.Equal(t, []string{"scrobble/listenbrainz/token"}, service.Items(),
		"the item keeps its name, so a link stays readable")
	assert.Equal(t, 1000, service.Batch(), "one submit-listens request takes 1,000 listens")
	assert.True(t, service.Takes(&scrobble.Track{Source: "local", Artist: "Massive Attack", Title: "Angel"}))
	assert.True(t, service.Takes(&scrobble.Track{Source: "radio", Artist: "Bonobo", Title: "Kiara", Radio: true}))
	assert.False(t, service.Takes(&scrobble.Track{Source: "local", Title: "Untitled"}), "no artist")

	_, err := service.Open([]secrets.Secret{secrets.New(testToken)}, http.DefaultClient)
	require.NoError(t, err)

	_, err = NewService("ftp://listenbrainz").Open([]secrets.Secret{secrets.New(testToken)}, nil)
	require.Error(t, err)
}
