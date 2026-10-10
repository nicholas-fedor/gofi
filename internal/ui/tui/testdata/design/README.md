# Design reference frames

Plain-text frames reconstructed from the locked Penpot boards (file "tui", boards named
`screen / ...`). Each cell holds the character the board shows. Cover art cells are spaces,
because art is drawn with background colors only.

The TUI golden tests render the same sample state and must match these files exactly. Change
the design in Penpot first, then regenerate these files from the boards.

Frames for views the TUI does not implement yet go in a `next/` folder, which the golden test
does not read. Move a frame into `design/` once the TUI implements its view.

`next/` holds the first-run and flow frames, whose views are still being built, and the frames
of built views that show what the TUI does not draw yet:

- `radio-120x36.txt`: the Now playing panel shows the live radio player (the LIVE badge, the
  listening time, the station's description and the stream's bitrate and metadata line).
  `TestDrawRadioMatchesBoard` covers the Radio panel itself.
- `albums-200x50-*.txt`: the Albums panel adds the Genre and Added columns, and the Now playing
  panel the format line. `TestFullLayout` covers the rows outside them.
- `now-playing-120x36.txt`: the view shows what no source reports yet: the track's number on its
  album and the album's track count, the bitrate, the server's host, and the ReplayGain, Output
  and Scrobble rows. `TestNowPlayingViewBoard` covers the panel with those cells blank.
- `search-120x36-single-source.txt`: the board lists 64 tracks from one source and counts 74
  results, where a search of one source asks it for at most 50 matches of each kind, so the
  view lists at most 60 results there.

Some boards need sample data of their own. The Settings board lists nine of the built-in themes,
in the order the theme list shows them, and the 120x36 Search board shows Navidrome timed out
and Jellyfin still searching, where the 80x24 board shows Jellyfin failed and Navidrome
searching. The 120x36 sort menu board lists Navidrome's albums and its six orders while the
player plays from the local files, so no album shows the playing marker.

The frames hold text only, so a board whose colors or weights disagree with the other boards
still passes. Where such a board draws text weaker than the others, the TUI follows the others,
and where it shows a state the TUI draws otherwise, the TUI follows its behavior:

- `artists-120x36.txt`: the Artists board draws the playing track's title in the regular weight
  and the years and lengths in text-dim, where the Albums, Tracks, Queue and album detail boards
  draw the playing title bold and the years and lengths in text-muted. Its track numbers are in
  the body text, where the Queue and album detail boards draw them in text-dim, and the TUI
  keeps the board's numbers.
- `settings-appearance-120x36.txt`: the board paints the screen in gofi Dark with the cursor on
  Catppuccin Mocha, where the theme under the cursor previews at once, so the TUI paints the
  screen in Catppuccin Mocha.
