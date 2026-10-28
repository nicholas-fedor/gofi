// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestForwardListings covers each listing of the registry reaching the program as a
// sourcesListedMsg, the forwarding ending once the registry closes the channel or the context
// ends, and a model without a registry forwarding nothing.
func TestForwardListings(t *testing.T) {
	t.Parallel()

	listings := make(chan source.Listing, 1)
	sent := make(chan tea.Msg, 1)
	done := make(chan struct{})

	go func() {
		defer close(done)

		forwardListings(t.Context(), listings, func(msg tea.Msg) { sent <- msg })
	}()

	listing := source.Listing{Builds: map[string]uint64{"s0": 1}, Sources: nil}
	listings <- listing

	assert.Equal(t, tea.Msg(sourcesListedMsg{listing: listing}), <-sent)

	close(listings)
	<-done

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	forwardListings(ctx, make(chan source.Listing), func(tea.Msg) { t.Error("an ended forwarding sends nothing") })
	forwardListings(t.Context(), nil, func(tea.Msg) { t.Error("no registry sends nothing") })
}

// TestNewFollowsRegistry covers a TUI that follows the source registry: a source added through
// the running gofi, such as by gofi source add, shows without a restart, and a removed active
// source makes the next one active and lists it.
func TestNewFollowsRegistry(t *testing.T) {
	t.Parallel()

	_, opts := sessionOptions(t, zerolog.Nop())

	registry, ok := opts.Sources.(*source.Registry)
	require.True(t, ok)

	m, err := New(t.Context(), nil, opts)
	require.NoError(t, err)

	<-m.listings

	registry.Put(&source.Connection{
		Key: "subsonic:9", Name: "Den", Kind: "subsonic", Status: source.StatusUnchecked, InSearch: true,
	})

	m.liveMsg(sourcesListedMsg{listing: <-m.listings})

	_, ok = m.lineup.byKey("subsonic:9")
	assert.True(t, ok, "a source added elsewhere shows")

	registry.Remove(source.LocalKey)

	cmd, handled := m.liveMsg(sourcesListedMsg{listing: <-m.listings})
	assert.True(t, handled)
	assert.NotNil(t, cmd, "the new active source lists")

	active, ok := m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, "subsonic:9", active.Key)
}
