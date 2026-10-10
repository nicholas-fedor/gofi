# Design reference frames

Plain-text frames reconstructed from the locked Penpot boards (file "tui", boards named
`screen / ...`). Each cell holds the character the board shows. Cover art cells are spaces,
because art is drawn with background colors only.

The TUI golden tests render the same sample state and must match these files exactly. Change
the design in Penpot first, then regenerate these files from the boards.

Frames for views the TUI does not implement yet go in a `next/` folder, which the golden test
does not read. Move a frame into `design/` once the TUI implements its view.

`next/` holds the 120x36, 200x50 and flow frames for views still being built, and the frames of
built views whose boards have a defect. Those wait in `next/` until the board is fixed in Penpot:

- `sources-120x36.txt`: the sidebar leaves the SOURCES header unselected, so no row shows the open
  view, where every other board selects the open view's row. `TestRenderMatchesCorrectedDesign`
  renders the whole frame with that row corrected.
- `radio-120x36.txt`: the Radio panel's top border has no right corner, because the Browse button
  runs into its column, and the NOW STREAMING line drops the dot from the station's name, which
  the list spells `SomaFM · Groove Salad`. `TestDrawRadioMatchesBoard` covers the panel with both
  corrected. The Now playing panel shows the live radio player (the LIVE badge, the listening
  time, the station's description and the stream's bitrate and metadata line), which the TUI
  does not draw yet.
- `albums-200x50-*.txt`: the Albums panel adds the Genre and Added columns, and the Now playing
  panel the format line, which the TUI does not draw yet. The board also lists 25 albums in a
  panel with room for 39.

The frames hold text only, so a board whose colors or weights disagree with the other boards
still passes. Where such a board draws text weaker than the others, the TUI follows the others:

- `artists-120x36.txt`: the Artists board draws the playing track's title in the regular weight
  and the years and lengths in text-dim, where the Albums, Tracks, Queue and album detail boards
  draw the playing title bold and the years and lengths in text-muted. Its track numbers are in
  the body text, where the Queue and album detail boards draw them in text-dim, and the TUI
  keeps the board's numbers.
