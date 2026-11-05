// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud_test

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestNoSecretsLeak covers everything a SoundCloud source hands out through its exported API
// alone. It runs from a sign-in pasted by hand to playing and failing to play every track of the
// fake's catalog. The link, the account the database records, the listings, the refs, the
// streams' names and every error hold no client secret, token, code or signed CDN address. The
// secrets reach the in-memory store alone, as three items. The CDN never sees the token.
func TestNoSecretsLeak(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	fake := soundcloudtest.New(t, &soundcloudtest.Options{PageSize: 2})
	creds := secretstest.NewMemory()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	app := &signin.Inputs{Text: nil, Secrets: map[string]secrets.Secret{
		soundcloudkind.FieldClientID:     secrets.New(soundcloudtest.ClientID),
		soundcloudkind.FieldClientSecret: secrets.New(soundcloudtest.ClientSecret),
	}}

	flow, err := soundcloud.Kind{Listen: "127.0.0.1:0", Base: ""}.Begin(ctx, soundcloudkind.MethodApp, app, nil, nil,
		fake.Client())
	require.NoError(t, err)

	t.Cleanup(func() { _ = flow.Close() })

	step, err := flow.Next(ctx)
	require.NoError(t, err)

	prompt, ok := step.(signin.Prompt)
	require.True(t, ok)

	var handed []string

	handed = append(handed, prompt.URL, prompt.Redirect)

	browser := fake.Client()
	browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, prompt.URL, http.NoBody)
	require.NoError(t, err)

	resp, err := browser.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	require.NoError(t, prompt.Paste(ctx, resp.Header.Get("Location")))

	signedIn, err := signin.Finish(ctx, flow)
	require.NoError(t, err)

	acct, err := accounts.Record(ctx, db, creds, accounts.KindSoundCloud, soundcloudkind.Name, &signedIn)
	require.NoError(t, err)

	found, err := accounts.Find(ctx, db, soundcloudkind.Name)
	require.NoError(t, err)

	handed = append(handed, fmt.Sprint(found))
	assert.Len(t, creds.Items(), 3, "the client ID, the client secret and the refresh token")

	src, err := soundcloud.Connect(ctx, creds, &acct, fake.Client(), "")
	require.NoError(t, err)

	lists, err := src.Playlists(ctx, media.ListQuery{Offset: 0, Limit: 50})
	require.NoError(t, err)

	handed = append(handed, fmt.Sprint(lists))

	for _, list := range lists.Items {
		tracks, listErr := src.PlaylistTracks(ctx, list.Ref)
		require.NoError(t, listErr)

		handed = append(handed, fmt.Sprint(tracks))
	}

	results, err := src.Search(ctx, "a", media.KindAll, 20)
	require.NoError(t, err)

	handed = append(handed, fmt.Sprint(results))

	for _, track := range soundcloudtest.Catalog() {
		stream, openErr := src.Open(ctx, soundcloudtest.TrackURN(track.ID))
		if openErr != nil {
			handed = append(handed, openErr.Error())

			continue
		}

		handed = append(handed, stream.Codec.String())
		require.NoError(t, stream.Body.Close())

		image, _, artErr := src.Art(ctx, soundcloudtest.TrackURN(track.ID))
		if artErr == nil {
			_, _ = io.Copy(io.Discard, image)
			_ = image.Close()
		}
	}

	fake.Change(func(opts *soundcloudtest.Options) { opts.Revoked = true })
	fake.DropAccess()

	_, err = src.Describe(ctx)
	require.Error(t, err)

	handed = append(handed, err.Error())

	for _, text := range handed {
		for _, secret := range []string{
			soundcloudtest.ClientSecret, soundcloudtest.AccessPrefix, soundcloudtest.RefreshPrefix,
			soundcloudtest.CodePrefix, soundcloudtest.Signature, "Policy=",
		} {
			assert.NotContains(t, text, secret, "%q holds %q", text, secret)
		}
	}

	assert.Zero(t, fake.Leaks(), "the CDN never sees the token")
}
