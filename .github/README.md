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
| [`eventlog/`](../eventlog) | Elara logging | Message edit/delete logs (incl. saved copies of deleted images), channel, role, member, server and voice logs. One embed layout for all: a sentence as title, the member's avatar in the corner, the same footer everywhere (action icon, server name, time), small row icons (uploaded once as the bot's own app emojis), name + ID under every mention. Voice moves name who was moved and by whom; VC-generator hops are one post. Never posts bans/kicks/timeouts (the mod log has them) and, optionally, changes made by bots. Icons are drawn by `go run ./eventlog/genicons/main.go` |
| [`dashlayout/`](../dashlayout) | - | Dashboard Layout page (Core): hide unused sidebar pages, "New!" badges and Quick Setup, or go back to the classic look (off = `frontend/static/css/avaria-theme.css`, Discord-like with the MinimalCord Reborn colours and one size for every control; font in `frontend/static/fonts/`). Also a 2-line edit in `frontend/templates/cp_nav.html` to hide empty groups |
| [`birthdays/`](../birthdays) | - | Members save their birthday, the bot celebrates with a post, a role for a day and XP |
| [`wrapped/`](../wrapped) | - | Counts messages and voice time for a yearly recap, numbers only, members can opt out |
| [`pets/`](../pets) | - | A server pet that lives from chatting and pets for every member, drawn by the bot itself. Every database step may only add **one** column: the bot skips a step whose first column exists (checked by `TestSchema`) |

Commands work as slash commands, by mentioning the bot, or with the server prefix (`?` live, `--` test bot). Official YAGPDB turned prefix commands off by default in Sept 2026; we turn them back on with `YAGPDB_ENABLE_PREFIX_COMMANDS=true` in the NAS `docker-compose.yaml`.

Plus no-code replacements done in the dashboard: Twitch feeds (built into YAGPDB, replaces Streamcord) and a member count channel (custom command, replaces ServerStats).

## Parking the test bot

When nothing is being tested, the test bot can be switched off without losing its data:

```bash
sudo bash /mnt/Cloud/YAGPDB/testbot.sh park     # stop it, skip its 03:00 updates, no watcher alerts
sudo bash /mnt/Cloud/YAGPDB/testbot.sh unpark   # start it and update it to the latest nightly
sudo bash /mnt/Cloud/YAGPDB/testbot.sh status
```

While it is parked, official updates still reach the live bot after the 2-day wait, just without the test bot trying them first.

## Rules that keep official updates conflict-free
- Every feature lives in its **own folder**. Official updates never touch those.
- Official files we edit, kept as small as possible:
  - `cmd/yagpdb/main.go`: one import + one `RegisterPlugin()` line per feature, marked `// AVARIA`.
  - `frontend/templates/cp_nav.html`: `{{if .Items}}` around the sidebar group, marked `AVARIA` (hides empty groups).
  - `frontend/templates/cp_main.html`: one line that loads `avaria-theme.css` and `avaria-size.js` (dashboard size, in the menu behind your name) unless the classic look is on. Also a block that loads the better template editors: `frontend/static/js/avaria-editor.js`, `frontend/static/css/avaria-editor.css` and the CodeMirror add-ons in `frontend/static/vendorr/codemirror/addon/` that upstream removed. Both marked `AVARIA`.
  - `moderation/punishments.go`: ban DMs leave out the appeal link (the dashboard address) when the Appeal Ban button is on, marked `AVARIA`.
  - `lib/discordgo/gateway.go`: the bot status only sends the custom-status line for `-type custom`, so "Watching …", "Competing in …" etc. show, marked `AVARIA`.
  - `moderation/modlog.go`: mod log posts use the event log style (built in `moderation/modlog_avaria.go` with `eventlog.NewPost`); the `reason` command works on old and new posts. Marked `AVARIA`.
  - `moderation/commands.go`: the `report` command posts in the event log style (`avariaReportMessage` in `moderation/modlog_avaria.go`). Marked `AVARIA`.
  - `common/templates/context_funcs.go`: `sendDM` logs why a DM did not go out (closed DMs, rejected message) instead of dropping it silently. Marked `AVARIA`.
  - `commands/yagcommmand.go`: one line in `PostCommandExecuted` that posts replies as short embeds (`commands/replies_avaria.go` for errors and wrong arguments, `moderation/replies_avaria.go` for the mod commands). `exec` in custom commands still gets the plain text. Marked `AVARIA`.
  - `moderation/ban_appeal_review.go`: ban appeals post in the event log style; the decision becomes a Status row. Marked `AVARIA`.
  - `twitch/bot.go`: one line that gives the custom announcement `{{.Avatar}}`, the streamer's profile picture (`twitch/avaria.go`). Marked `AVARIA`.
  - `twitch/web.go`: one line that sets the page address, so reloading after deleting a feed does not delete it again and show an error. Marked `AVARIA`.
- This readme lives in `.github/` so it never clashes with the official `README.md`.
- If an official change ever does clash, the updater stops, keeps the old bot running and alerts. Then we fix the merge by hand on the PC and push.
