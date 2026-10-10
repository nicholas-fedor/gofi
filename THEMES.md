# Themes

Every colour gofi draws comes from its theme's 20 semantic tokens, so a theme recolours every view at once. gofi ships 25 themes, including a Terminal (ANSI) theme that uses your terminal's own colours, and imports Ghostty, base16, base24 and gofi themes.

**The [Themes page](https://gofi.nickfedor.com/themes/) of the user guide is the reference.** It covers choosing a theme in Settings or with `ui.theme` and `ui.appearance`, the built-in themes and their IDs, the Terminal theme, the tokens, the gofi theme file format, importing and exporting, and the contrast policy.

```bash
gofi config set ui.theme catppuccin
gofi config set ui.appearance auto
gofi theme import ~/.config/ghostty/themes/rose-pine-moon
gofi theme export gofi-dark
```

The built-in themes are generated from [`docs/design/tokens.json`](docs/design/tokens.json), the colour tokens of the locked TUI design, with `task generate`. Where an upstream palette missed the contrast policy, the theme's colours were adjusted, and `tokens.json` records each change under the theme's `adjustments`.
