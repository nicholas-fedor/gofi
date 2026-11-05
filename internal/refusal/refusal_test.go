// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package refusal

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"iter"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNew covers a refusal:
//   - its message.
//   - a match against its sentinel through a wrap.
//   - no match against another refusal.
//   - the mark a socket reads it by.
func TestNew(t *testing.T) {
	t.Parallel()

	taken := New("a playlist with that name already exists")

	assert.Equal(t, "a playlist with that name already exists", taken.Error())
	require.ErrorIs(t, fmt.Errorf("create playlist: %w", taken), taken)
	require.NotErrorIs(t, taken, New("no playlist with that name"))

	marked, ok := errors.AsType[interface {
		error
		Refusal()
	}](fmt.Errorf("wrapped: %w", taken))
	assert.True(t, ok)
	assert.Equal(t, taken, marked)
}

// TestMessagesUnique covers every refusal gofi declares having a message of its own. Two
// refusals of one message would be the same error, so a check for one would match the other. It
// reads the source of every package under internal for calls to [New], each of which must pass a
// string literal so its message can be read.
func TestMessagesUnique(t *testing.T) {
	t.Parallel()

	seen := map[string]string{}

	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}

		for message, at := range refusals(t, path) {
			if first, ok := seen[message]; ok {
				t.Errorf("%s and %s both refuse with %q", first, at, message)
			}

			seen[message] = at
		}

		return nil
	})
	require.NoError(t, err)
	assert.NotEmpty(t, seen, "the walk finds the refusals")
}

// refusals returns the message of each call to [New] in a Go file, with where it is. It fails the
// test for a call whose message is not a string literal.
//
// Parameters:
//   - t: the test.
//   - path: the file.
//
// Returns:
//   - iter.Seq2[string, string]: each message with its file and line.
func refusals(t *testing.T, path string) iter.Seq2[string, string] {
	t.Helper()

	files := token.NewFileSet()

	file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
	require.NoError(t, err)

	name := importName(file)

	return func(yield func(string, string) bool) {
		if name == "" {
			return
		}

		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || !calls(call, name, "New") {
				return true
			}

			at := files.Position(call.Pos()).String()

			literal, ok := call.Args[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				t.Errorf("%s: the refusal's message is not a string literal", at)

				return true
			}

			message, err := strconv.Unquote(literal.Value)
			require.NoError(t, err)

			return yield(message, at)
		})
	}
}

// importName returns the name a file imports this package by, or "" when it does not import it.
//
// Parameters:
//   - file: the parsed file.
//
// Returns:
//   - string: the name, such as refusal.
func importName(file *ast.File) string {
	for _, spec := range file.Imports {
		if spec.Path.Value != `"github.com/nicholas-fedor/gofi/internal/refusal"` {
			continue
		}

		if spec.Name != nil {
			return spec.Name.Name
		}

		return "refusal"
	}

	return ""
}

// calls reports whether call calls pkg.fn.
//
// Parameters:
//   - call: the call.
//   - pkg: the package's name in the file.
//   - fn: the function's name.
//
// Returns:
//   - bool: whether call calls pkg.fn.
func calls(call *ast.CallExpr, pkg, fn string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != fn {
		return false
	}

	ident, ok := selector.X.(*ast.Ident)

	return ok && ident.Name == pkg
}
