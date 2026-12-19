# YAGPDB · AVARIA edition

Self-hosted fork of [botlabs-gg/yagpdb](https://github.com/botlabs-gg/yagpdb) running the bot for the **AVARIA** Discord server on our own NAS.

> This fork never sends anything back to the original project. It only *pulls* official updates in.
> The original YAGPDB readme is in [`/README.md`](../README.md).

## Which is which

| | **`stable`** | **`nightly`** |
|---|---|---|
| Runs | the **live** bot in AVARIA | the **test** bot on the test server |
| NAS folder | `/mnt/Cloud/YAGPDB` | `/mnt/Cloud/YAGPDB-nightly` |
| Dashboard | `http://192.168.2.86:5000` | `http://192.168.2.86:5001` |
| Containers | `yagpdb_app`, `yagpdb_db`, `yagpdb_redis` | `yagpdb_test_app`, `yagpdb_test_db`, `yagpdb_test_redis` |
| Official updates | merged in only once they are **≥ 2 days old** | merged in **immediately** |
| Our features | only ones that passed testing | everything in progress |
| Update schedule | daily 04:30 | daily 03:00 |
| Data | real AVARIA data | its own separate database |

Also in this repo:

| Name | What it is |
|---|---|
| `master` | Plain mirror of the original project. Never edited by us. |
| tag `backup-live-2026-12-09` | Frozen copy of the exact code the live bot ran when the fork was made. Restore point, never moves. |

## How updates flow

```
original botlabs-gg/yagpdb ──(immediately)──────► nightly ──► test bot   (03:00)
          │                                          │
          └──(after 2 days)──► stable ◄──(you approve)┘
                                 │
                                 └──► live bot  (04:30)
```

Each run of the NAS updater (`update_yagpdb.sh live|nightly`):
1. fetches our branch and the official code
2. stops if nothing changed
3. merges them on the NAS (nothing is pushed anywhere)
4. **makes a full backup** (database, Redis, config, secrets, exact code version)
5. builds the new version while the old bot keeps running
6. restarts and checks that the bot stays up for 90 seconds
7. posts the result to `#nas-alerts`

If the merge clashes, the backup fails or the build fails, the running bot is left untouched and `#nas-alerts` says why. Live and nightly never build at the same time.

## Our additions (approved and on `stable` since 2026-12-19; new ones start on `nightly`)

| Folder | Replaces | What it does |
|---|---|---|
| [`invitetracker/`](../invitetracker) | Invite Tracker bot | Works out which invite each new member used, posts it, `/invites` / `/inviteleaderboard` commands |
| [`eventlog/`](../eventlog) | Elara logging | Message edit/delete logs (incl. deleted images), channel, role, member and voice logs |
| [`dashlayout/`](../dashlayout) | - | Dashboard Layout page (Core): hide unused sidebar pages, "New!" badges and Quick Setup. Also a 2-line edit in `frontend/templates/cp_nav.html` to hide empty groups |

Commands are slash commands (or mention the bot, e.g. `@bot invites`): official YAGPDB turned built-in prefix commands off by default in Sept 2026.

Plus no-code replacements done in the dashboard: Twitch feeds (built into YAGPDB, replaces Streamcord) and a member count channel (custom command, replaces ServerStats).

## Rules that keep official updates conflict-free
- Every feature lives in its **own folder**. Official updates never touch those.
- The only official file we edit is `cmd/yagpdb/main.go`: one import + one `RegisterPlugin()` line per feature, marked `// AVARIA`.
- This readme lives in `.github/` so it never clashes with the official `README.md`.
- If an official change ever does clash, the updater stops, keeps the old bot running and alerts. Then we fix the merge by hand on the PC and push.
