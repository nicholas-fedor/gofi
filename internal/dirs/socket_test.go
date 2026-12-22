// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dirs

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestSocket covers each data directory getting its own short socket name in the runtime directory.
//
// The name is the same every time. It also covers the socket moving to Temp under the same name
// once its path in the runtime directory is longer than MaxSocketPath. A system with no Temp keeps
// the socket in the runtime directory.
func TestSocket(t *testing.T) {
	t.Parallel()

	first := Dirs{Data: "/a", Config: "", Cache: "", State: "", Runtime: "/run/gofi", Temp: "/tmp/gofi-1000"}
	second := Dirs{Data: "/b", Config: "", Cache: "", State: "", Runtime: "/run/gofi", Temp: "/tmp/gofi-1000"}

	assert.Equal(t, filepath.FromSlash("/run/gofi"), filepath.Dir(first.Socket()))
	assert.Regexp(t, `^[0-9a-f]{16}\.sock$`, filepath.Base(first.Socket()))
	again := first
	assert.Equal(t, first.Socket(), again.Socket(), "the name is stable")
	assert.NotEqual(t, first.Socket(), second.Socket())

	// The runtime directory is followed by a slash, 16 hex digits, and .sock, which take 22 bytes.
	edge := first
	edge.Runtime = "/" + strings.Repeat("r", MaxSocketPath-23)
	assert.Len(t, edge.Socket(), MaxSocketPath)
	assert.Equal(t, filepath.FromSlash(edge.Runtime), filepath.Dir(edge.Socket()), "a path of the longest length still binds")

	deep := first
	deep.Runtime = "/" + strings.Repeat("r", MaxSocketPath-22)
	assert.Equal(t, filepath.FromSlash("/tmp/gofi-1000"), filepath.Dir(deep.Socket()), "a path one byte too long moves")
	assert.Equal(t, filepath.Base(first.Socket()), filepath.Base(deep.Socket()), "the name stays")

	noTemp := deep
	noTemp.Temp = ""
	assert.Equal(t, filepath.FromSlash(noTemp.Runtime), filepath.Dir(noTemp.Socket()), "without Temp the socket stays")
}

// TestEnsureSocketDir covers Ensure creating the private directory in Temp when the socket is
// there, and leaving Temp alone when the socket is in the runtime directory.
func TestEnsureSocketDir(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	deep := Dirs{
		Data: filepath.Join(root, "data"), Config: filepath.Join(root, "config"), Cache: filepath.Join(root, "cache"),
		State: filepath.Join(root, "state"), Runtime: filepath.Join(root, strings.Repeat("r", MaxSocketPath), "gofi"),
		Temp: filepath.Join(root, "t"),
	}

	require.NoError(t, deep.Ensure())
	assert.Equal(t, deep.Temp, filepath.Dir(deep.Socket()))

	info, err := os.Lstat(deep.Temp)
	require.NoError(t, err)
	assert.True(t, info.IsDir())
	dirstest.AssertMode(t, privateMode, info)

	// The temporary directory of a macOS user is too deep for a socket under the test's name.
	shortRoot, err := os.MkdirTemp("", "g") //nolint:usetesting // t.TempDir names the test, too long for a socket on macOS.
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(shortRoot) })

	short := deep
	short.Runtime, short.Temp = filepath.Join(shortRoot, "run"), filepath.Join(root, "unused")

	require.NoError(t, short.Ensure())

	_, err = os.Stat(short.Temp)
	require.ErrorIs(t, err, fs.ErrNotExist, "Temp is made only when the socket lives there")
}

// TestPrivateDir covers the checks of the socket's directory in Temp, which every user shares:
//   - a missing directory is made private.
//   - a loose one of the user's own is closed to others.
//   - a file, a symbolic link, and a directory of another user are refused.
func TestPrivateDir(t *testing.T) {
	t.Parallel()

	uid := os.Getuid()

	t.Run("missing", func(t *testing.T) {
		t.Parallel()

		dir := filepath.Join(t.TempDir(), "gofi")
		require.NoError(t, privateDir(dir, uid))
		assertPrivate(t, dir)
	})

	t.Run("loose", func(t *testing.T) {
		t.Parallel()

		dir := filepath.Join(t.TempDir(), "gofi")
		require.NoError(t, os.Mkdir(dir, privateMode))
		require.NoError(t, os.Chmod(dir, 0o777))

		require.NoError(t, privateDir(dir, uid))
		assertPrivate(t, dir)
	})

	t.Run("file", func(t *testing.T) {
		t.Parallel()

		dir := filepath.Join(t.TempDir(), "gofi")
		require.NoError(t, os.WriteFile(dir, nil, 0o600))
		require.ErrorIs(t, privateDir(dir, uid), errUnsafeDir)
	})

	t.Run("symbolic link", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		dir := filepath.Join(root, "gofi")

		err := os.Symlink(t.TempDir(), dir)
		if err != nil {
			t.Skipf("symbolic links are not available: %v", err)
		}

		require.ErrorIs(t, privateDir(dir, uid), errUnsafeDir)
	})

	t.Run("another user", func(t *testing.T) {
		t.Parallel()

		dir := filepath.Join(t.TempDir(), "gofi")
		require.NoError(t, os.Mkdir(dir, privateMode))

		info, err := os.Lstat(dir)
		require.NoError(t, err)

		if _, known := ownerOf(info); !known {
			t.Skip("this system reports no owners")
		}

		require.ErrorIs(t, privateDir(dir, uid+1), errUnsafeDir)
	})

	t.Run("no parent", func(t *testing.T) {
		t.Parallel()

		err := privateDir(filepath.Join(t.TempDir(), "missing", "gofi"), uid)
		require.Error(t, err)
		require.NotErrorIs(t, err, errUnsafeDir)
	})
}

// assertPrivate checks that dir is a directory closed to everyone but its owner.
//
// Parameters:
//   - t: the test.
//   - dir: the directory.
func assertPrivate(t *testing.T, dir string) {
	t.Helper()

	info, err := os.Lstat(dir)
	require.NoError(t, err)
	assert.True(t, info.IsDir())
	dirstest.AssertMode(t, privateMode, info)
}
