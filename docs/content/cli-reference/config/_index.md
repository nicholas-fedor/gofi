---
title: "gofi config"
linkTitle: "config"
description: "Read and change settings"
type: docs
---

Read and change settings

## Usage

```text
gofi config [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi config export](export/) | Write the settings as TOML to FILE, or to standard output |
| [gofi config get](get/) | Print a setting |
| [gofi config import](import/) | Apply settings from a TOML file |
| [gofi config list](list/) | List every setting |
| [gofi config reset](reset/) | Restore a setting, or every setting, to its default |
| [gofi config set](set/) | Change a setting |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
