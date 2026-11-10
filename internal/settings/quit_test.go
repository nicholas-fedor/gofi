// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestQuitsServe covers reading what q does: the default closes the TUI, and quit makes q quit
// gofi serve. A failed read, here of settings that do not define ui.q, is reported with the key.
func TestQuitsServe(t *testing.T) {
	t.Parallel()

	cfg := newBuiltinSettings(t)

	quits, err := QuitsServe(t.Context(), cfg)
	require.NoError(t, err)
	assert.False(t, quits, "the default closes the TUI")

	_, err = cfg.Set(t.Context(), QActionKey, []string{quitsServe})
	require.NoError(t, err)

	quits, err = QuitsServe(t.Context(), cfg)
	require.NoError(t, err)
	assert.True(t, quits)

	_, err = QuitsServe(t.Context(), New(nil, NewRegistry(nil)))
	require.ErrorIs(t, err, ErrUnknownKey)
	assert.ErrorContains(t, err, QActionKey)
}

// errLocked is the failure a [lockedReader] returns.
var errLocked = errors.New("database locked")

// textReader is settings that hold one text for every key, under the key's built-in definition.
type textReader struct {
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
//   - Value: the value, with the fixed text and the key's definition.
//   - error: the lookup failure of a key no built-in setting has.
func (r textReader) Get(_ context.Context, key string) (Value, error) {
	def, err := Builtin().Lookup(key)
	if err != nil {
		return Value{}, err
	}

	return Value{Text: r.text, Def: def, Default: false}, nil
}

// lockedReader is settings that cannot be read.
type lockedReader struct{}

// Get fails.
//
// Returns:
//   - Value: always the zero value.
//   - error: always [errLocked].
func (lockedReader) Get(context.Context, string) (Value, error) {
	return Value{}, errLocked
}

// TestLocalSearch covers reading search.local: a boolean reads as itself, and a value that is not
// a boolean or a failed read is reported with the key.
func TestLocalSearch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		cfg     Reader
		wantErr error
		name    string
		want    bool
		failed  bool
	}{
		{name: "off", cfg: textReader{text: TextFalse}, want: false},
		{name: "on", cfg: textReader{text: TextTrue}, want: true},
		{name: "not a boolean", cfg: textReader{text: "maybe"}, failed: true},
		{name: "unreadable", cfg: lockedReader{}, wantErr: errLocked, failed: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			on, err := LocalSearch(t.Context(), tt.cfg)
			if !tt.failed {
				require.NoError(t, err)
				assert.Equal(t, tt.want, on)

				return
			}

			require.ErrorContains(t, err, SearchLocalKey)

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}
