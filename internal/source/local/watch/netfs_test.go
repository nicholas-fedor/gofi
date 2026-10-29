// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestNetworkMagic covers the file system types whose folders are checked on a timer: NFS,
// CIFS, SMB2 and FUSE. It also covers local ones such as ext4, btrfs and tmpfs, which are
// watched.
func TestNetworkMagic(t *testing.T) {
	t.Parallel()

	// tests lists each statfs type with whether it is a network or FUSE one.
	tests := []struct {
		// name names the file system.
		name string
		// magic is its statfs type.
		magic int64
		// network reports whether gofi checks its folders on a timer.
		network bool
	}{
		{name: "nfs", magic: 0x6969, network: true},
		{name: "cifs", magic: 0xFF534D42, network: true},
		{name: "smb2", magic: 0xFE534D42, network: true},
		{name: "fuse", magic: 0x65735546, network: true},
		{name: "ext4", magic: 0xEF53, network: false},
		{name: "btrfs", magic: 0x9123683E, network: false},
		{name: "tmpfs", magic: 0x01021994, network: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.network, networkMagic(tt.magic))
		})
	}
}
