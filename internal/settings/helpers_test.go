// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// testRegistry returns a small registry with one setting of each kind, including an int with fixed
// choices. The tests use it and do not depend on the built-in settings.
//
// Returns:
//   - *Registry: the registry.
func testRegistry() *Registry {
	return newRegistry([]Def{
		{Key: "audio.rate", Kind: kindInt, Default: "44100", Choices: []string{"44100", "48000"}},
		{Key: "audio.level", Kind: kindInt, Default: "5"},
		{Key: "ui.mouse", Kind: kindBool, Default: "true"},
		{Key: "ui.theme", Kind: kindString, Default: "gofi"},
		{Key: "local.paths", Kind: kindPaths, Default: "[]"},
	})
}

// exportTOML writes every setting of s as TOML.
//
// Parameters:
//   - ctx: bounds the read.
//   - s: the settings.
//   - writer: where the TOML goes.
//
// Returns:
//   - error: the read or write failure.
func exportTOML(ctx context.Context, s *Settings, writer io.Writer) error {
	values, err := s.List(ctx)
	if err != nil {
		return err
	}

	return WriteTOML(writer, values)
}

// importTOML applies TOML to s as gofi config import does. It leaves out the settings that run a
// command and sets the rest in one transaction.
//
// Parameters:
//   - ctx: bounds the write.
//   - s: the settings.
//   - r: the TOML.
//
// Returns:
//   - []string: the keys set, sorted.
//   - error: the TOML failure, or the SetAll failure, which writes nothing.
func importTOML(ctx context.Context, s *Settings, r io.Reader) ([]string, error) {
	values, err := ReadTOML(r)
	if err != nil {
		return nil, err
	}

	DropCommands(values)

	return s.SetAll(ctx, values)
}

// folders returns two absolute paths of folders, which start with a drive on Windows.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []string: the paths.
func folders(t *testing.T) []string {
	t.Helper()

	first, err := filepath.Abs("/music/a")
	require.NoError(t, err)

	second, err := filepath.Abs("/music/b c")
	require.NoError(t, err)

	return []string{first, second}
}
