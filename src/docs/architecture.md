# Architecture

One program, `RE-Nascido` (Go; one compiled-in library for zstd), in three modes (`tools` = developer tools):

```
RE-Nascido            launcher window; starts/stops a server process
RE-Nascido serve      the server:

 Re:Verse (Proton/Windows)                 RE-Nascido serve
 ─────────────────────────                 ─────────────────────
 HTTP  :5080  ───────────────────────────▶ internal/httpapi    HTTP API + notification WebSocket
                                              └─ internal/lobby  accounts, matchmaking, game sessions, bot accounts
 UDP   :5070  ◀──────────────────────────▶ internal/signaling  DTLS-PSK, wire transport, relay between players
                                              └─ internal/bots   a bot per fake account (host mode / bot-hosts replay)
                                                   ├─ internal/brain    behaviour
                                                   ├─ internal/nav      paths / line of sight on the map grids
                                                   └─ internal/usercmd  input encoding
 game memory ──(small reads)──────────────▶ internal/tracker   player positions (Linux /proc, Windows ReadProcessMemory)
```

| Package | Role |
|---|---|
| `cmd/re-nascido` | entry point: panel or `serve` |
| `internal/httpapi` | the game's HTTP services, `config/responses/<path>` overrides, notification WebSocket, TLS auto-detect (port 443 setup) |
| `internal/lobby` | players (by IP; names from `config/players.json`), tickets, sessions, pushes; `--bots N` fake accounts `bot-1..N` |
| `internal/signaling` | DTLS 1.2 PSK server (AES-GCM / hand-written AES-CCM-8), the game's reliable transport and conversation, relay |
| `internal/bots` | peer handshake, index stream, host-mode bots (`hostbot.go`), bot-hosts replay (`replay.go`), character loadouts |
| `internal/brain` | positioning, spreading out, line of sight, bursts, dodges |
| `internal/nav` | walkability grids: A*, string pulling, line of sight, reachable spots |
| `internal/usercmd` | survivor and creature input windows |
| `internal/wire` | codec (LZ + rANS), packets, reliable stream decoder, ack-only joiner |
| `internal/netid`, `peerhash`, `msgpack` | network object ids, account hash, msgpack subset |
| `internal/tracker` | reads every player body's position from the game, rebased to the module's load address |
| `internal/launcher` | the window (Windows only): menus drawn with Direct2D, calls `internal/panel` |
| `internal/art`, `pak` | launcher backgrounds, read from the installed game's archive when it opens |
| `internal/panel` | the launcher's actions, writes `config/players.json` / `config/bot_script.json`, supervises `serve` |
| `internal/setup` | installation on Windows: find the game, the look and the packs, shortcuts, launch the game |
| `internal/keeper` | small changes in the open game's memory, undone when it closes: packs, opening logos, round clock, map scripts |
| `internal/navmake` | makes the walkability grids out of the player's own game |
| `internal/logx` | log lines to stdout and `logs/requests.log` |
| `internal/paths` | the folder layout (config/, data/, logs/) |
| `internal/devtools` | developer tools (`RE-Nascido tools ...`): archive reader, collision paths, grid builder, type database |

## Threads and timing
The signaling server runs on one goroutine: a socket loop with a 4 ms read timeout that also runs each
connection's scheduler (a heap of timed sends). Bot input streams are self-rescheduling 80 Hz callbacks on that
scheduler, so all per-connection state is touched by one goroutine. The lobby has its own lock and a 250 ms matcher
goroutine. The tracker polls at 10 Hz on its own goroutine and publishes snapshots atomically. Startup work
(character-name table, navigation grids and their connectivity) takes about 80 ms.

## Configuration files
| File | Written by | Read by | Purpose |
|---|---|---|---|
| `config/panel_settings.json` | panel | panel | panel state |
| `config/players.json` | panel | lobby | display names (`127.0.0.1` = you, `bot-N` = bots) |
| `config/bot_script.json` | panel | signaling, bots | the active bot script (template + bot behaviour) |
| `config/templates/host.json` | - | panel | template: you host, bots join |
| `config/templates/bot-hosts.json` | - | panel | template: a recorded bot hosts, you join |
| `data/game/loadouts.json` | bots | bots, panel | characters learned from your PlayerJoin |
| `logs/panel_started.json` | panel | panel | settings of the running server |

## Data
| Path | Contents |
|---|---|
| `data/game/static_hello_ids.json` | the 113 static scene objects a joining bot says hello to |
| `data/recordings/host_timer7_f2722fd2.log` | the host session replayed in *Bot hosts* mode |
| `data/mcol/` | 909 collision meshes extracted from the game archive (not in the repo; `tools pak dump`) |
| `data/nav/` | per-map walkability grids and `index.json`, made on each PC by `internal/navmake` (not in the repo) |
| `data/game/tdb_type_hashes.json`, `tdb_methods_runtime.bin` | game type names/hashes and method addresses (not in the repo; developer tools only) |

## Logs
| File | Contents |
|---|---|
| `logs/server_stdout.log` | server output: `[lobby]`, `[signaling]`, `[hostbot]`, `[tracker]` lines, bot status every 2 s |
| `logs/requests.log` | every HTTP request and log line (grows; delete freely) |
| `logs/bot_rx.log` | messages each bot received while loading (diagnosing loading stalls) |
| `logs/host_pos.json`, `data/recordings/trail.jsonl` | tracker output (trail = positions at 2 Hz, used to validate grids) |
| `logs/panel.log` | panel output |

## One-click setup (Windows, `internal/setup`)
| Command | What it does |
|---|---|
| `RE-Nascido setup [--game DIR]` | finds the game (Steam path from the registry, `libraryfolders.vdf`, `appmanifest_1236300.acf`), keeps a copy of the program and creates the shortcuts |
| `RE-Nascido play` (the shortcut, the panel's Play button) | panel + server, then `steam.exe -applaunch 1236300 /Rebe/HjmUriStr:http://127.0.0.1:<port>`; if a panel is already open it is asked to do it (`POST /api/play`) |
| `RE-Nascido uninstall [--game DIR]` | removes the shortcuts, and the achievement blocker of early versions if it is there |

A release is the executable alone. `assets.go` (module root) embeds the run-time files: `config/templates`,
`static_hello_ids.json`, `loadouts.json` and the bot-hosts recording (packed with gzip).
The root folder is the executable's folder or the working directory when it holds `config/templates`; otherwise the
per-user folder (`%LOCALAPPDATA%\RE-Nascido`, `~/.local/share/RE-Nascido`). Missing embedded files are
written there at start and existing files are never overwritten. In the per-user case setup also copies the
executable there and points the shortcuts at the copy.
