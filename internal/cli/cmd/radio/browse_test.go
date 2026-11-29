// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// TestBrowseList covers the tags, countries and languages with their station counts, most first,
// under a header. It also covers the limit, and every entry without one.
func TestBrowseList(t *testing.T) {
	t.Parallel()

	finder, _ := fakeFinder(t)

	var out bytes.Buffer

	require.NoError(t, browseList(t.Context(), &out, finder.Client, listTags, 1))
	assert.Equal(t, "TAG       STATIONS\neclectic  2\n", out.String())

	out.Reset()
	require.NoError(t, browseList(t.Context(), &out, finder.Client, listCountries, 0))
	assert.Contains(t, out.String(), "CODE  COUNTRY                       STATIONS\n")
	assert.Contains(t, out.String(), "FR    France                        2\n")
	assert.Contains(t, out.String(), "US    The United States Of America  2\n")

	out.Reset()
	require.NoError(t, browseList(t.Context(), &out, finder.Client, listLanguages, 0))
	assert.Contains(t, out.String(), "LANGUAGE  STATIONS\n")
	assert.Contains(t, out.String(), "french    2\n")
}

// TestBrowseListRefusals covers a list the directory does not keep and limits out of range,
// which ask the directory nothing. It also covers the directory failing.
func TestBrowseListRefusals(t *testing.T) {
	t.Parallel()

	finder, fake := fakeFinder(t)

	var out bytes.Buffer

	require.ErrorIs(t, browseList(t.Context(), &out, finder.Client, "genres", 0), errBadList)
	require.ErrorIs(t, browseList(t.Context(), &out, finder.Client, listTags, -1), errBadLimit)
	require.ErrorIs(t, browseList(t.Context(), &out, finder.Client, listTags, 1001), errBadLimit)
	assert.Empty(t, fake.Requests())

	fake.Fail(http.StatusInternalServerError)
	require.ErrorIs(t, browseList(t.Context(), &out, finder.Client, listLanguages, 0), directory.ErrUnavailable)
	assert.Empty(t, out.String())
}
