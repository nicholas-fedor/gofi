// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// ctxBrowser is a source's browser that keeps the context of each Albums call.
//
// It serves the albums browser's calls. The TUI asks every page of a listing under the context of
// its generation, and a new generation cancels the one before. So the context of an earlier call
// tells whether a new generation has started since.
type ctxBrowser struct {
	*library.AlbumsBrowser

	// ctxs are the contexts of the Albums calls, in order.
	ctxs []context.Context
	// mu guards ctxs.
	mu sync.Mutex
}

// ctxRefresher is a ctxBrowser that counts the calls to Refresh.
//
// It keeps answers as a cache does, so ctrl+r has something to empty.
type ctxRefresher struct {
	*ctxBrowser

	// refreshes counts the calls to Refresh.
	refreshes int
}

// The fakes serve the TUI as a source's browser.
var (
	_ source.Browser = (*ctxBrowser)(nil)
	_ source.Browser = (*ctxRefresher)(nil)
)

// errRefused is the failure the fakes are set to return.
var errRefused = errors.New("refused")

// Readers of the frame.
var (
	// window reads the rows a list shows from its panel's bottom border, such as 1–13 of 40.
	window = regexp.MustCompile(`(\d[\d,]*)–(\d[\d,]*) of`)
	// background reads the background color of an escape sequence.
	background = regexp.MustCompile(`48;2;\d+;\d+;\d+`)
)

// TestMain points the home and XDG directories at a temporary directory, since every rig opens a
// session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// Albums keeps the call's context and answers as the albums browser does.
//
// Parameters:
//   - ctx: the context, which is kept.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums browser's page.
//   - error: the albums browser's failure.
func (b *ctxBrowser) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	b.mu.Lock()
	b.ctxs = append(b.ctxs, ctx)
	b.mu.Unlock()

	return b.AlbumsBrowser.Albums(ctx, query)
}

// generationEnded reports whether the generation of the last Albums call so far has ended, which
// it does once a new generation starts.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - bool: whether it has ended.
func (b *ctxBrowser) generationEnded(t *testing.T) bool {
	t.Helper()

	b.mu.Lock()
	defer b.mu.Unlock()

	require.NotEmpty(t, b.ctxs, "the source was asked for albums")

	return b.ctxs[len(b.ctxs)-1].Err() != nil
}

// Refresh counts the call.
func (b *ctxRefresher) Refresh() {
	b.refreshes++
}

// newCtxBrowser returns a browser over an albums browser.
//
// Parameters:
//   - albums: the albums browser.
//
// Returns:
//   - *ctxBrowser: the browser.
func newCtxBrowser(albums *library.AlbumsBrowser) *ctxBrowser {
	return &ctxBrowser{AlbumsBrowser: albums, ctxs: nil, mu: sync.Mutex{}}
}

// listCursor returns the row under the cursor of a list panel, counted from the listing's top.
//
// The panel's title names it. The cursor's row shows in the selection colors and in bold. The
// panel's bottom border tells the first row it shows.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - title: the panel's title, such as Albums.
//
// Returns:
//   - int: the row under the cursor.
func listCursor(t *testing.T, r *rig.Rig, title string) int {
	t.Helper()

	_, top, bottom := panelBounds(t, r, title)

	shown := window.FindStringSubmatch(r.Lines()[bottom])
	require.NotNil(t, shown, "the %s panel tells the rows it shows", title)

	first, err := strconv.Atoi(strings.ReplaceAll(shown[1], ",", ""))
	require.NoError(t, err)

	// The list starts below the panel's column header and its rule.
	return first - 1 + cursorRow(t, r, title) - (top + 3)
}

// cursorText returns the row of a panel that shows its cursor, as plain text from the panel's left
// border on.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - title: the panel's title, such as Queue.
//
// Returns:
//   - string: the row.
func cursorText(t *testing.T, r *rig.Rig, title string) string {
	t.Helper()

	col, _, _ := panelBounds(t, r, title)

	return string([]rune(r.Lines()[cursorRow(t, r, title)])[col:])
}

// cursorRow returns the row of the frame where a panel shows its cursor, in the selection colors
// and in bold.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - title: the panel's title.
//
// Returns:
//   - int: the row.
func cursorRow(t *testing.T, r *rig.Rig, title string) int {
	t.Helper()

	col, top, bottom := panelBounds(t, r, title)
	rows := r.Rows()
	selected := background.FindString(designtest.SGR(designtest.Palette(t).Style(theme.SelectionFg, theme.SelectionBg, true)))

	for row := top + 1; row < bottom; row++ {
		if background.FindString(designtest.CellStyle(t, rows[row], col+3)) == selected {
			return row
		}
	}

	require.Failf(t, "no cursor", "the %s panel shows no cursor\n%s", title, r.Frame())

	return 0
}

