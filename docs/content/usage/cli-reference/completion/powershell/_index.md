---
title: "gofi completion powershell"
linkTitle: "powershell"
description: "Generate the autocompletion script for powershell"
type: docs
---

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
