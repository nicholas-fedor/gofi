// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiocli

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
)

// TestBrowse covers the tags, countries and languages with their station counts under a
// header, most first, the limit, and every entry without one.
func TestBrowse(t *testing.T) {
	t.Parallel()

	finder, _ := newFinder(t)

	var out bytes.Buffer

	require.NoError(t, finder.Browse(t.Context(), &out, ListTags, 1))
	assert.Equal(t, "TAG       STATIONS\neclectic  2\n", out.String())

	out.Reset()
	require.NoError(t, finder.Browse(t.Context(), &out, ListCountries, 0))
	assert.Contains(t, out.String(), "CODE  COUNTRY                       STATIONS\n")
	assert.Contains(t, out.String(), "FR    France                        2\n")
	assert.Contains(t, out.String(), "US    The United States Of America  2\n")

	out.Reset()
	require.NoError(t, finder.Browse(t.Context(), &out, ListLanguages, 0))
	assert.Contains(t, out.String(), "LANGUAGE  STATIONS\n")
	assert.Contains(t, out.String(), "french    2\n")
}

// TestBrowseRefusals covers a list the directory does not keep and limits out of range, which
// ask the directory nothing, and the directory failing.
func TestBrowseRefusals(t *testing.T) {
	t.Parallel()

	finder, fake := newFinder(t)

	var out bytes.Buffer

	require.ErrorIs(t, finder.Browse(t.Context(), &out, "genres", 0), ErrBadList)
	require.ErrorIs(t, finder.Browse(t.Context(), &out, ListTags, -1), ErrBadLimit)
	require.ErrorIs(t, finder.Browse(t.Context(), &out, ListTags, 1001), ErrBadLimit)
	assert.Empty(t, fake.Requests())

	fake.Fail(http.StatusInternalServerError)
	require.ErrorIs(t, finder.Browse(t.Context(), &out, ListLanguages, 0), browser.ErrUnavailable)
	assert.Empty(t, out.String())
}
