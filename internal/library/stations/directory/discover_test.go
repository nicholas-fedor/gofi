// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directory

import (
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory/mocks"
)

// errDNS is the failure that the tests' DNS lookups return.
var errDNS = errors.New("server misbehaving")

// TestDiscoverSRV covers the SRV record listing the servers at once:
//   - names lose their final dot and repeats.
//   - a port other than 443 stays in the URL.
//   - a name outside radio-browser.info is left out.
//   - the records that came with an error still count.
func TestDiscoverSRV(t *testing.T) {
	t.Parallel()

	resolver := mocks.NewMockResolver(t)
	resolver.EXPECT().LookupSRV(mock.Anything, "api", "tcp", "radio-browser.info").Return("", []*net.SRV{
		{Target: "de1.api.radio-browser.info.", Port: 443, Priority: 1, Weight: 1},
		{Target: "NL1.API.radio-browser.info.", Port: 0, Priority: 1, Weight: 1},
		{Target: "de1.api.radio-browser.info.", Port: 443, Priority: 1, Weight: 1},
		{Target: "at1.api.radio-browser.info.", Port: 8443, Priority: 1, Weight: 1},
		{Target: "evil.example.", Port: 443, Priority: 1, Weight: 1},
	}, errDNS).Once()

	servers, err := discover(t.Context(), resolver)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"https://de1.api.radio-browser.info", "https://nl1.api.radio-browser.info",
		"https://at1.api.radio-browser.info:8443",
	}, servers)
}

// TestDiscoverAddresses covers an SRV record that lists no server, for which the addresses of
// all.api.radio-browser.info are each looked up for their name. A server's IPv4 and IPv6 addresses
// give one server. A name outside radio-browser.info and an address without a name are left out.
func TestDiscoverAddresses(t *testing.T) {
	t.Parallel()

	resolver := mocks.NewMockResolver(t)
	resolver.EXPECT().LookupSRV(mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return("", nil, nil).Once()
	resolver.EXPECT().LookupHost(mock.Anything, "all.api.radio-browser.info").
		Return([]string{"162.55.180.156", "2a01:4f8:c2c:f004::1", "65.109.136.86", "192.0.2.1"}, nil).Once()
	resolver.EXPECT().LookupAddr(mock.Anything, "162.55.180.156").Return([]string{"de2.api.radio-browser.info."}, nil)
	resolver.EXPECT().LookupAddr(mock.Anything, "2a01:4f8:c2c:f004::1").
		Return([]string{"de2.api.radio-browser.info."}, nil)
	resolver.EXPECT().LookupAddr(mock.Anything, "65.109.136.86").
		Return([]string{"static.example.net.", "nl1.api.radio-browser.info."}, nil)
	resolver.EXPECT().LookupAddr(mock.Anything, "192.0.2.1").Return(nil, errDNS)

	servers, err := discover(t.Context(), resolver)
	require.NoError(t, err)
	assert.Equal(t, []string{"https://de2.api.radio-browser.info", "https://nl1.api.radio-browser.info"}, servers)
}

// TestDiscoverNone covers DNS naming no server, with and without lookup failures.
func TestDiscoverNone(t *testing.T) {
	t.Parallel()

	t.Run("failures", func(t *testing.T) {
		t.Parallel()

		resolver := mocks.NewMockResolver(t)
		resolver.EXPECT().LookupSRV(mock.Anything, mock.Anything, mock.Anything, mock.Anything).
			Return("", nil, errDNS).Once()
		resolver.EXPECT().LookupHost(mock.Anything, mock.Anything).Return([]string{"192.0.2.1"}, nil).Once()
		resolver.EXPECT().LookupAddr(mock.Anything, "192.0.2.1").Return(nil, errDNS).Once()

		_, err := discover(t.Context(), resolver)
		require.ErrorIs(t, err, errNoServers)
		require.ErrorIs(t, err, errDNS)
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		resolver := mocks.NewMockResolver(t)
		resolver.EXPECT().LookupSRV(mock.Anything, mock.Anything, mock.Anything, mock.Anything).
			Return("", nil, nil).Once()
		resolver.EXPECT().LookupHost(mock.Anything, mock.Anything).Return(nil, nil).Once()

		_, err := discover(t.Context(), resolver)
		require.ErrorIs(t, err, errNoServers)
		assert.Equal(t, errNoServers.Error(), err.Error())
	})
}

// TestServerName covers which DNS names count as radio-browser servers.
func TestServerName(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"de1.api.radio-browser.info.":             "de1.api.radio-browser.info",
		"FR1.API.Radio-Browser.Info":              "fr1.api.radio-browser.info",
		"radio-browser.info":                      "",
		"evil.example":                            "",
		"de1.api.radio-browser.info.evil.example": "",
		"de1..radio-browser.info":                 "",
		"-de1.api.radio-browser.info":             "",
		"de1-.api.radio-browser.info":             "",
		"de_1.api.radio-browser.info":             "",
		"de1 .api.radio-browser.info":             "",
	}

	for raw, want := range tests {
		name, ok := serverName(raw)
		assert.Equal(t, want, name, raw)
		assert.Equal(t, want != "", ok, raw)
	}
}
