// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestResult covers what an API key login reports: the key alone as its credentials, its API
// version for a server that names no software, and the fallback name.
func TestResult(t *testing.T) {
	t.Parallel()

	auth := APIKeyAuth(secrets.New("key-1"))
	found := result("https://music.example", &auth, &Login{Software: Software{Type: "", API: "1.16.1"}, Albums: 3})
	assert.Equal(t, []string{"apikey"}, keysOf(found.Secrets))
	assert.Equal(t, "Subsonic API 1.16.1", found.Summary, "a server that names no software names its API")
	assert.Equal(t, Name, found.Name)
	assert.Equal(t, 3, found.Albums)
}

// TestServerName covers naming a server after its software, kept to what a source name allows,
// and the fallback for software that leaves nothing or names the local files.
func TestServerName(t *testing.T) {
	t.Parallel()

	for software, want := range map[string]string{
		"navidrome":         "Navidrome",
		"Airsonic Advanced": "Airsonic-Advanced",
		"gonic/0.16":        "Gonic0.16",
		"":                  Name,
		"Ñandú":             "And",
		"_.":                Name,
		"local":             Name,
	} {
		assert.Equal(t, want, serverName(software, Name), software)
	}
}

// keysOf returns the field names of credentials.
//
// Parameters:
//   - fields: the credentials.
//
// Returns:
//   - []string: the names, in no order.
func keysOf(fields map[string]secrets.Secret) []string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}

	return keys
}
