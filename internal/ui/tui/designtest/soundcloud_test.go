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
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
)

// TestSoundCloud covers the fake starting sign-ins that listen for the browser, and adding the
// source once the browser approves. It covers signing in again, renaming and failing a start. It
// also covers keeping each call and each sign-in's first step.
func TestSoundCloud(t *testing.T) {
	t.Parallel()

	adder, ctx := NewSoundCloud(t, &source.Connection{Key: "soundcloud:6"}), t.Context()
	app := &signin.Inputs{Text: nil, Secrets: map[string]secrets.Secret{
		soundcloudkind.FieldClientID:     secrets.New(soundcloudtest.ClientID),
		soundcloudkind.FieldClientSecret: secrets.New(soundcloudtest.ClientSecret),
	}}

	flow, err := adder.Begin(ctx, accounts.KindSoundCloud, soundcloudkind.MethodApp, app)
	require.NoError(t, err)

	_, err = flow.Next(ctx)
	require.NoError(t, err)
	require.Len(t, adder.Prompts(), 1)

	prompt := adder.Prompts()[0]
	assert.True(t, Listening(t, prompt.Redirect), "the sign-in listens for the browser")
	assert.Contains(t, adder.Fake.Approve(t, prompt.URL), "code=")

	added := ApprovedWait(t, adder.Fake, prompt.URL, func() tea.Msg {
		src, _, addErr := adder.Add(ctx, accounts.KindSoundCloud, flow)
		require.NoError(t, addErr)

		return src
	})
	assert.Equal(t, adder.Source, added)

	again, err := adder.BeginAgain(ctx, "soundcloud:6", soundcloudkind.MethodApp, nil)
	require.NoError(t, err)

	_, err = again.Next(ctx)
	require.NoError(t, err)

	stopped, stop := context.WithCancel(ctx)
	stop()

	_, err = adder.SignInAgain(stopped, "soundcloud:6", again)
	require.Error(t, err, "a wait whose context ended fails")

	acct, err := adder.Rename(ctx, "soundcloud:6", "work")
	require.NoError(t, err)
	assert.Equal(t, accounts.KindSoundCloud, acct.Kind)
	assert.Equal(t, "work", acct.Name)

	adder.StartErr = errTest

	_, err = adder.Begin(ctx, accounts.KindSoundCloud, soundcloudkind.MethodApp, app)
	require.ErrorIs(t, err, errTest)

	require.NoError(t, again.Close())
	assert.False(t, Listening(t, adder.Prompts()[1].Redirect), "a closed sign-in stops listening")

	assert.Equal(t, []string{
		"start " + soundcloudtest.ClientID, "add nick", "start again soundcloud:6", "rename soundcloud:6 work",
		"start " + soundcloudtest.ClientID,
	}, adder.Called())
}
