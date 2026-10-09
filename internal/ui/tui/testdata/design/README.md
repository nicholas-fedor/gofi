# Design reference frames

Plain-text frames reconstructed from the locked Penpot boards (file "tui", boards named
`screen / ...`). Each cell holds the character the board shows. Cover art cells are spaces,
because art is drawn with background colors only.

The TUI golden tests render the same sample state and must match these files exactly. Change
the design in Penpot first, then regenerate these files from the boards.

Frames for views the TUI does not implement yet go in a `next/` folder, which the golden test
does not read. Move a frame into `design/` once the TUI implements its view.

`next/` holds the 120x36, 200x50 and flow frames for views still being built.
