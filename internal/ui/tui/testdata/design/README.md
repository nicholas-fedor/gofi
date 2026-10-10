# Design reference frames

Plain-text frames reconstructed from the locked Penpot boards (file "tui", boards named `screen / ...`). Each cell holds the character the board shows. Cover art cells are spaces, because art is drawn with background colors only.

The TUI golden tests render the same sample state and must match these files exactly. Change the design in Penpot first, then regenerate these files from the boards.

Frames for views the TUI does not implement yet go in a `next/` folder, which the golden test does not read. Move a frame into `design/` once the TUI implements its view.

`next/` holds the flow frames whose dialogs are still being built, and the frames of built views that show what the TUI does not draw yet:

- `now-playing-120x36.txt`: the view draws no ReplayGain or Scrobble row yet. `TestNowPlayingViewBoard` covers the panel with the Source and Output rows moved up into the ReplayGain row's place and the two rows below them blank. The board's Output row names ALSA's default device, which the test gives the view as sample data. oto does not say which backend it opened, so on a device the row shows the rate and the sample format alone, as in `44.1 kHz · float32`.

Some texts of the Now playing view show on no board yet. A track whose disc's track count is not known, such as one played from the Tracks view or a search, reads `track 6`. A track on an album of several discs reads `disc 2 · track 3 of 9`, which the album detail numbers 2-3. The local files' Source row reads `Local` and a station's reads `Internet radio`.

Some boards need sample data of their own. The Settings board lists nine of the built-in themes, in the order the theme list shows them, and the 120x36 Search board shows Navidrome timed out and Jellyfin still searching, where the 80x24 board shows Jellyfin failed and Navidrome searching. The 120x36 sort menu board lists Navidrome's albums and its six orders while the player plays from the local files, so no album shows the playing marker. The single-source Search board lists Navidrome's matches while the player plays from Navidrome, and the 200x50 boards play from FLAC files, which their format line names. The first run board shows the queue of 18 the other 120x36 boards hold, with nothing playing.

The 200x50 boards' Added column counts hours, days, weeks and months, from a fixed clock in the tests. Two texts show on no board yet: an album added less than an hour ago, or at a time past the clock's, reads `just now`, and one added a year or more ago reads `1 yr ago`, `2 yr ago` and so on.

The flow boards draw the screen under their dialog as a placeholder, which the TUI does not draw: the Sources panel without its add source button, two cards without their kinds, statuses or details where the Sources board shows four, one row lower, and the sidebar without the open Sources view marked. The frames keep the boards as they are, and `TestRenderMatchesDesign` takes the cells under the dialog from the board the dialog shows over: `flow-add-navidrome-120x36.txt` from `sources-120x36.txt`.

Some texts of the first run and the flows show on no board yet. The count line reads `Counting audio files…` while it counts, `1 audio file found` for one file, and `Folder not found` when no folder opens. The status line reads `◐ Connecting…` while a login runs, `× Enter the server URL` and the like for a field left empty, and `× Wrong username or password`, `× The server URL starts with http:// or https://`, `× No secrets store to keep the credentials in` or `× The secrets file is locked` for those failures, or the error itself. The first run's Radio button opens an Add station dialog with Name and Stream URL fields, drawn as the Add Navidrome / Subsonic dialog is.

The frames hold text only, so a board whose colors or weights disagree with the other boards still passes. Where such a board draws text weaker than the others, the TUI follows the others, and where it shows a state the TUI draws otherwise, the TUI follows its behavior:

- `artists-120x36.txt`: the Artists board draws the playing track's title in the regular weight and the years and lengths in text-dim, where the Albums, Tracks, Queue and album detail boards draw the playing title bold and the years and lengths in text-muted. Its track numbers are in the body text, where the Queue and album detail boards draw them in text-dim, and the TUI keeps the board's numbers.
- `settings-appearance-120x36.txt`: the board paints the screen in gofi Dark with the cursor on Catppuccin Mocha, where the theme under the cursor previews at once, so the TUI paints the screen in Catppuccin Mocha.
