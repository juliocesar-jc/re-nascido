# RE:NASCIDO: project context

This file gathers the context for someone who has never seen the project. The full history is in `NOTES.md`; where the two differ, this one wins.

## The project
The official Resident Evil Re:Verse server (Steam 1236300, build 11027038) was shut down. RE:NASCIDO is a single program, `RE-NASCIDO.exe`: launcher, local server, visual mod, installation and update, to play against bots or with friends on an ordinary network (Radmin VPN, another VPN or your home network). It is a fan project, maintained by the RE:NASCIDO team. The code is open, under the MIT license (`src/LICENSE`, which must stay in the repository and inside the program).

The maintainer reads Brazilian Portuguese: answer them in it, in simple words. Everything in the repository is in English, except README.md.

## How it works
- The game accepts another server through a Steam launch option: `/Rebe/HjmUriStr:http://<ip>:5080`. No original game file changes, and it still opens through Steam as usual.
- Game source: Steam or External (the person points to the folder). With External, the program is opened directly, with the same option. It is recognized by the `re_chunk_000.pak` next to it and by the `HjmUriStr` text inside the exe, because the name may differ. See `internal/setup/source.go`.
- `RE-Nascido.exe` is the launcher, a native Windows window, with the server inside it (TCP 5080 and UDP 5070). Closing the launcher closes the server. There is no web page: port 5090 only lets a second launch bring the window that is already open to the front.
- Bot mode: listens only on 127.0.0.1. Friends mode: also listens on this PC's IP on the chosen network. Launchers find each other through port 5071 (`internal/door`): UDP to search and HTTP to ask to join. Each person has an Ed25519 key; the host accepts once, and only the address of someone accepted talks to the game server.
- Firewall: the program itself creates the rules (TCP on the game port and 5071, UDP 5070 and 5071), only for itself, only for local networks and VPN ranges. It asks for administrator once, and the rules stay until removal.
- Installation: the downloaded file copies itself to `%LOCALAPPDATA%\Programs\RE-Nascido` (`internal/setup/program*.go` and `cmd/re-nascido/install_windows.go`) and opens the copy. The folder is only used or deleted if it has the `instalado-pelo-RE-NASCIDO.txt` mark. Next to `config/templates` it does not install: it runs right there.
- Update: `internal/update`. The version is the `Version` constant; the release must have the tag `v<Version>` and the file `RE-NASCIDO.exe`. The SHA-256 published by GitHub is checked. Only final versions are offered: drafts, pre-releases and tags with a suffix (`-rc1`) are ignored. Steps in `docs/releasing.md`; `.github/workflows/check-release.yml` flags wrong settings.
- Visual mod: a new file, `re_chunk_000.pak.patch_001.pak`, next to the original.

