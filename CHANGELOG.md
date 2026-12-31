# Changelog

## 0.3.0

- Serve T3 Code HTTP quota sources with optional per-profile provider labels and thread bindings.
- Poll OpenCode Go through the CLIProxyAPI relay with a configured key index. The default response still works with Orca.

## 0.2.0

- Direct polling now supports Codex, Claude and Antigravity. Before upgrading, remove unsupported providers and their account references from your configuration. Existing selectors for supported accounts stay valid.
- Antigravity keeps separate quotas for additional model families using stable labels such as `model-1a2b3c4d5e6f`. Re-select a pinned window if its label changed.

## 0.1.0 · 2026-12-16

- Set up a CLIProxyAPI subscription with Docker Compose using one command. New installations offer existing proxy keys first.
- Read Codex snapshots from CPA Manager Plus or poll subscriptions through CLIProxyAPI.
- Share aggregate, anonymous, alias or detailed views through GET /v1/quota.
- Choose mean, weighted mean, minimum or maximum across compatible windows.
- Reload profiles without restarting and optionally accept proxy client keys for a shared aggregate.
- Try the synthetic demo with Docker Compose or Go.
