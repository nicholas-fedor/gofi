// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLevelUnmarshal covers decoding the loudness values of an audio stream: numbers, numeric
// strings, null, text that is not a number, and a value the server leaves out, none of which
// fails the stream.
func TestLevelUnmarshal(t *testing.T) {
	t.Parallel()

	// tests lists each stream's JSON and the gain it decodes to.
	tests := []struct {
		// name names the case.
		name string
		// body is the stream's JSON.
		body string
		// want is the decoded gain.
		want Level
	}{
		{name: "number", body: `{"gain": -3.91}`, want: Level{Value: -3.91, Known: true}},
		{name: "string", body: `{"gain": "-3.91"}`, want: Level{Value: -3.91, Known: true}},
		{name: "padded string", body: `{"gain": " 0.5 "}`, want: Level{Value: 0.5, Known: true}},
		{name: "null", body: `{"gain": null}`, want: Level{}},
		{name: "text", body: `{"gain": "loud"}`, want: Level{}},
		{name: "object", body: `{"gain": {}}`, want: Level{}},
		{name: "absent", body: `{}`, want: Level{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var stream Stream
			require.NoError(t, json.Unmarshal([]byte(tt.body), &stream))
			assert.Equal(t, tt.want, stream.Gain)
		})
	}
}

// TestLevelGet covers handing on a value the server sent, and nil for one it did not.
func TestLevelGet(t *testing.T) {
	t.Parallel()

	got := (&Level{Value: 0.98, Known: true}).Get()
	require.NotNil(t, got)
	assert.InDelta(t, 0.98, *got, 0)
	assert.Nil(t, (&Level{}).Get())
}
