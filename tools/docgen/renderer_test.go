// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// renderPage renders a page with render into a temporary file and returns its text.
//
// Parameters:
//   - t: the test.
//   - render: renders the page to the path it is given.
//
// Returns:
//   - string: the page.
func renderPage(t *testing.T, render func(path string) error) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "page.md")
	require.NoError(t, render(path))

	page, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(page)
}

// TestRenderCommand covers a command page's frontmatter, description, usage, examples, and flag
// tables with an escaped pipe and an empty default.
func TestRenderCommand(t *testing.T) {
	t.Parallel()

	pages, err := newRenderer()
	require.NoError(t, err)

	leaf := extract(newTestTree()).Subcommands[0].Subcommands[0]
	page := renderPage(t, func(path string) error { return pages.renderCommand(leaf, path) })

	assert.True(t, strings.HasPrefix(page,
		"---\ntitle: \"app group leaf\"\nlinkTitle: \"leaf\"\ndescription: \"A leaf\"\ntype: docs\n---\n\nA leaf\n"),
		"the page starts with its frontmatter")

	for _, want := range []string{
		"## Usage\n\n```text\napp group leaf NAME [flags]\n```\n",
		"## Examples\n\n```bash\napp group leaf one\napp group leaf two    # a comment\n```\n",
		"| `--count` | int | | how many \\| pipes |\n",
		"| `-f`, `--force` | bool | | do it anyway |\n",
	} {
		assert.Contains(t, page, want)
	}

	assert.NotContains(t, page, "## Commands")
	assert.NotContains(t, page, "secret")
	assert.NotContains(t, page, "--level", "the global flags show on the index alone")
}

// TestRenderCommandWithLong covers a page whose command has a long description. It takes the place
// of the short one, as in the command's help.
func TestRenderCommandWithLong(t *testing.T) {
	t.Parallel()

	pages, err := newRenderer()
	require.NoError(t, err)

	doc := &commandDoc{Path: "app leaf", Name: "leaf", Short: "A leaf", Long: "A leaf with more to say."}
	page := renderPage(t, func(path string) error { return pages.renderCommand(doc, path) })

	assert.Contains(t, page, "---\n\nA leaf with more to say.\n")
	assert.NotContains(t, page, "\nA leaf\n")
}

// TestRenderCommandGroup covers a command group's page, which lists its subcommands by their
// addresses on the site.
func TestRenderCommandGroup(t *testing.T) {
	t.Parallel()

	pages, err := newRenderer()
	require.NoError(t, err)

	group := extract(newTestTree()).Subcommands[0]
	page := renderPage(t, func(path string) error { return pages.renderCommand(group, path) })

	assert.Contains(t, page, "| [app group leaf](leaf/) | A leaf |\n")
	assert.NotContains(t, page, "## Examples")
	assert.NotContains(t, page, "\n## Flags")
}

// TestRenderIndex covers the index page's frontmatter, the root's usage, every command by its
// address on the site, and the global flags.
func TestRenderIndex(t *testing.T) {
	t.Parallel()

	pages, err := newRenderer()
	require.NoError(t, err)

	root := extract(newTestTree())
	index := &indexDoc{Root: root, Commands: flatten(root)}
	page := renderPage(t, func(path string) error { return pages.renderIndex(index, path) })

	assert.True(t, strings.HasPrefix(page, "---\ntitle: \"CLI Reference\"\n"), "the page starts with its frontmatter")

	for _, want := range []string{
		"`app COMMAND --help`",
		"```text\napp [flags]\napp [command]\n```\n",
		"| [app group](group/) | A group |\n| [app group leaf](group/leaf/) | A leaf |\n",
		"| `--data` | string | | where data lives |\n",
	} {
		assert.Contains(t, page, want)
	}
}

// TestRenderIndexWithoutCommands covers an index whose root has no subcommands, which has no
// command table.
func TestRenderIndexWithoutCommands(t *testing.T) {
	t.Parallel()

	pages, err := newRenderer()
	require.NoError(t, err)

	page := renderPage(t, func(path string) error {
		return pages.renderIndex(&indexDoc{Root: extract(newTestTree()), Commands: nil}, path)
	})

	assert.NotContains(t, page, "## Commands")
}

// TestWriteFailures covers the two ways writing a page fails, which are data the template cannot
// read and a path that cannot be written.
func TestWriteFailures(t *testing.T) {
	t.Parallel()

	pages, err := newRenderer()
	require.NoError(t, err)

	dir := t.TempDir()

	err = write(pages.command, 42, filepath.Join(dir, "page.md"))
	require.ErrorContains(t, err, "render")
	assert.NoFileExists(t, filepath.Join(dir, "page.md"))

	err = pages.renderCommand(extract(newTestTree()), filepath.Join(dir, "missing", "page.md"))
	require.ErrorContains(t, err, "write")
}

// TestFlagRef covers the flag cell, with and without a shorthand.
func TestFlagRef(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "`--json`", flagRef(flagDoc{Name: "json"}))
	assert.Equal(t, "`-f`, `--follow`", flagRef(flagDoc{Name: "follow", Shorthand: "f"}))
}

// TestQuote covers frontmatter values that would change the frontmatter unquoted. A colon, a quote,
// a hash, and a line break all stay inside one double-quoted scalar.
func TestQuote(t *testing.T) {
	t.Parallel()

	assert.Equal(t, `"Plain"`, quote("Plain"))
	assert.Equal(t, `"key: value # not a comment"`, quote("key: value # not a comment"))
	assert.Equal(t, `"say \"hi\"\nthen go"`, quote("say \"hi\"\nthen go"))
	assert.Equal(t, `"Löwe – 1–6"`, quote("Löwe – 1–6"), "printable text stays as it is")
}

// TestCellEscaper covers the characters that would break a table row.
func TestCellEscaper(t *testing.T) {
	t.Parallel()

	assert.Equal(t, `a \| b c d`, cellEscaper.Replace("a | b\nc\r\nd"))
}
