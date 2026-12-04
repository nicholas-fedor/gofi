// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfmtest

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFake covers the fake's answers to calls it refuses, over the network and in memory alike:
//   - a get.
//   - an unknown method.
//   - a session for a token not allowed.
//   - a scrobble without its timestamp.
//   - a wrong session key.
func TestFake(t *testing.T) {
	t.Parallel()

	fake := New(t, testAccount)

	resp, err := http.Get(fake.URL()) //nolint:noctx // A bare get is what the test refuses.
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	for _, client := range []*http.Client{http.DefaultClient, fake.Client()} {
		assert.Contains(t, post(t, client, fake, url.Values{"api_key": {"key"}, "method": {"user.getInfo"}}),
			`"error":6`)
		assert.Contains(t, post(t, client, fake, url.Values{
			"api_key": {"key"}, "method": {"auth.getSession"}, "token": {"none"},
		}), `"error":14`)
		assert.Contains(t, post(t, client, fake, url.Values{
			"api_key": {"key"}, "method": {"track.scrobble"}, "sk": {"session"}, "artist[0]": {"A"}, "track[0]": {"T"},
		}), `"error":6`)
		assert.Contains(t, post(t, client, fake, url.Values{
			"api_key": {"key"}, "method": {"track.scrobble"}, "sk": {"wrong"},
		}), `"error":9`)
	}

	assert.Empty(t, fake.Scrobbles())
	assert.Empty(t, fake.Batches())
}
