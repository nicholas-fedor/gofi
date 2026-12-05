---
title: "gofi config set"
linkTitle: "set"
description: "Change a setting"
type: docs
---

Change a setting

Change a setting. A list, such as local.paths, takes one value per argument. A negative number needs -- before it.

## Usage

```text
gofi config set KEY VALUE... [flags]
```

## Examples

```bash
gofi config set audio.replaygain album
gofi config set local.paths ~/Music /mnt/music
gofi config set audio.replaygain_preamp -- -3
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
