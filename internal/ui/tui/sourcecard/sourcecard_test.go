// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecard

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// TestBackendName covers where the credentials are kept, by the secrets.backend setting. It also
// covers a setting that names no known place, which shows as it is.
func TestBackendName(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "OS keyring", BackendName(secrets.BackendKeyring))
	assert.Equal(t, "encrypted file", BackendName(secrets.BackendFile))
	assert.Equal(t, "vault", BackendName("vault"))
}

// TestPolling covers the copy of a music folder checked on a timer.
func TestPolling(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "checking every 15 min", Polling(15))
}

// TestKindName covers the kind a source shows:
//   - files for the local files.
//   - the name of a known kind of server or account.
//   - an unknown kind as it is.
func TestKindName(t *testing.T) {
	t.Parallel()

	assert.Equal(t, FilesCopy, (&Source{Local: true}).KindName())
	assert.Equal(t, "Subsonic", (&Source{Kind: accounts.KindSubsonic}).KindName())
	assert.Equal(t, "Jellyfin", KindLabel(accounts.KindJellyfin))
	assert.Equal(t, "Plex", KindLabel(accounts.KindPlex))
	assert.Equal(t, "YouTube", KindLabel(accounts.KindYouTube))
	assert.Equal(t, "SoundCloud", KindLabel(accounts.KindSoundCloud))
	assert.Equal(t, "mystery", KindLabel("mystery"))
}

// TestSearchWord covers a source's place in a search of every source.
func TestSearchWord(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "in search", (&Source{InSearch: true}).SearchWord())
	assert.Equal(t, "not in search", (&Source{InSearch: false}).SearchWord())
}
