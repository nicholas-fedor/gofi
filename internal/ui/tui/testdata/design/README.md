# Design reference frames

Plain-text frames reconstructed from the locked Penpot boards (file "tui", boards named
`screen / ...`). Each cell holds the character the board shows. Cover art cells are spaces,
because art is drawn with background colors only.

The TUI golden tests render the same sample state and must match these files exactly. Change
the design in Penpot first, then regenerate these files from the boards.

`next/` holds frames for views the TUI does not implement yet. The golden test does not read
it. Move a frame from `next/` into `design/` once the TUI implements its view.
