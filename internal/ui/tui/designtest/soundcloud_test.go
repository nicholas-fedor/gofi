// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
)

// TestSoundCloud covers the fake starting sign-ins that listen for the browser, adding the
// source once the browser approves, signing in again, renaming, failing a start, and keeping
// each call and each sign-in.
func TestSoundCloud(t *testing.T) {
	t.Parallel()

	adder := NewSoundCloud(t, "source")

	link, err := adder.StartSoundCloud(t.Context(), secrets.New(soundcloudtest.ClientID), secrets.New(soundcloudtest.ClientSecret))
	require.NoError(t, err)
	assert.True(t, Listening(t, link.Redirect()), "the sign-in listens for the browser")
	assert.Contains(t, adder.Fake.Approve(t, link.URL()), "code=")

	added := ApprovedWait(t, adder.Fake, link, func() tea.Msg {
		src, addErr := adder.AddSoundCloud(t.Context(), link)
		require.NoError(t, addErr)

		return src
	})
	assert.Equal(t, "source", added)

	again, err := adder.StartSoundCloudAgain(t.Context(), "soundcloud:6")
	require.NoError(t, err)
	require.Len(t, adder.Links(), 2)

	stopped, stop := context.WithCancel(t.Context())
	stop()

	_, err = adder.RelinkSoundCloud(stopped, "soundcloud:6", again)
	require.Error(t, err, "a wait whose context ended fails")

	_, err = adder.AddSoundCloud(stopped, again)
	require.Error(t, err)

	acct, err := adder.RenameSoundCloud(t.Context(), "soundcloud:6", "work")
	require.NoError(t, err)
	assert.Equal(t, accounts.KindSoundCloud, acct.Kind)
	assert.Equal(t, "work", acct.Name)

	adder.StartErr = errTest

	_, err = adder.StartSoundCloud(t.Context(), secrets.New("id"), secrets.New("secret"))
	require.ErrorIs(t, err, errTest)

	require.NoError(t, again.Close())
	assert.False(t, Listening(t, again.Redirect()), "a closed sign-in stops listening")

	assert.Equal(t, []string{
		"start " + soundcloudtest.ClientID, "add nick", "start again soundcloud:6", "rename soundcloud:6 work", "start id",
	}, adder.Called())
}
