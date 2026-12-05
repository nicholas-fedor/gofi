---
title: "gofi source add soundcloud"
linkTitle: "soundcloud"
description: "Add your SoundCloud account, through your own SoundCloud app"
type: docs
---

Add your SoundCloud account, through your own SoundCloud app

Add your SoundCloud account through SoundCloud's API with your own app. You register the app at soundcloud.com/you/apps, and SoundCloud reviews it. Register http://127.0.0.1:8765/callback as its redirect URI. gofi asks for the app's client ID and secret on the terminal, never as flags. It prints a link to sign in, then keeps the client and the account's refresh token in the secrets store. When the browser runs on this machine, gofi finishes the sign-in once it reaches http://127.0.0.1:8765/callback. When it runs on another machine, such as over SSH, paste the address it ended on. The source is called SoundCloud unless you name it, and shows in gofi from its next start.

## Usage

```text
gofi source add soundcloud [NAME] [flags]
```

## Examples

```bash
gofi source add soundcloud
gofi source add soundcloud work
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
