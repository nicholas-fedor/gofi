// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestReports covers the play reports: the server answers timeline and scrobble reports for a
// track it has and 404 for one it does not, and records each one in order.
func TestReports(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})
	token := fake.ServerToken()

	status, _ := send(t, fake, http.MethodGet, "/:/timeline?ratingKey=330&state=playing", token)
	assert.Equal(t, http.StatusOK, status)

	status, _ = send(t, fake, http.MethodGet, "/:/scrobble?key=330&identifier=com.plexapp.plugins.library", token)
	assert.Equal(t, http.StatusOK, status)

	status, _ = send(t, fake, http.MethodGet, "/:/scrobble?key=999", token)
	assert.Equal(t, http.StatusNotFound, status)

	assert.Equal(t, []string{
		"/:/timeline?ratingKey=330&state=playing",
		"/:/scrobble?key=330&identifier=com.plexapp.plugins.library",
		"/:/scrobble?key=999",
	}, fake.Reports())
}
