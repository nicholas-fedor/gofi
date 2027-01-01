// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// TestResult covers the result of a login with an API key, whose credentials are the key alone and whose user
// is a detail. A server that reports no software is summed up by its API version and gets the fallback name.
func TestResult(t *testing.T) {
	t.Parallel()

	auth := api.APIKeyAuth(secrets.New("key-1"))
	found := result("https://music.example", &auth, &api.Login{Software: api.Software{Type: "", API: "1.16.1"}, KeyUser: "nick", Albums: 3})
	assert.Equal(t, map[string]string{extraKeyUser: "nick"}, found.Extra)
	assert.Empty(t, found.User, "an API key takes no user")
	assert.Equal(t, []string{"apikey"}, keysOf(found.Secrets))
	assert.Equal(t, "Subsonic API 1.16.1", found.Summary, "a server that names no software names its API")
	assert.Equal(t, fallbackName, found.Name)
	assert.Equal(t, 3, found.Albums)
}

// TestServerName covers naming a server after its software, kept to what a source name allows. It
// also covers the fallback for software that leaves nothing or names the local files.
func TestServerName(t *testing.T) {
	t.Parallel()

	for software, want := range map[string]string{
		"navidrome":         "Navidrome",
		"Airsonic Advanced": "Airsonic-Advanced",
		"gonic/0.16":        "Gonic0.16",
		"":                  fallbackName,
		"Ñandú":             "And",
		"_.":                fallbackName,
		"local":             fallbackName,
	} {
		assert.Equal(t, want, serverName(software, fallbackName), software)
	}
}