## Where each thing is
- `src`: server, bots and launcher, in Go.
  - `internal/launcher`: the whole interface, drawn with Direct2D and DirectWrite, in the style of the Resident Evil Requiem menus. `title_windows.go`: menu and server status. `pages_windows.go`: setup, play with bots, host and join. `options_windows.go`: the three Options tabs, Advanced, and the difficulty with the fine tuning below it. `friends_windows.go`: the friends list. `won_windows.go`: the achievements. `actions_windows.go`: the buttons and the questions. `words.go`: texts in Portuguese, English and Spanish. `fonts_windows.go` and `fonts/`: the free fonts embedded in the exe, with their licenses. `lang.go`: translation of what `internal/panel` answers (new text there has to be added here).
  - `internal/art`: reads the backgrounds from the installed game when it opens, and draws the brush strokes and scratches. No game image goes into the exe or the repository; without the game, the background is plain. `internal/pak`: reader for `re_chunk_000.pak`. `internal/win`: COM calls.
  - `internal/panel`: what the launcher does. `panel.go`: actions. `online.go`: hosting and requests. `guest.go`: searching and joining. `roster.go`: who has been accepted (`config/amigos.json`). `program.go`: setup, update and removal. `elevate_windows.go`: firewall. `account.go`: "Max out the account", for both sources (with External, the save is looked for in the chosen folder or, with Goldberg emulation, in `%APPDATA%\GSE Saves`; see `internal/setup/extsave.go`). `check.go`: the "Run tests" button. `overlay.go`: what the F8 panel shows and can do. What the panel writes in Portuguese goes through `Say` before it appears outside the launcher.
  - `internal/setup`: game, shortcuts, installation. `find.go`: looks for the game the first time. `visual.go`: adds and removes the visual mod. `visualmake.go`: builds the visual on the PC, from the person's `re_chunk_000.pak` (title logo, stamp on the loading and result screens). `visualtext.go`: the phrases, in English and Portuguese, and their replacement in the game texts. `bc.go`: image reading and compression (BC1 and BC7). The exe only carries `brand.bin.gz`, made from our logo; nothing from the game goes into the exe or the repository. If you change what the build generates: change `visualVersion`, and the test with `RENASCIDO_JOGO=<game folder>` warns you (`realLook`). `steamoption.go`: removes from Steam the address that old versions wrote.
  - `internal/keeper`: small changes in the open game's memory, only when its code is byte by byte the one we know: the packs stay (`keeper.go`), the opening logos are skipped (`logos.go`), the round clock has the chosen length (`clock.go`), and the scripts of the Tutorial and Training maps stay off in matches (`script.go`). Everything is undone when the game closes.
  - `internal/navmake`: builds on the person's PC the bots' path grids (`data/nav`), from `re_chunk_000.pak`. The program only carries the list of which game files hold each map's floor. The tests that use the real maps are skipped where they do not exist, as on GitHub: run `RENASCIDO_JOGO=<folder> go test ./internal/navmake` and the tests on the PC.
  - `internal/overlay`: the window over the game (F8) and the quick notices. Pure Win32, without touching the game process. `texts.go`: the texts in the three languages; the menu names are the game's own. The key uses a keyboard hook (`WH_KEYBOARD_LL`), because the game does not let a registered hotkey through, and it only works with the game in front.
  - `internal/server`: starts and stops the server. `internal/httpapi`: login and API, with access control (`access.go`), the `/re-nascido` address (server open and room code, for the friends' program) and logging without secrets (`privacy.go`). `internal/lobby`: rooms and queue. With friends, the Standard Match waits for the host and everyone accepted who has the game open (`identity.go`, `awaited`). `internal/signaling`: UDP/DTLS. `internal/bots` and `internal/brain`: bots. `internal/save`: save format (`tree.go`) and the items the shop sells for points (`items.go`). `internal/achievements`: the 12 achievements. On Steam, a second copy of the exe itself, which opens and closes within seconds, talks to the game's `steam_api64.dll`, because Steam shows the game as open while that copy exists; with External, a file in Goldberg format.
  - `docs/`: protocol and reverse engineering.
- `visual-mod/parts.js`: rebuilds `src/internal/setup/brand.bin.gz` from the logo: `node parts.js ../logo/RE-NASCIDO-logo-white.png ../src/internal/setup/brand.bin.gz`. It needs ffmpeg on the PATH and does not use the game. Another ffmpeg version changes a few bytes: check the visual in the game and update `realLook`.
- `tools/make-brand.ps1`: rebuilds all the icons from the game's logo, `logo/RE-NASCIDO-logo-white.png`. It is the only logo of the project; do not create another version of it.
- `tools/make-icon.js <ico> <syso>`: rebuilds `cmd/re-nascido/icon_windows_amd64.syso`.
- `banner/`: the team has not yet chosen between `green` and `red`. The other two are an earlier drawn version.

## Build and test
- Everything at once: `powershell -ExecutionPolicy Bypass -File build.ps1` (needs Go, see `README.md`). Result in `dist/`.
- Server only, in Git Bash: `. tools/go-env.sh; cd src; go vet ./... && go test -count=1 ./internal/... && go build -trimpath -ldflags '-H windowsgui' -o RE-Nascido.exe ./cmd/re-nascido`
- Testing the panel without touching what the person uses: copy the exe and `config/templates` to an empty folder and run `RE-Nascido.exe --port 5191`. With `--no-window` it runs without a window.
- Checking the backgrounds: `RENASCIDO_JOGO=<game folder> go test ./internal/art`.
- Optional test with a real save: use a copy and the variable `RENASCIDO_SAVE=<copy>`.
- `serve --listen` and friends mode make Windows show prompts: warn the person first.
- Building with `-buildvcs=false` (the scripts already do) gives the same exe on any PC with the same Go.
- The release build is unsigned; the artifact is named `RE-NASCIDO`.

## Team decisions
- The name RE:NASCIDO in everything that is shown, and "In-game panel" for the F8 window. Internal names do not change: `RE-Nascido.exe`, the program folder and the `RE-Nascido: ` prefix of the firewall rules, or existing users lose their installation. Resident Evil Requiem menu style: black and white, with red only in the logo. No person's name in the mod, the programs or the documents.
- Opening the shortcut opens only the launcher; the game opens through **Play with bots**, **Open server and play** or when the host accepts.
- Everything stays in the launcher, nothing outside it (decision of 26/12/2026). Options has three tabs (Game, Bots, System); what almost nobody uses goes to Advanced. With friends, the main path is the Standard Match, without a password; the passcode room is optional. Nobody types an IP: the address field only appears when the search finds nobody.
- No PowerShell or console window appearing to the person.
- A single file to download, `RE-NASCIDO.exe`. No .bat and no zip.
- The project accepts the game from Steam or from a chosen folder, through the source selector (decision of 24/12/2026, replacing "Steam only"). The selector only finds and opens the program already in the folder: it does not get around protection, does not touch the original files or `steam_api64.dll`, and the project still does not distribute game files.
- Very strict security. Third-party code is read before it runs, and the result is told to the person. Do not use prebuilt binaries.

## Agreed limits
- The Premium Pass and the 8 skin packs (`DLC_00_Pass`, `DLC_01` to `DLC_08_Skin`) are unlocked for everyone. Decision of the project maintainer (27/12/2026): Capcom removed everything from the store, and it can no longer be bought. The unlock is done on each person's PC, with their own game files. Each has its own option in Options > Game (29/12/2026), and both are on by default.
- No game file in the repository or in the releases. The banners use game art and the images in `docs/media` show the game, by decision of the project maintainer (29/12/2026). Steam keeps working as usual. Keep a copy of any original file before changing it.
- Installation without administrator. An update is only downloaded after the person clicks. It asks before closing Steam.
- Antivirus: never ask to allow, create an exclusion or restore from quarantine. If it flags something, stop, warn and fix what the program does. On 21/12/2026 Defender flagged an old version (`Behavior:Win32/DefenseEvasion.A!ml`); the server in a separate process and the hidden PowerShell were removed because of that.
- Do not put in the repository or the releases: IPs, player lists, saves, logs, paths containing a user name.

## What has already worked in the game
Login, a match with bots, a match with a friend over Radmin (about 1 minute, on 21/12/2026) and the logo on the start screen.

## Still to be checked in the game
- External source with the real game: login, matches with bots and with friends. Only tested with a fake program.
- RC3: a match with bots between two real PCs; achievements on a Steam profile; shop items after "Max out the account"; Ctrl+V on the password screen.
- "Max out the account" inside the game, with the Steam source: only tested on copies of the save. With External and Goldberg it has already been checked in the game. It may unlock two achievements.
- Match clock with a different duration (1.0.0, `internal/keeper/clock.go`): with a friend on another real PC, who must see the same time. With bots, with a friend (two games on the same PC) and in the passcode room it has already been seen. The log should show "the next round lasts" and "the game's own clock counts it".
- Tutorial and Training area in a match without their scripts (1.0.0, `internal/keeper/script.go`): worked out from the game's code and tested against a fake memory, not seen in the game yet. The log should show "the tutorial and the training scripts stay off in matches". Check too that the game's own tutorial, from its menu, still runs.
- Bots standing still during the countdown and creatures leaving the dead (1.0.0): only tested in simulation.
- Premium Pass and packs one by one (1.0.0): checked in the files made from the real game, not seen in the game.
- New Easy, Medium and Hard (1.0.0): only measured in simulation.
- Visual built on the PC (1.0.0) on a fresh installation; replacing the old visual with the new one was already seen in the game on 29/12/2026.
- Installation, update and removal on someone else's PC.
- F8 panel and notices in full screen and borderless window. In a window, with the real game, they already work.

## Saved ideas
Match profiles. An on-screen notice about who is connecting, from the server only: the first test did not work (see `NOTES.md`), and the feature is off.
