// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"bytes"
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// TestCheck covers the check of the servers no call has told the status of. A server that answers
// reads connected, and one that fails reads offline with its failure logged. One that could not be
// built reads its failure, and one without a test is left unchecked.
//
// Each is checked once, and a message that is no check's outcome is left alone.
func TestCheck(t *testing.T) {
	t.Parallel()

	list := MockSources(t, 4)
	list[0].Test = func(context.Context) (source.Tested, error) { return source.Tested{}, nil }
	list[1].Test = func(context.Context) (source.Tested, error) { return source.Tested{}, errUnreachable }
	list[2].Err = source.ErrSignIn

	follower := sourcelist.NewFollower(nil)
	follower.Take(&source.Listing{
		Builds: map[string]uint64{list[0].Key: 1, list[1].Key: 1, list[2].Key: 1, list[3].Key: 1}, Sources: list,
	})

	sources := NewSources(t.Context(), follower)

	var out bytes.Buffer

	log := zerolog.New(&out)

	cmd := sources.Check(ask.Under(t.Context()))
	require.NotNil(t, cmd)

	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok)

	for _, each := range batch {
		assert.True(t, sources.LandCheck(each(), &log))
	}

	want := []source.Status{source.StatusConnected, source.StatusOffline, source.StatusSignIn, source.StatusUnchecked}
	for i, status := range want {
		got, _ := follower.ByKey(list[i].Key)
		assert.Equal(t, status, got.Status, list[i].Key)
	}

	assert.Contains(t, out.String(), "source check failed")
	assert.Nil(t, sources.Check(ask.Under(t.Context())), "each server is checked once")
	assert.False(t, sources.LandCheck(tea.KeyPressMsg{}, &log))
}
