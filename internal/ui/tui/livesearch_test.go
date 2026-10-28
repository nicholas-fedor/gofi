// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"context"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// fixedReader is settings that hold one text for every key, under the key's definition.
type fixedReader struct {
	// text is the value of every key.
	text string
}

// Get returns the fixed text.
//
// Parameters:
//   - _: unused.
//   - key: the setting.
//
// Returns:
//   - settings.Value: the value, with the fixed text and the key's definition.
//   - error: the lookup failure of a key no setting has.
func (r fixedReader) Get(_ context.Context, key string) (settings.Value, error) {
	def, err := settings.Builtin().Lookup(key)
	if err != nil {
		return settings.Value{}, err
	}

	return settings.Value{Text: r.text, Def: def, Default: false}, nil
}

// TestReadLocalSearch covers reading search.local: a boolean reads as itself, and a failed read
// or a value that is not a boolean is reported with the key.
func TestReadLocalSearch(t *testing.T) {
	t.Parallel()

	on, err := readLocalSearch(t.Context(), fixedReader{text: "false"})
	require.NoError(t, err)
	assert.False(t, on)

	on, err = readLocalSearch(t.Context(), fixedReader{text: "true"})
	require.NoError(t, err)
	assert.True(t, on)

	_, err = readLocalSearch(t.Context(), fixedReader{text: "maybe"})
	require.ErrorContains(t, err, settings.SearchLocalKey)

	_, err = readLocalSearch(t.Context(), failingReader{})
	require.ErrorIs(t, err, errUnreadable)
}

// TestApplyLocalSearch covers putting the music folders in search or leaving them out of the
// sources listed as search.local says, the servers left as they are, and a setting that cannot
// be read, which leaves the folders as listed with a warning in the log.
func TestApplyLocalSearch(t *testing.T) {
	t.Parallel()

	listed := func() []source.Connection {
		return []source.Connection{
			{Key: source.LocalKey, InSearch: true},
			{Key: "subsonic:2", InSearch: true},
		}
	}

	var logged bytes.Buffer

	log := zerolog.New(&logged)

	off := listed()
	applyLocalSearch(t.Context(), off, fixedReader{text: "false"}, &log)
	assert.False(t, off[0].InSearch)
	assert.True(t, off[1].InSearch, "a server keeps its own place in search")
	assert.Empty(t, logged.String())

	unread := listed()
	applyLocalSearch(t.Context(), unread, failingReader{}, &log)
	assert.True(t, unread[0].InSearch)
	assert.Contains(t, logged.String(), "the music folders stay in search")
}

// notInSearchWord is how a card says a search of every source leaves its source out.
const notInSearchWord = "not in search"

// TestLocalSearchInModel covers the model following search.local after a change made elsewhere,
// such as through gofi config set: the music folders leave search and join it again, which the
// search's members and the Local card on the Sources view show at once, and the server's place in
// search stays as it was.
func TestLocalSearchInModel(t *testing.T) {
	t.Parallel()

	m, _ := sourcesModel(t)

	pressAndLoad(t, m, tabPress(tabSources))
	require.NotContains(t, plainFrame(m), notInSearchWord)

	_, cmd := m.Update(localSearchMsg{on: false})
	assert.Nil(t, cmd)

	src, ok := m.lineup.byKey(source.LocalKey)
	require.True(t, ok)
	assert.False(t, src.InSearch)
	assert.False(t, m.lineup.participants()[0].InSearch, "the search leaves the music folders out")
	assert.True(t, m.lineup.participants()[1].InSearch, "the server stays in search")
	assert.Contains(t, plainFrame(m), notInSearchWord, "the Local card says so")

	m.Update(localSearchMsg{on: false})
	assert.False(t, m.lineup.participants()[0].InSearch, "the same value changes nothing")

	m.Update(localSearchMsg{on: true})
	assert.True(t, m.lineup.participants()[0].InSearch, "the music folders join search again")
	assert.NotContains(t, plainFrame(m), notInSearchWord)
}
