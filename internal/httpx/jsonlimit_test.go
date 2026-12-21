// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLimitJSON covers JSON within the limit passing through whole and one value too many failing.
// Braces and brackets inside strings are not counted, even in strings with escaped quotes.
func TestLimitJSON(t *testing.T) {
	t.Parallel()

	// tests lists JSON, the limit, and whether reading it fails.
	tests := []struct {
		name  string
		json  string
		limit int
		fails bool
	}{
		{name: "within", json: `[{"a":1},{"b":[2]}]`, limit: 4},
		{name: "one too many", json: `[{"a":1},{"b":[2]}]`, limit: 3, fails: true},
		{name: "empty objects", json: `[` + strings.Repeat(`{},`, 99) + `{}]`, limit: 100, fails: true},
		{name: "strings", json: `{"t":"{[{[","u":"\"{["}`, limit: 1},
		{name: "escaped backslash", json: `{"t":"\\","u":"{"}`, limit: 1},
		{name: "scalar", json: `"[{"`, limit: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := io.ReadAll(LimitJSON(strings.NewReader(tt.json), tt.limit))
			if tt.fails {
				require.ErrorIs(t, err, errTooManyValues)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.json, string(got))
		})
	}
}

// TestLimitJSONReader covers the reader under iotest's checks, one byte at a time and with errors.
// The count continues from one read to the next, and io.EOF comes back bare.
func TestLimitJSONReader(t *testing.T) {
	t.Parallel()

	content := `{"a":["x\"]",{"b":"\\"}]}`

	require.NoError(t, iotest.TestReader(LimitJSON(strings.NewReader(content), 3), []byte(content)))

	got, err := io.ReadAll(LimitJSON(iotest.OneByteReader(strings.NewReader(content)), 3))
	require.NoError(t, err)
	assert.Equal(t, content, string(got))

	_, err = io.ReadAll(LimitJSON(iotest.OneByteReader(strings.NewReader(content)), 2))
	require.ErrorIs(t, err, errTooManyValues)
}

// TestLimitJSONDecode covers a decoder over a limited body failing on too many values.
func TestLimitJSONDecode(t *testing.T) {
	t.Parallel()

	var out []struct {
		A string `json:"a"`
		B string `json:"b"`
	}

	err := json.NewDecoder(LimitJSON(strings.NewReader(`[{},{},{}]`), 3)).Decode(&out)
	require.ErrorIs(t, err, errTooManyValues)
}
