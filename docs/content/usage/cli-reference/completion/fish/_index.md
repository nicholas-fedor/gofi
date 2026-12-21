---
title: "gofi completion fish"
linkTitle: "fish"
description: "Generate the autocompletion script for fish"
type: docs
---

Generate the autocompletion script for the fish shell.

To load completions in your current shell session:

```text
gofi completion fish | source
```

To load completions for every new session, execute once:

```text
gofi completion fish > ~/.config/fish/completions/gofi.fish
```

You will need to start a new shell for this setup to take effect.

## Usage

```text
gofi completion fish [flags]
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--no-descriptions` | bool | | disable completion descriptions |
