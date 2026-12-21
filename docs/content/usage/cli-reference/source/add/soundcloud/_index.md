---
title: "gofi source add soundcloud"
linkTitle: "soundcloud"
description: "Add your SoundCloud account"
type: docs
---

Add your SoundCloud account through an app you register at soundcloud.com/you/apps. Set the app's redirect URI to http://127.0.0.1:8765/callback. The source is called SoundCloud unless you name it.

gofi asks for the app's client ID and secret. It then prints a link to sign in. When your browser runs on another machine, paste the address it ends on. Quit gofi first.

## Usage

```text
gofi source add soundcloud [NAME] [flags]
```

## Examples

```bash
gofi source add soundcloud
gofi source add soundcloud work
```
