// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dirs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Socket limits.
const (
	// MaxSocketPath is the longest socket path every OS gofi runs on can bind. macOS allows 104
	// bytes in sun_path, including the NUL that ends the path.
	MaxSocketPath = 103
	// socketIDBytes is how many bytes of the hash of the data directory name its socket.
	socketIDBytes = 8
	// othersMode holds the permission bits of the group and of other users.
	othersMode = 0o077
)

// errUnsafeDir is returned by [Dirs.Ensure] when the socket's directory in the temporary
// directory is not a private directory of this user's own, such as one another user created
// first or a symbolic link.
var errUnsafeDir = errors.New("the socket directory is not a private directory of this user")

// Socket returns the control socket path of the data directory. Each data directory gets its
// own socket named after a hash of its path, so instances with different data directories do
// not collide. The socket is in the runtime directory unless that path is longer than
// [MaxSocketPath], as under a deep XDG_RUNTIME_DIR. Then it is in Temp, so the instance and the
// commands that look for it still agree on a path that binds.
//
// Returns:
//   - string: the socket path.
func (d *Dirs) Socket() string {
	sum := sha256.Sum256([]byte(d.Data))
	name := hex.EncodeToString(sum[:socketIDBytes]) + ".sock"

	path := filepath.Join(d.Runtime, name)
	if len(path) <= MaxSocketPath || d.Temp == "" {
		return path
	}

	return filepath.Join(d.Temp, name)
}

// ensureSocketDir creates the socket's directory in Temp when the socket is there. It checks
// that the directory is this user's own and closed to everyone else, because the temporary
// directory is shared with every user.
//
// Returns:
//   - error: a refusal of a directory that is not private, or the failure to create, check or
//     protect it.
func (d *Dirs) ensureSocketDir() error {
	dir := filepath.Dir(d.Socket())
	if dir == d.Runtime {
		return nil
	}

	return privateDir(dir, os.Getuid())
}

// privateDir creates a directory with owner-only permissions when it is missing. It then checks
// that it is a directory rather than a symbolic link and that it belongs to the user. Last, it
// takes away any permissions the group or other users have on it.
//
// Parameters:
//   - dir: the directory.
//   - uid: the user the directory must belong to.
//
// Returns:
//   - error: a refusal of a directory that is not private, or the failure to create, check or
//     protect it.
func privateDir(dir string, uid int) error {
	err := os.Mkdir(dir, privateMode)
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("create socket directory: %w", err)
	}

	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("check socket directory: %w", err)
	}

	if !info.IsDir() {
		return fmt.Errorf("%w: %s is not a directory", errUnsafeDir, dir)
	}

	if owner, known := ownerOf(info); known && owner != uid {
		return fmt.Errorf("%w: %s belongs to uid %d", errUnsafeDir, dir, owner)
	}

	if info.Mode().Perm()&othersMode == 0 {
		return nil
	}

	err = os.Chmod(dir, privateMode)
	if err != nil {
		return fmt.Errorf("protect socket directory: %w", err)
	}

	return nil
}
