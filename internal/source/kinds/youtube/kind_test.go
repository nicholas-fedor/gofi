// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
)

// TestCookiesInputs covers the inputs that name a browser and its profile and the ones that read
// no cookies. It also covers the room each leaves for a Google account's client.
func TestCookiesInputs(t *testing.T) {
	t.Parallel()

	brave := CookiesInputs(&browsers.Cookies{Browser: "brave", Profile: "Work"})
	assert.Equal(t, map[string]string{FieldBrowser: "brave", FieldProfile: "Work"}, brave.Text)
	assert.NotNil(t, brave.Secrets)

	none := CookiesInputs(nil)
	assert.Equal(t, map[string]string{FieldBrowser: ""}, none.Text)
}

// TestGoogleFields covers the credential fields of a Google account, a fresh list each call.
func TestGoogleFields(t *testing.T) {
	t.Parallel()

	fields := GoogleFields()
	assert.Equal(t, []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken}, fields)

	fields[0] = "changed"
	assert.Equal(t, signin.FieldClientID, GoogleFields()[0])
}
