# AVARIA fork of YAGPDB

Fork of [botlabs-gg/yagpdb](https://github.com/botlabs-gg/yagpdb) for the self-hosted bot on the NAS.

| Name | Type | What it is |
|---|---|---|
| `master` | branch | Mirror of upstream. Never edited. |
| `backup-live-2026-12-09` | tag | Frozen copy of the exact code the live bot ran when the fork was made (upstream `5f63131f`). Restore point, never moves. |
| `stable` | branch | What the **live** bot runs: upstream + features you approved. The live updater merges upstream `master` into it every night. |
| `nightly` | branch | What the **test** bot runs: upstream + work in progress. The nightly updater merges upstream `master` into it every night. |

Features go: `nightly` (test bot) → you approve → merged into `stable` (live bot).

Rules that keep upstream merges conflict-free:
- New features live in their own top-level folders (planned: `invitetracker/`, `eventlog/`).
- The only edits to upstream files are the `RegisterPlugin()` lines in `cmd/yagpdb/main.go`, plus small, clearly marked patches when unavoidable (e.g. modlog embed styling).

Setup notes: `C:\Users\Wolfy\Claude Code\YAG\` on the PC.
