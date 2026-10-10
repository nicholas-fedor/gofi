---
title: "gofi completion powershell"
linkTitle: "powershell"
description: "Generate the autocompletion script for powershell"
type: docs
---

Generate the autocompletion script for powershell

Generate the autocompletion script for powershell.

To load completions in your current shell session:

```text
gofi completion powershell | Out-String | Invoke-Expression
```

To load completions for every new session, add the output of the above command
to your powershell profile.

## Usage

```text
gofi completion powershell [flags]
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--no-descriptions` | bool | | disable completion descriptions |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