// panelBounds returns where the panel a title names shows on the frame.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - title: the panel's title, such as Albums.
//
// Returns:
//   - col: the column of its left border.
//   - top: the row of its top border.
//   - bottom: the row of its bottom border.
//

func panelBounds(t *testing.T, r *rig.Rig, title string) (col, top, bottom int) {
	t.Helper()

	col, top = r.Cell("╭─ " + title)
	lines := r.Lines()

	bottom = top + 1
	for bottom < len(lines) && !strings.HasPrefix(string([]rune(lines[bottom])[col:]), "╰") {
		bottom++
	}

	require.Less(t, bottom, len(lines), "the %s panel has a bottom border", title)

	return col, top, bottom
}

// statusMark returns the status mark the frame shows before a source's name and the mark's color.
//
// The mark shows in the sidebar or the source menu.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - name: the source's name.
//
// Returns:
//   - string: the mark.
//   - string: the escape sequence of its foreground color.
func statusMark(t *testing.T, r *rig.Rig, name string) (string, string) {
	t.Helper()

	rows := r.Rows()

	for at, line := range r.Lines() {
		for _, mark := range []string{style.GlyphStatus, style.GlyphSignIn, style.GlyphFailed} {
			if before, _, ok := strings.Cut(line, mark+" "+name); ok {
				return mark, foreground(t, designtest.CellStyle(t, rows[at], canvas.Width(before)))
			}
		}
	}

	require.Failf(t, "no source", "%s shows no status mark\n%s", name, r.Frame())

	return "", ""
}

// cursorLine returns the first row of the frame that shows a list's cursor, as plain text.
//
// The cursor's row shows in the selection colors and in bold.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the row.
func cursorLine(t *testing.T, r *rig.Rig) string {
	t.Helper()

	selected := designtest.StyleCode(t, designtest.Palette(t).Style(theme.SelectionFg, theme.SelectionBg, true))
	lines := r.Lines()

	for at, row := range r.Rows() {
		if strings.Contains(row, selected) {
			return lines[at]
		}
	}

	require.Failf(t, "no cursor", "the frame shows no cursor\n%s", r.Frame())

	return ""
}

// sourceLine returns how the sidebar or the source menu lists a source.
//
// The text runs up to the border of the box that lists the source. It holds these parts:
//   - the source's status mark.
//   - its name.
//   - its label.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - name: the source's name.
//
// Returns:
//   - string: the source's entry, such as ● Local     30.
func sourceLine(t *testing.T, r *rig.Rig, name string) string {
	t.Helper()

	mark, _ := statusMark(t, r, name)

	for _, line := range r.Lines() {
		if _, after, ok := strings.Cut(line, mark+" "+name); ok {
			entry, _, _ := strings.Cut(after, "│")

			return strings.TrimSpace(mark + " " + name + entry)
		}
	}

	return ""
}

// typing reports whether the Search view's field takes the keys, which its caret shows in the
// accent color.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - bool: whether the field takes the keys.
func typing(t *testing.T, r *rig.Rig) bool {
	t.Helper()

	header := r.Rows()[0]

	return foreground(t, designtest.StyleAt(t, header, "▏")) == toneOf(t, theme.Accent)
}

// toneOf returns the escape sequence of a token's foreground color, as statusMark reads it.
//
// Parameters:
//   - t: the test.
//   - token: the token.
//
// Returns:
//   - string: the escape sequence of its foreground color.
func toneOf(t *testing.T, token theme.Token) string {
	t.Helper()

	return foreground(t, designtest.SGR(designtest.Palette(t).Style(token, theme.Surface, false)))
}

// foreground returns the foreground color of an escape sequence.
//
// Parameters:
//   - t: the test.
//   - code: the escape sequence.
//
// Returns:
//   - string: its foreground color, such as 38;2;1;2;3.
func foreground(t *testing.T, code string) string {
	t.Helper()

	fg := regexp.MustCompile(`38;2;\d+;\d+;\d+`).FindString(code)
	require.NotEmpty(t, fg, "%q sets a foreground color", code)

	return fg
}
