# RE:Nascido: RE:Verse on a local server

Project diary, in order. Some files and paths mentioned in the older parts no longer exist; the current state is in `CONTEXT.md` and `README.md`.

## What was found out (21/12/2026)
- The "Service for this title has ended" notice comes from a file Capcom still publishes:
  `https://hjm.rebe.capcom.com/systems/RVS-B-WW/40000/system.json`, with `"working_state": "end"`.
  The copy that sat in `referencia/` left the repository on 29/12/2026.
- The game itself accepts another address through a launch option: `/Rebe/HjmUriStr:http://<ip>:5080`.
  No game file was changed, and it still opens through Steam.
- Installed version: build 11027038.

## What works
- `servidor/servidor.js` (Node, no dependencies): full login and notifications, on 127.0.0.1 only.
- Test of 21/12/2026: the game did the whole login and then asked for a match
  (`POST /v1/matchmaking/ticket`) and a room (`POST /v1/gameSession`), which the server refuses with 503.

## Server in use (21/12/2026)
- Code in `src`. The .exe is always compiled here.
- Review: the code was read in full, no malware, no telemetry and no downloads. It reads the game's memory but does not write to it.
- Fixed:
  - any file on the PC could be read over the network (confirmed in a test on the original code);
  - the log recorded the Steam ticket and the tokens;
  - the server listened on all networks. Now only on 127.0.0.1; for friends, only through the panel's Players tab;
  - size limits for HTTP requests and UDP messages; the stop button only ends the server itself.
- Matches with bots can unlock Steam achievements.
- Compile again (Git Bash, inside `src`):
  `. ../tools/go-env.sh && go test -count=1 ./internal/... && go build -trimpath -o RE-Nascido.exe ./cmd/re-nascido`
- Panel: http://127.0.0.1:5090. Game ports: TCP 5080 and UDP 5070.
- With bots on, each person lands in a separate match in public search. That applies only to Play with bots; with the friends list open, see "Bots with friends" near the end.

## RE:Nascido interface (21/12/2026)
- Open with the `RE-Nascido` shortcut or `Abrir RE-Nascido.bat`: both open only the panel, and the Play button starts the server and opens the game (team request). The program is `RE-Nascido.exe`.
- The panel is a single file: `internal/panel/page.html`. It is inside the .exe, so after changing it you need to compile.
- Resident Evil style, always dark, with the logo's red. Top line: red and straight with the server off, green and pulsing with it on.
- Icon, file information and manifest: `logo/RE-NASCIDO.ico` becomes `cmd/re-nascido/icon_windows_amd64.syso` with `node tools/make-icon.js <ico> <syso> <4-number version>` (RC6 is 1.0.0.6), and the build embeds it by itself. Regenerate for each version.
- Original logos in `logo/`; the panel uses `internal/panel/logo.png` (reduced white version), also embedded in the .exe. File names use a hyphen because Windows does not accept ":".
- Keep the LICENSE file (MIT license), with the copyright line it has: the license requires it.
- The Easy, Medium and Hard levels are ours; Hard is the same as the bots' original behavior.

## Online mode (21/12/2026)
- The panel's Players tab (list and invite; the play buttons and "Who's here" are under Play) (`internal/panel/online.go`). The server opens only on the Radmin IP and only for the IPs on the list; `serve --listen` requires `--friend`.
- It is not saved: when the panel is reopened, the server comes back closed. Closing the panel stops the server opened for friends.
- Firewall: a script with administrator permission creates 4 rules (group "RE-Nascido online"), waits for the server to close and deletes them.
  Two allow TCP 5080 and UDP 5070 only for friends; two block the rest on the Radmin network. It also deletes the broad permission created by the Windows prompt.
- All of Radmin is a single network (26.0.0.0/8), so filtering by "subnet" protects nothing: it has to be by IP.
- Fixed: a malicious player could hang the server with an empty fragment (test in `internal/signaling/session_test.go`).
- The friend only uses the Steam launch option with the team's Radmin IP. They receive no file.
- Testing `serve --listen` by hand makes Windows show the firewall prompt to the team: warn them first.

- Panel: "Play with friends" opens the server and the game; "Copy invite" builds the text with the current Radmin IP.
- "Who's here": the server writes `logs/presence.json` (`internal/lobby/presence.go`) and the panel reads it. "No response" is only a warning, nobody is removed for it.

## Tests done
- 21/12/2026, 19:00: the friend's PC reached the server over Radmin, with the temporary firewall in place. Login failed only because of a `/` at the end of the Steam option; the server now accepts it.
- 21/12/2026, 19:04: the friend joined the private room, but the server sent their game to 127.0.0.1 (Go removes Host from r.Header) and both dropped. Fixed in `internal/httpapi/httpapi.go`; two simulated players in `internal/signaling/two_players_test.go`. Repeated at 19:07: the match with the friend worked (about 1 minute; it did not run until time ran out).
- Match with 3 bots in the Village, on 21/12/2026: it worked, but lasted about 3 minutes. No match had been played until time ran out before 20:50.

## What is missing
- Check with the friend the one-click "Play with friends" and the "Who's here" list in a real match.
- Team ideas left for later: diagnostics in Portuguese and match profiles.

## Community projects
- https://github.com/lannahirave/reverse-fanmade (C#/.NET): private group over ZeroTier, with one relay per player.

`servidor.js` (our first server, login only, no longer used by the shortcut) follows the protocol described in `src/docs/protocol.md`.

## On-screen notice from the server, without a mod (21/12/2026, still to be tested in the game)

- The game has no free text field coming from the server. Maintenance uses ready-made phrases (only the date changes) and kicks the player out of login; the terms of use use the game's own text.
- What the server can write: the name of whoever sends a friend request or a match invite (up to 31 characters).
- `config/aviso.txt`: each line (5 at most) becomes the name of an invented sender (`aviso-1`…). Without the file, nothing changes. Code: `internal/lobby/notice.go`, `noticeReply` in `internal/httpapi/httpapi.go`.
- The server notifies the game 15 s after it connects (`messaging:received`). The log shows `NOTICE: game asked ...` if the game went to fetch the name.
- Decoded game texts: `Msg_System_Receive_Friend_Apply`, `Msg_System_Receive_Invitation`, `Msg_Lobby_Confirm_AgreeFriend` ("Accept friend request from {0}?").

### Test result (21/12/2026, 19:39) and search for announcements

- The team tested it: it did not work. The game asked for the list and received the 2 requests and the 2 invites, queried the senders' presence, but did not ask for the names or react to the live notice. Login and a bot match worked with the notice on.
- Probable mistake of ours: `messageType` only went inside `data.data`; judging by the executable's texts, the game reads it in `data`. Fixed, not tested in the game. The notice is OFF (`config/aviso.txt` deleted).
- Announcements from the official days: the "What's new in this update" window (`Msg_UpdateInfo_*`, `UpdateInfoUserData`). The texts are inside the game files; only the `TUVer` version comes from the server. There is no news screen or news address in the executable.
- The game's web pages (terms, privacy) have a fixed Capcom https address, outside what the server controls.
- The team decided (21/12/2026): keep the launcher, without a mod.

## Visual-only mod: RE:NASCIDO logo (21/12/2026, still to be tested in the game)

- Folder `visual-mod`: `Instalar.bat`, `Remover.bat`, `RE-NASCIDO-visual.zip` (for friends), `montar.js` (builds the package; only Node and ffmpeg, nothing downloaded).
- The game executable has the pattern `%ls.patch_%03d.pak`, so the mod is a new file, `re_chunk_000.pak.patch_001.pak`; the original does not change.
- It replaces `UI/GUI/StartGameUI/Texture/T_StartGameUI_Logo_RE.tex` and `_BIO.tex` (version 31, 1024x512, BC7 sRGB). The package's check field was set to zero.
- The friend notice stays off.
- The game accepted the mod (the team saw the logo on the start screen on 21/12/2026). Version 2: logo aligned with the original's margin and the phrase "UM PROJETO DE FÃ" ("A FAN PROJECT") below it (Bahnschrift bold, `frase.png`), at the team's request.

## Installable mod for friends (21/12/2026)

- Folder `instalador-amigos`, package `RE-NASCIDO mod.zip`. The team asked: install once and afterwards just click Play on Steam, with no shortcut and no questions (the shortcut version was dropped).
- `RE-NASCIDO.ps1`: puts the logo and writes `/Rebe/HjmUriStr:http://<servidor.txt>` into the game's launch option (Steam's localconfig.vdf), with Steam closed, a copy of the file beforehand, the person's options preserved and a removal that takes out only our part.
- On the server owner's PC (the IP in servidor.txt belongs to the PC itself) it uses 127.0.0.1, because bot mode only listens there.
- The game's `config.ini` is no use: the game code reads the address only from the launch options.
- It worked on real Steam on the team's PC (21/12/2026, 20:34): game opened through Steam with 127.0.0.1:5080, connected, with the logo. Still to be tested on a friend's PC.
- If the team's Radmin IP changes, replace `servidor.txt`; if the logo changes, copy the package from `visual-mod` to `logo.pak`; then rebuild the zip.

## Visual mod version 4: more RE:NASCIDO in the game (21/12/2026, still to be checked in the game)

- The team gave freedom for more additions: logo on the loading screens and thank-you messages.
- `visual-mod`: `montar.js` (builds everything), `bc.js` (image compression), `textos.js` (phrases, in English and Portuguese; the other languages do not change), `resultado-*.png` (the original backgrounds, opened).
- Changes: T_Loading_Tutorial/RPD/BakerHouse/Village, T_Result_RPD/BH/Village, loading tips (the tip stays, the phrase goes underneath, only when the tip has up to 3 lines), "Loading...", the quit question and the "What's new in this update" window (Msg_UpdateInfo_TU3 and TU3_A, because the server sends TITLE_UPDATE_3_5).
- Only the logo's blocks are rewritten in the images; the rest is identical to the original.
- The `logo.pak` of `instalador-amigos` is a copy of the `visual-mod` package. The installer now only closes Steam if the launch option needs to change.

## Match with bots that never ended (21/12/2026, fixed, still to be checked in the game)

- Match of 20:50: the game announced "time's up" (TimesUpMsg) at 20:55:23, exactly 5 minutes, and kept playing.
- Cause (read in the game code): at each stage of the match the game clears one confirmation per player and only leaves the stage when everyone confirms (RPCGameModeSysn). The bots confirmed only the first two. In the main stage theirs was missing, so the game never sent RPCGameModeToFinalState (f67ef985). The defect came from the original project, not from the mod.
- Fix: `roundSync` in `internal/bots/hostbot.go`: each bot confirms every stage, three times, because a confirmation that arrives during a stage change is lost. Test in `internal/bots/roundsync_test.go`.
- With people only, each game confirms by itself; with bots in the room the defect appeared too.
- To check: play a match to the end (the 1-minute Duration in the panel works for a quick test, but takes another path; the 5-minute one is the full proof). The log should show "confirming it to the host" and f67ef985.

## Installer with a window (21/12/2026)

- The team asked to replace the .bat with an installer with a logo and a clear name. It is `instalador-amigos/Instalar Mod RE-NASCIDO.exe`; to send it, the zip of the same name. The .bat version stayed in `versao-antiga-bat`.
- C#, a single file, with the visual and `servidor.txt` inside. `src/Mod.cs` (what changes on the PC), `src/Janela.cs` (appearance), `src/montar.ps1` (builds with the Windows compiler, nothing is downloaded).
- If the server IP or `logo.pak` changes: run `montar.ps1` and rebuild the zip (exe, LEIA-ME.txt and codigo without the test folder).
- Tests: `src/teste/Teste.cs`, in fake Steam folders, 34 passing. Defender on the team's PC flagged nothing. Not signed, so the blue Windows warning is expected. Still to do: click Install on real Steam and test on a friend's PC.

## Installer without an IP and with the Host tab (21/12/2026, version 5)

- The team does not want its own IP inside the installer: the person pastes the "host IP" (pasting the whole invite is accepted). `servidor.txt` no longer exists. Only 26.x.x.x or 127.0.0.1 is accepted. So changing the IP does not require a new installer.
- Host tab (team request): installs RE-Nascido.exe in a chosen folder, always in a `RE-Nascido` subfolder with its own mark; a "Hospedar RE-Nascido" shortcut; the folder noted in HKCU\Software\RE-NASCIDO. Code in `src/Host.cs`. Updating keeps the config; removing deletes only what is ours.
- The server exe creates what is missing by itself (assets.go), with factory settings. When the server changes: compile, run `montar.ps1` and rebuild the zip.
- Licenses: the code is MIT and may be distributed with the notice; Go is BSD. They are in `LICENSES.txt`, which goes in the zip and in the installed folder.
- Panel: the Players tab shows the host IP with "Copy IP", and the invite now explains the installer.
- Tested in fake folders (73 passing) and with the panel running outside the project. Still to be used on real Steam and on a friend's PC.

## Defender alert (21/12/2026, 23:49)

- "Behavior:Win32/DefenseEvasion.A!ml" on `src/RE-Nascido.exe`, which was quarantined. The team must not allow, restore or create an exclusion.
- It fired 0.2 s after clicking to start with bots, when the panel opens a second copy of itself as the server (it did not get to write server.pid). No PowerShell of ours ran in that session. Defender had queried the cloud 4 s earlier. At 21:56 friends mode had run without an alert.
- Defender does not say which action counted. The most suspicious part of the program is friends mode: encoded PowerShell, hidden window, administrator, changing the firewall (`internal/panel/online.go`). It is not proven that this was it.
- Source code equal to the saved patch, except `bot_script.json`, which the panel rewrites. The quarantined exe was not compared byte by byte.
- The v5 installer carries the same server inside, even for those who only play. Do not send it to anyone until fixed.
- Proposed fix, waiting for the team's yes: no hidden or encoded PowerShell, firewall in a visible window, server in the same process, player installer without the server.
- 23:51: second alert, the same, on `servidor-embutido.bin`. It was the server copy taken out of the installer during the investigation, without being opened. "FastPath" detection: Defender now recognizes the file just from it being written to disk. Do not extract or recreate copies of that version. Anyone using the v5 Host tab will likely have the server blocked.

## Fix after the alert (22/12/2026, installer version 6)

- The team authorized the three changes. The server runs inside the panel (`internal/server`, with Start/Stop); closing the panel closes the server. `server.pid` no longer exists. If the program crashes, the reason is in `logs/falha.log`.
- Firewall: `internal/panel/elevate_windows.go` asks for administrator and opens a normal PowerShell window, with the command in plain text. The script cannot have double quotes. The queries are also plain text, and "-ExecutionPolicy Bypass" was removed from shortcut creation.
- `montar.ps1` produces two programs: "Instalar Mod RE-NASCIDO" (play only, no server) and "Hospedar RE-NASCIDO" (both tabs). Each zip carries its own LEIA-ME.
- Tested with Defender on, no exclusion: starting and stopping the server with bots several times, installing into fake folders, scanning the files. No alert. Still to test friends mode, which asks for UAC, and a real match.
- If Defender flags it again: stop and warn the team, without changing the program until the alert goes away.

## Max out the account (22/12/2026, early hours)
- Team request: one button for everything that was paid and another for level and points, both optional.
- Progress is stored in the player's save, not on the server: `Steam\userdata\<account>\1236300\remote\win64_save\data00-1.bin` (Steam Cloud). It applies only to this PC's account.
- Format: DSSS header, the Steam account inside (checked, never changed), Blowfish CBC, murmur3 at the end. PR and BPP have their 16-bit halves swapped. Code in `internal/save`.
- "Max out" button (Settings): PR 999,999 (the game's limit) and 208,170 BPP (level 120). It keeps the save in `conta-guardada\<account>\original.bin`; while that exists, the option is on and the panel tops up the points when opening the game. "Restore my progress" returns the identical file.
- Left out: the Premium Pass and the 8 skin packs (`DLC_00_Pass`, `DLC_01..08_Skin`). `isPremiumBattlePassUnlocked` calls `ExtraContentsManager.isAvailable`, which checks ownership on Steam. Agreed at the time: do not simulate ownership. This changed in RC3, see below.
- Achievements that may unlock: "A Rising Challenger" (pass level 10) and "Hee-Hee-Hee Thank You!" (spend 10,000 PR).
- Tested on copies of the save; the team still has to confirm in the game. The previous program is `RE-Nascido.antes-da-conta.exe`.

## Security review of the packages (22/12/2026)
- Valid zips: `Mandar para amigos\Instalar Mod RE-NASCIDO.zip` (SHA-256 31e113a546e29554944be44f2c6d31650aa74084c40c92b796ee1d2188ff8234) and `Mandar para amigos\Hospedar RE-NASCIDO.zip` (bf793cb2bc20ba08840325b23ccda86d385f6c5a45071c853eae99ae77d00058). Any rebuild changes these numbers.
- Changed in this review: `config/bot_script.json` (the team's bot tuning, no personal data) was removed from inside the server; the panel sends `X-Frame-Options: DENY`; reinstalling works when the `conta-guardada` folder is left over; the hosting LEIA-ME mentions "Max out the account"; `montar.ps1 -Programa <exe>` chooses which server to carry.

## Folder organization (22/12/2026, overrides the paths mentioned above)
- `C:\RE-Nascido`: the `RE-Nascido.lnk` shortcut, `Mandar para amigos` (the two valid zips), `Programa` (what the team runs: RE-Nascido.exe, config, conta-guardada, logs) and `Projeto` (code, compiler, logos, license, these notes). The relative paths in this file start from `Projeto`.
- Do not delete `Programa\config` (player list and settings) or `Programa\conta-guardada` (the team's original progress).
- Updating the program: run `build.ps1` and, with the panel closed, copy `dist\RE-Nascido.exe` to `Programa`. The new zips also come out in `dist`.
- The RE-Nascido.exe in `Programa` is the same one that goes in the hosting package (SHA-256 43647a114c2ce4f7f0272798939e67752bd03dfdc79a5cf569a3b00afdddc872).
- The old one went to the Recycle Bin. The zip ending in `-03be` is the one from the Defender alert: do not restore it.

## Git repository (22/12/2026)
- `Projeto` became a git repository, to continue on another PC.
- `build.ps1` compiles with `-buildvcs=false`, so the exe's SHA-256 differs from the one the team already uses, with the same code.

## A single folder and personal data review (23/12/2026, installer version 7)
- People's names were removed (programs, game texts, documents) as was `config/bot_script.json`, which had personal bot settings. The panel creates that file by itself.
- `logo.pak.gz` (compressed) is the team's new package, without the phrase under the logo. `visual-mod` was adjusted to generate the same text; the package was not rebuilt from it.
- Server: the session key and tokens were fixed in the code. Now they are randomized at each launch. Login still to be checked in the game.
- Installer: shows the person's Radmin IP to copy, pre-fills the field with the host IP that is in the clipboard and opens the game at the end. In the panel, pasting a whole message into the IP field leaves only the IP.
- The two zips became the `Instalar RE-NASCIDO` folder, with a `readme.txt`. GitHub tests and builds on each push (`.github/workflows/build.yml`).
- Single brand (23/12/2026): everything uses the logo shown inside the game. The icons come from `tools/make-brand.ps1` (up to 32 px, only its "RE:") and the green and red banners swapped the dark logo for the white one.

## Overlay, room code and overall test (24/12/2026, installer version 8)
- Overlay (`internal/overlay`): F8 opens a window of the program itself over the game, with room code, players, bots, map, duration and turn off. Anything that removes someone from the match asks for a second confirmation. Key and notices in Settings, saved immediately.
- Quick notices at the top of the screen: someone joined, is in the room, left or dropped; room created; server turned off. They do not steal focus from the game. It is the "who is connecting" notice idea, now without depending on the game.
- The private room's four-digit code is created by our server, so it appears by itself in the panel, in the overlay and in the friends' program (`/re-nascido` address, only for those on the list). It disappears when the match starts or the room fills up.
- "Run tests" (`internal/panel/check.go`): Steam, game, version, visual, address written in Steam, server actually answering, Radmin, list, firewall and overlay.
- The panel warns if the game does not open within 90 seconds, and offers to install it through Steam when the game is not on the PC.
- "Instalar Mod" also became the program for playing: a PLAY button, the host server's status, the room code and F8. The visual version (`Mod.Versao`) stays 7, because the package did not change.
- Fixed: the "Host IP" text was hidden behind the text above it in the real window.
- Tested with a fake game (a full-screen window called Reverse.exe). Still to be checked in the game.
- `instalador-amigos/imagens`: screenshots of the programs, used in the README and sent with `readme.txt`. Made with invented names and IPs. When redoing them, do not use real data or capture the desktop.

## Game source: Steam or External (24/12/2026)
- Request: the project is free for both versions, so there is a selector in the panel (Play tab) and in the two installers. It replaces the old rule of accepting only Steam.
- External: the person chooses the folder, and the program is recognized (Reverse.exe, or the exe that has `HjmUriStr` in UTF-16 inside). `CrashReport.exe` does not have that text.
- The panel stores the choice in `panel_settings.json` (`source`, `game_exe`). While nobody chooses in the panel, the installer's choice applies (`JogoExterno` in the registry). The path only changes through the `/api/source` action, which checks the folder; what the page saves does not change the program.
- Installer: the host IP is stored in `HostExterno`, in the registry, and goes as an argument when the game is opened by PLAY. Steam is not closed or changed.
- "Max out the account" also applies with External, on request. The save (`win64_save\data00-1.bin`) is looked for only inside the game folder, never in Steam's; backup folders do not count, and with more than one save the panel does not choose. Each game folder keeps its own progress, in `conta-guardada\externo-<account>-<folder>`. With `steam_settings` in the folder (Goldberg emulation), the save used is the one in `%APPDATA%\GSE Saves\1236300`, and those in the folder are old; if `configs.user.ini` moves the save, the search goes back to the folder. Checked in the game on 25/12/2026: it turned on, the menu showed 999999 points, and turning it off brought back the previous save byte for byte.
- The server folder and the source share the same registry key: removing the server now deletes only its value.
- The images in `instalador-amigos/imagens` still predate the selector.

## Bots with friends (24/12/2026, still to be checked in the game)
- **Superseded on 28/12/2026:** today it is the opposite of what is below. Bots only fill the Standard Match and never join a passcode room (see "A passcode room is for people only").
- Option on the Play tab, off by default and saved in `panel_settings.json` (`friend_bots`). Off, nothing changes: with friends, people only.
- On, the bots join only the private room created by the host, because they move by reading the positions from this PC's game. A room created by a friend and a public match get no bots.
- The room has 6 seats and each person on the list has theirs reserved, even if they do not come. With 2 friends on the list, up to 3 bots fit; with 5, none.
- The seats are set aside when the room is created. Do not swap a bot for a person midway: both would use the same number in the connection and the host's game would crash. (Solved in RC3, see below.)
- The map and duration chosen in the panel do not apply with friends: `internal/bots/handler.go` ignores both in that mode.
- Tested with simulated players: host, 2 friends and 3 bots in the same room, and the public match gathering only the people. Still to see in the game how the bots treat more than one person: they aim at and follow the host.

## Fonts, visual and crash mid-match (24/12/2026)
- Crash fixed: with bots, the game closed by itself about 2 minutes into a match. The bots always sent 0 in `baseTimestamp` (first argument of `UserCmdMsg`), and so the host's game never discarded old commands: each one held a 4 KB block, until the 256 MB the game reserves for small objects filled up. Now the time just before the first command of the window is sent (`baseTimestamp` in `internal/bots/hostbot.go`). Do not go back to 0.
- `system.json`: the statistics address (`tmr`) needs to have a path (`/telemetry`). Without it, the game raises an error on each send attempt during the match.
- Launcher fonts in `internal/canvas/fonts`, embedded in the exe and all free: Cutive, Saira and Hind (OFL license) and Special Elite (Apache 2.0). They are the closest free ones to those used in Requiem (ITC American Typewriter, Kairos Sans and Neue Frutiger), which are paid. The license texts are in the same folder.
- The menu measurements (margins, row height, letter size) were taken from Requiem images at 1280x720. The reference images do not go into the repository.
- Joining a friend's game: the launcher asks the host through `/re-nascido` before opening the game. Just connecting is not enough: the server accepts and hangs up on anyone not on the list. Before, with the host off, the game got stuck on "connecting".
- "Run tests" also recognizes the visual by the package size, for folders copied ready-made, without the installer's note (`visualSize` in `internal/setup/setup.go`: change it together with `logo.pak.gz`).
- Checked in the game: a 5-minute match with 3 bots up to the result, back to the menu and another match right after, with stable memory. Also checked (25/12/2026): "Play with friends" with the Windows prompt accepted, which creates the four rules only for the list and removes them about 10 seconds after closing; and the game joining through the Radmin IP, authorized, up to the menu. Still to check: a friend joining from another PC and a match between people; and a real controller (only its code was tested).

## A single program and network search (26/12/2026)
- Team request: install, host and join in a single program, without typing an IP. `instalador-amigos` (the code is in the git history, up to 1.0.0 RC) and the IP list were removed.
- `internal/door`, port 5071: the host answers the search over UDP and receives requests over HTTP. The request's invitation is signed with the person's key and tied to their address, so copying someone else's request does not work. The list stores keys; old entries, with only an IP, get the key on the first request coming from that IP.
- The game server only knows addresses. So it starts closed at each launch, and the address gets in when the accepted person knocks. The launcher of whoever joined keeps knocking every 2 seconds: that is how it learns the room password.
- Firewall: the previous version removed the rules by itself about 40 seconds after opening, because the port query used a TCP table class that does not bring listening ports. Now the rules are permanent.
- The first program installed by 1.0.0 RC leaves a firewall helper open for up to 1 minute after closing. The new installation waits for it.
- Room password: the server creates 4 digits, and the game itself adds a letter that checks the digits. The calculation is in `lobby.Shown`. The game never sends the letter to the server.

## RC3: test between Steam and External (27/12/2026)
- Report: whoever joined dropped with "The network connection was lost" right after everyone joined. It has nothing to do with Steam or External. Each game talks to all the others in the match, bots included, and asks twice a second which seat the other is in (`01 03`). The bots only answered the host's game, and the guest's gave up on the match in about 9 seconds. The answer (`01 04 <seat>`) is in `internal/bots/guest.go`.
- Bot targeting: `internal/brain/target.go`. The closest in sight, with preference for whoever it is already fighting and less inclination to go after whoever already has another bot on them.
- `friend_bots` became on by default. Since RC2 wrote "off" without anyone choosing, `rev` in the settings marks that this switch has already been made.
- Password: Ctrl+V with the game in front types the password on the keyboard (`internal/overlay/type_windows.go`), because the game's field does not paste.
- Save: the items are in five lists (outfits, weapon skins, charms, backgrounds and poses). Everything in the game's catalog goes in: shop, free and premium pass of all seasons, and packs.
- Premium Pass and packs: the game only recognizes a pack if the scene that registers it (`app.village.ExtraContentsRegister`) is loaded, and it came in the Steam download. Our file in the game folder carries an `SCN_Contents_Extra.scn` built on the spot, from the one in the person's game, with the 9 records (`internal/setup/packs.go`). A first attempt, changing Steam's answer, froze the game. Checked on a separate copy, with no pack bought: 0 of 9 without the file, 9 of 9 with it.
- Seats: `internal/lobby/seats.go`. Every second the room fills the gaps with bots, without looking at the chosen number, and a bot leaves when someone arrives. Someone who closed the game held an empty seat forever; now it holds for 5 seconds. The seat of someone who has the game open, or is still going to open it, is reserved for 2 minutes (`seatWait`).
- Swapping a bot for a person with the room open: both use the same number in the connection, and a late packet for the bot made the server disconnect the host ("destination nonce/route mismatch"). Now it is ignored (`Gone` in `internal/signaling/directory.go`). The swap still needs to be seen in the real game.
- Friends: `internal/panel/roster.go` stores nickname, permission and last time seen. Whoever hosted the person also goes on the list, with "ask first".
- Achievements with External: `internal/panel/won.go` checks the emulation file every second with the game open, shows the notice (`internal/overlay/won_windows.go`) and keeps a copy in `config/conquistas.json`. Without the list in `steam_settings`, the emulation throws away what is earned.
- Controller: `internal/gamepad`. The panel opens with L3 + R3 held for half a second, because the game keeps reading the controller and nobody holds both together while playing. It was View + Menu, but in the real game those open the pause menu, and the D-pad then moves over "leave the match"; a saved `view_menu` works as `sticks`. The launcher only showed the keyboard again with a key or a click; now moving the mouse is enough.
- Achievements: the names on Steam are "1" to "12". The Pass level 10 one only unlocks when the level goes up in a match, so "Max out the account" has to ask for it.
- Empty icon on the taskbar: I could not reproduce it. The icon came from the exe file, which may be locked by the antivirus right after an update. Now it comes from the program's memory, and is handed over again when Windows creates the button.

## RC7: what was found out (28/12/2026)
- Human skills: each has a Ctl bit (0x2 in slot 1, 0x20 in slot 2) that a person's game turns on when the effect happens. The host only releases the effect when it rises with Active on (`SurvivorFirstAid.updateRemote` and the others). The times in `skills.go` (`ctl`) are estimated, not recorded from a person.
- Items on the map: `ItemHost` (0x147c56248), list at +0xa0, the item at +0x88 of each place. The host hands the item to whoever touches it. The addresses came from reading the game code; in a match, `logs` should show "items on the map can be read" and "health can be read". Without those lines, the search stays off and the rest works as before.
- Survivor health: `SurvivorStatus` +0x240 on the same object as the body.
- Hunk and Ada T-pose: seen in a match with Ada's hook (`HookShot`), with Hunk's invisibility (`Stealth`) and, for about a second, with the blade (`HiddenBlade`). Shortening or lengthening did not fix it. The three are `off` in `skills.go`, and the T-pose was no longer seen. Do not turn them back on without finding the missing animation.
- Each bot's creature: the host chooses by capsules at the moment of death (0 Fat Molded; 1 Hunter, Jack or Lycan; 2 Super Tyrant or Nemesis). The game drops about 8 capsules per match for everyone. The bot sends itself the item delivery message the host uses, and the game accepts it (`capsules.go`, seen in two matches). The odds are in `giftChance`; the log shows "comes back as".
- Creature standing still: `brain.place` blocked the floor ahead for 20 s for every 0.35 s in which the body did not keep up, and the body does not keep up during the transformation.

## RC6: what was found out (28/12/2026)
- Disappearing packs: `app.village.ExtraContentsManager.doReset` empties the pack list and set and orders the content folders turned off. The game calls this every time it returns to the title screen (connection lost, "Failed to connect to the network"). Afterwards it only turns back on the folders of the packs Steam says the person bought (`ExtraContentsController.requestActivate`, with the nine pack numbers written in the code itself), and our objects, which sit at the scene root, do not wake up again. Result: "The following content has been removed" on the next entry, for Steam and External.
- Reproduced here: enter the game, take the server down, ask for a match. The list goes from 9 to 0. With `internal/keeper` on, it stays at 9 and the game redoes login normally.
- `internal/keeper`: with the game open, it replaces the two calls that do the emptying (List.Clear and HashSet.Clear) with an instruction that does nothing, in the process memory. It only replaces if the function is, byte for byte, the one we know (the calls may point elsewhere). It looks first at the address of the latest game version and, if it is not there, in the whole program. Those who have the packs bought on Steam lose nothing: the game itself keeps turning their folders back on.
- I found no way to solve this with a scene file only: no game scene is recreated after returning to the title and stays alive until the next one, and the folder the game turns back on requires buying it on Steam.
- Bots and friends: every recorded session that mixed bots with friends from another PC froze at 96%. Cause: the joining game asks every participant (through the host) for each network object and only accepts the host's objects after all of them answer. The bots did not answer, so the friend never received their own body and the host removed them from the match at 60 s. Fixed in `internal/bots/guest.go` (`answerPeerRequests`); details in `src/docs/protocol.md`, "Requests among members".
- A bot's first message to another player needs to carry that player's token (map `{slot: token}` in the header). Without it the host forwards nothing and does not say so. It took four attempts to find out.
- Checked with two games open on this PC (one over 127.0.0.1, which hosts, and the other over the VPN address, which counts as a friend), in a Standard Match that the server filled with four bots: both load, the bots fight each other and the host (ten bot deaths in the first 80 s), the match lasts five minutes and closes by itself. Still to check between two PCs and in a passcode room.
- Careful when studying a match: logging every forwarded packet delays the bots' entry and their shots stop counting. It looks like a match defect and it is not.
- Seat rule (`internal/lobby`): with "Fill the Standard Match with bots" on, the bots take what is left in the Standard Match (when the host is in it). A host searching alone plays with bots if no friend is around, or after 60 s with the friend idle in the menu. Bots never join a passcode room, whatever the option (decision of 28/12/2026, see below).
- Download flagged as a virus (28/12/2026): the browser asks Defender for a cloud check when the download finishes, and the cloud condemned the RC6 file as `Trojan:Win32/Wacatac.B!ml` ("ml" = a machine learning guess, not a virus signature). The same file had passed the build's local check, and a copy that only changes one letter of the version passes everything: the verdict is per file and cannot be predicted from here. The build's local check still applies, but does not guarantee the download.
- What really solves it is a digital signature on the file (code signing certificate). Without it, each new file is judged from scratch. A similar project that gets no warning is signed with a Certum certificate in a person's name.
- What was done without a certificate: the file now carries name, version, description and license (Properties > Details) and a manifest. A file without this information counts against it in these classifiers.
- Bots standing still: `internal/tracker` asked Windows only once where the game was loaded. If the game had just opened, the answer came back empty, it assumed the default address and stuck with it until the game closed, reading no positions at all. Now it tries for 20 seconds before assuming.
- Six seats: the game has six fixed slots (six `RemoteSlot`, `maxPlayers` 6). You cannot reach 12 without modifying the game program.
- Intro: each logo disappears with a key. `internal/overlay/intro_windows.go` presses Space while the game is the front window. Space also counts as "Play" on the title and as confirm in the menu (in a test without a brake it even searched for a match on its own), so the key stops as soon as the game passes the title: `keeper.PastTitle` reads a number from the package manager that leaves zero at login. If it cannot be read, nothing is pressed. Measured: menu in 22 s with the option, against 32 s just to reach the title without it.
- Aim: `brain.aimStrain` (far, target sideways, first shot, aim that settles). Reaction: `brain.surprise` (front, side, back, far, who was just hit).
- Antivirus: the first version of `internal/keeper` unprotected the game's memory (VirtualProtectEx), wrote and requested a refresh (FlushInstructionCache). Windows antivirus flagged the whole file heuristically (`Trojan:Win32/Bearfoos.A!ml`), already at compile time. It was not necessary: the Windows write (WriteProcessMemory) already gets through for code and refreshes by itself, as it does for a debugger. With it alone the file passes clean, and the protection still applies (checked in the game). `build.ps1` now runs the antivirus on the finished file and stops if it flags it. No hiding function names to get through: if it flags again, change the way it is done or remove the feature.
- Bots "standing and flooding skills": the skill cadence was made up (`skillGap`, 1 to 2.2 s on Nightmare) and ignored the real cooldown (5 to 15 s). Each full-body skill locks the bot for 0.55 to 0.75 s. Now `skillDef.cooldown` carries the game's cooldown (`ActionSkillSetting.cooldown` in each character's skill data, with `InitCooldownPercentage` 50) and `skillSlack` only adds the bot's delay in noticing.
- Creatures: energy in `creatureProfile` (`regen`, `specialCost`, `ultCost`), taken from `BOWAttribueUserData` (bar 100, recharge per second) and from `PlayerBOWControllerThink.ActionInfo` (cost and cooldown per action). Fat Molded, Hunter and Nemesis are the game's numbers. Jack's, Super Tyrant's and Lycan's could not be separated by file (R1 30 to 50, L1 40 to 50) and were set to the most expensive value. The game's starting energy is not known; the bot starts with 60.
- Creature standing far from the target: `creatureReadyRange` made the creature stop at 85% of the range of a ready skill (Nemesis: 24 m) without checking whether it saw the target, and the skill itself requires seeing it. Now stopping requires the target in sight, on the same floor, and energy to pay.
- `internal/bots/fight_sim_test.go` runs one minute of fighting for each bot type at each difficulty on the real map, returning the position the way the game does. It measures the longest time standing doing nothing, the reloads and the attacks. The simulated victim only walks on valid floor (`Map.Walkable`); without that it leaves the map and the creature seems stuck.
- The bots still do not know their own health or the target's, and do not pick up items or viruses.
- Intro logos: `app.village.gameFlow.fsm.action.LogoSlideAction` shows them. `startState` and `inState` first ask the engine whether the game is the final version (`via.Application.get_Packaged`); if not, they go straight on, without opening or waiting for the logos. `keeper.SkipLogos` (`internal/keeper/logos.go`) replaces the two conditional jumps right after that question with direct jumps (one byte each, 74 to EB), only if the surrounding bytes are exactly the known ones. It has to be done before the game reaches the logos; `overlay.skipIntro` tries every 150 ms as soon as it sees the new game. Checked: applied 0.12 s after the game opened, and the game stayed open for 40 s. Do not touch `get_Packaged` itself: more than fifteen places in the game ask the same thing.
- Creature standing 2 m from the target: found by the simulation (enraged Fat Molded, 1 case in some 50). The leap needs more than 2.0 m and the normal attack up to 1.9 m; the creature stopped at 1.97 m, at the distance of the "ready" leap, and did nothing until the rage ended (6 s). General rule in `hostbot.go` (`readyStopPatience`, `readyStopOff`): stopping at skill distance without the skill firing for 0.6 s turns into melee for 3 s.
- Sliding bot (seen by the person in the test match of 28/12): shooting while walking sent `HOLD_WHEEL|FOCUS_HOLD`, the captured stance of someone shooting while standing. It now sends `HOLD_WALK|FOCUS_HOLD` with the step direction, shooting or not; the shot goes in the action bits and the counter. No capture of a real player walking and shooting: it is deduction, still to be seen in the game.
- T-pose on several characters (seen by the person in two matches of 28/12): it appeared in the same version that started shooting in the `HOLD_WALK|FOCUS_HOLD` stance. Reverted to what RC5 did: with the trigger pressed the stance is the captured `HOLD_WHEEL|FOCUS_HOLD`, walking or not; `HOLD_WALK` is only for walking with the weapon raised without shooting. So as not to slide, the bot only shoots at walking pace: the dodge sidestep and the run for the melee blow go with the weapon lowered. It is deduction from the order of events, still to be seen in the game.
- Match of 28/12 with file a6d7 (shot in the captured stance, new aim): the person scored 643 points, the best bot 200; the bots killed 11 times with a weapon (4 before) and 19 as a creature. They still saw a lot of T-pose and sliding. From their answers: T-pose only on humans, running or at the moment of a skill; sliding on a human walking and shooting and on a human running; skills show up neither on humans nor on creatures, although the log shows 286 requests. Current suspect for the T-pose: the human skills (the request arrives, the animation does not play). Pending test: a match with `usercmd_synth.survivor_skills` set to `false`.
- Shoots standing, runs with weapon lowered: every stance sent is now one of the captured ones (standing, running, aiming standing, shooting standing). `plant` in the brain holds the feet while there is a burst; between bursts it runs if it wants to approach or move away (`restlessMove`), and every few seconds it changes spot (`relocUntil`). Automated tests only; still to be seen in the game.
- Who has already fallen: the game does not tell the bots about deaths. A body that has not moved 3 cm or turned in 1.6 s while the bot was hitting it is taken as dead for 5 s or until it moves (`sighting.gone`). Automated tests only.
- A passcode room is for people only (design decision of the project owner, 28/12/2026): the room owner only starts with `IsAllReady` (`PMWaitHostStartAction.updateSyncDataList` 0x141955940), which requires `SyncData.bIsPrivateMatchReady` from every member who joined except the owner. The bots never said it, and the option to start disappeared. I went as far as making the bots send "ready" (`VillageGameSession.PrivateMatchReady`), but that was never seen in the game and was removed: the code that seated bots in a passcode room left `internal/lobby` entirely. Do not put it back. It is in the history, in "fix(lobby): bots mark themselves ready so that the room creator can start".
- Passcode room deadline: `abandonedTimeout`, in the `/v1/selector/destination` response, is read by `getRebeSessionAbandonTime` (0x141859a60) and only applies in the passcode room (`PMWaitHostStartAction`, `HumanEditorAction`, `PMMatchmakingAction`, `PrivateDeathGameModeComputer`). It counts with the person who created the room alone and also with the room ready to start; at the end, the game removes the person for "inactivity". We sent 120000 (2 minutes) and a room waiting for a friend closed; the game's function names speak of 300 seconds. It is now 15 minutes. Checked in the game: the room stayed waiting more than 5 minutes without closing.
- Awareness around: whoever aims at the bot without being its target (`lastAttacker`, seen at each step, with line of sight) shortens the choice lock to 0.3 s on Nightmare and 0.6 s on Hard and weighs `flankBonus` per level above Medium in the choice. Creatures do not count: they stay on the target until it dies. Automated tests only; still to be seen in the game.
- Aim meter (`aim_sim_test.go`): simulated target read every 100 ms, shot judged against the real position. With the new aim Nightmare hits about 92% against someone running at 16 m; with the old one, about 60%. In the game the bots' weapons killed only 4 times in 5 minutes, far below both numbers, so what was missing was not aim: the suspect is the shot in the walking-while-aiming stance, which the game did not animate. One match is needed to confirm.
- Hunk's invisibility: `SurvivorStealth.updateRemote` reads the slot's "active" bit (0x1 in slot 1, 0x10 in slot 2) in the command's skill bits and calls `endStealth` on the first frame without it. The bot released the bit together with the button (0.75 s). Now it keeps 0x1 for `hold + active`, and releases when shooting or using the blade. The person saw Hunk in a sliding T-pose; the link with this is a hypothesis, they still have to see it in the game.
- Shooting by difficulty (28/12, after the person won 599 to 237 on Nightmare and said the bots "take long to react, miss too much and don't shoot to kill"): `grip()` reduces the penalties for surprise and hard shots (Hard 0.6, Nightmare 0.3), `quick()` shortens the reaction (0.85 and 0.6), and the long-range burst cut was removed from Nightmare. The launcher's numbers did not change.
- Aim leading too much (28/12): in two of the person's matches on Nightmare the 5 bots together made 4 weapon kills in 5 minutes (score 891 to 132). `lead` was used as seconds of anticipation (0.29 on Nightmare, 0.08 on Easy), but the shot is a ray cast by the host at once. The real delay is the age of the position (read every 100 ms) plus some 30 ms. `leadTime` in `brain.go` anticipates only that, in the fraction `lead/0.29`. Deduction from the score and the code; the score of a new match still needs to be seen.
- Human skills (28/12, read from the game data by an investigation with a second check): the skill's slot is the position in the character's list (`SkillSetting.getActionSkillSetting` 0x140fdf590) and the animation type is `ActionSkillSetting.skillMotionType` (full body, torso or none). The host accepts what the remote sends without checking (`RemoteSurvivor.usercmdHandler` 0x140c9a1d0). The old, guessed table got the slot wrong in 8 of 11 characters and the type in 10 of 22 skills: in one match, 92 of 144 uses asked for a pair the character does not have. That this is the cause of the T-pose is deduction, not seen in the game. Slot 1: Kick, ETrap, HiddenBlade, HotDogger, ChargeFist, BackFlip, FlashGrenade, Turret, AttackStance, SonicJam, KillerBeeShot. No animation of their own (no order, only the bits): WingShooter, Stealth, AttackStance. Open: KillerBeeShot and other classes with their own `getRemoteBits` may need more bits; WingShooter and AttackStance may last only as long as the press.
- Creatures (same investigation): no control table (`BOWPlayerControlActionTable`) maps bit 0x8; the "heavy attack" asked for nothing and pinned the bot in place (105 uses in one match). Turned off. Not touched, for lack of proof in the game: Fat Molded's R1 is a toggle (the second press ends the boost with a blow), energy starts full and not at 60, and self-destruct was only accepted on 6 of 24 presses.
- Items (same investigation): the host gives the item to any body that touches the spot, bots included; in three matches the bots picked up 5, 6 and 9 items by walking over them, but no viral capsule. The capsule count lives only in the host (`PlayerCondition.HoldVirusCount`, maximum 2). Making the bot detour to the capsule requires reading the item spots in the game's memory (`ItemHost` singleton); estimated at 3 to 4 hours, not done.
- Health and deaths (same investigation): each player's health is in `PropertiesSyncSystem` (static pointer at image+0x7c79f18), encrypted (16-bit Feistel, 3 rounds); survivors have a plain copy at `SurvivorStatus`+0x240. None of this was read with the game open; not used yet.
- Installation (28/12): `installSelf` opened the installed program when the version was the same, so every RC6 test file opened with a double click ran the old installed one (the person's tests at 14:50 and 16:04 ran the 11:34 build). Now the file carries the build time (`update.Built`, written in the registry on install) and the newer one replaces the installed one.

## Visual built on the PC (29/12/2026)
- Reason: the `logo.pak.gz` that went in the exe carried 4 loading screens, 3 result screens and 4 text files from the game, modified. That went against the rule of not distributing game files. Now the exe carries only `brand.bin.gz` (the title logo already in BC7 and the logo with shadow in three sizes), and the visual is built on each person's PC, from their `re_chunk_000.pak`, as already happened with the Pass and the packs.
- `montar.js`, `textos.js` and `lib.js` became Go (`visualmake.go`, `visualtext.go`, `bc.go`). The compressors give the same result as `bc.js`, block by block (22,648 blocks checked). The four text files come out equal to those in the old package, except the update news one (`Msg_UpdateInfo_TU3`), which the old one carried with leftovers from previous builds; the text shown is the same.
- Finding: the `resultado-*.png` had been opened as if the texture header were 56 bytes, and it is 72 (RPD and Baker) and 184 (Village). So the background under the logo, on the result screens, came out shifted by a few pixels. The build on the PC reads the texture straight from the game and does not have that defect.
- The title logo is remade by `parts.js` with today's ffmpeg; 2,173 of the 32,768 blocks differ from the old package by a few color levels (another ffmpeg version).
- `visualVersion` went to 9: whoever already had the visual gets the new one the first time they open the game. The build takes about half a second.
- Game with files different from the known ones: the visual is left out, with a warning (`ErrNoLook`), and the Pass and the packs go in just the same.
- Old versions and the git history still have the files; removing them from there is a separate decision.

## 1.0.0: clock, lost messages and difficulties (29/12/2026)
- Stopped timer: in the match of 00:39 on 29/12, bots 4 and 5 lost about 15 messages in a row at the end of the countdown and never confirmed the stage. The bot confirmed to the game the highest-numbered message it had seen (`AckOnly`), even with a gap before it, and the game does not resend what has already been confirmed. Now the confirmation stops at the gap. In addition, when one bot knows of a stage, the others confirm 1.5 s later, and the socket holds 4 MB (Windows holds 64 KB, and the suspicion is that the burst at the end of the countdown did not fit). Covered by tests; the loss was not reproduced in the game.
- Clock: `GameModeCountDownAction.start` (0x14188c890) reads `DeathGameModeLevleSetting.GameTimeLimit` (300; its neighbors are TimeToStart 3 and TimeToEnterFinalState 60) and passes it to `GameModeTimeManager.setup`. Only the host counts; the others receive the remaining time (`RemainTime`). So changing that number in the host's game memory, before the countdown, changes everyone's clock. `internal/keeper/clock.go` does that, only if the game code at that point is, byte for byte, the known one. With 1 minute, the game's final stage (last minute) starts together with the match.
- The expected code was checked in the memory of the open game. Seen in the game on 29/12, in a test copy: 1 minute on Easy and 7 minutes on Medium, in the same session, ending at 60 and 420 seconds; and 2 minutes with two games (owner and friend, over the Radmin address) and 4 bots, with the same time on both screens, even with the friend's setting at 300. In the Passcode Match, with the room created by the server owner and one friend inside, too: 2 minutes on both screens. In one of the tests the host's game stopped midway, with the clock frozen on both screens: the PC's memory had run out (Windows event 2004, two 10 GB games and a 19 GB virtual machine). Anyone who sees a match freeze should look at that first.
- On an unknown version of the game the old way applies: the right duration, with the clock starting from 5 minutes, and only when the second seat of the match belongs to a bot (it is the one that sends the message). If the match runs on a friend's game, it lasts 5 minutes. To make that rare, whoever is on the server PC is always the host of the Standard Match.
- Difficulties: measured in simulation against a target running at 16 m, hits per second: Easy 0.1, Medium 0.9 down to 0.6, Hard 3.1 down to 2.3, Nightmare 5.8 unchanged.

## 1.0.0, last round of fixes (2026-12-29)
- Tutorial and Training area as maps: each one has its script (messages, missions, dummies) in a scene of its own, `Gameplay.scn`, which also holds the places where players appear, so the scene cannot be left out. What starts the script is `InGameAction.startState`, right before the round: two questions, one for each map. `internal/keeper/script.go` turns those two jumps while the game says it is in a match (`GameModeSelector`: 0 match, 1 tutorial, 2 training, 3 private match). It runs in every PC with the launcher open, not only where the server is.
- Bots during the countdown: the host takes their commands as soon as their bodies exist. They now wait for `RPCGameModeEndCountDown`.
- Creatures hitting the dead: a creature's health is encrypted by the game (`PropertiesSyncSystem`) and was left alone on purpose. Death is told by stillness, by not hitting back and by the announcement of a new body.
- The first version of that rule took a live creature that stood still for dead. An independent review found it, with a simulation. Lesson: test the living too, not only the dead.
- A fight simulation failed once after the change. Measured over 90 simulated minutes for each version, the wait between two attacks was the same as before; the test's victim, who never moved, used to hide it. Measure before calling a random failure bad luck.
- Size of the program: 18.5 MB to 12.2 MB with `-s -w`, fonts and recording packed with gzip, and no HTTP/2. No packer such as UPX: antivirus programs flag them.

## 1.0.0: bodies that moved while dying or turning (2026-12-29)
- Seen in the game: a bot with no health left kept walking for the 2 to 5 s until its creature came, and a newborn creature took commands in the middle of its first animation. The host accepts the commands of a remote player at any time; it is the person's own game that holds them back.
- When a person gets the creature back: at the end of motion 500 (bank 1000, layer 0 of `via.motion.Motion`: layers at +0x190, a node's motion at +0xa0). With the walk key held, the walk (motion 200) starts right there. Measured: Super Tyrant 0.96 s, Hunter 0.98, Jack 1.26 to 1.38, Fat Molded 1.20 to 1.46, Nemesis 1.48 to 1.55, Lycan 1.76. They are in `birthTime`.
- Some dying bodies still move, and should: motion 801 is a victim carried by a finishing move (Jack 650, Nemesis 611). The killer's animation moves it.
- What a creature is doing can be read: `PlayerBOWControllerThink` (type 0xcd18), the list at +0x60, the entry whose layer (+0x28) is the one at +0x120, its state (+0x10), the action (+0x10). 5000 on is dying. So the bots know at once that a creature is dead (0.1 to 0.2 s, before 1.3 s of guessing), and a live one that stands still is no longer taken for dead. The guess stays for when the action cannot be read.
- Action 2010 looked like "being born" in the code and is not: a newborn creature is in action 0. Measure in the game before trusting a reading of the code.

## 1.0.0: after the owner's own matches (2026-12-29)
- Capsules: the count left out the handed ones. In the owner's log, a bot with one found and one handed stood 0.5 m from a third for 5 s.
- Guns: `Equipment` is at `SurvivorStatus`+0x448; its four shortcuts are an int array at +0x110 (pistol, own gun, up, down; -1 = empty), the gun in hand at +0x90 and the one the commands ask for at +0xcc. `setWeaponSync` (0x140ab5570) only syncs the rounds when both are the same: with Claire's type sent for everybody they never were, except for her and Hunk.
- Special weapons seen on the police station: 0x53007300 and 0x53007201, about 57 s into the match. Good for one round each: after it the game empties the shortcut by itself. Seen in the game, with the game's window hidden: picked up, in hand in 0.3 s, fired. The half second the bot keeps it after the round was added later and was not seen in the game.
- Births: the seven places of the police station are used by everybody, but two of them are at the west end, where 18 of 37 bots were born in the owner's two matches. The host's game chooses; it was left alone, and the bots walk instead (`internal/brain/visit.go`). They have to agree on who goes: a first rule, in which each bot decided alone, sent nobody in 28 of the 31 lonely moments of the owner's matches, because bots next to each other all counted as busy. In 32 simulated matches with the person born 25 s in, somebody was in view within 40 s in all of them, usually in 10 to 18 s; with the program the owner had played, in 9 of 16.
- Bots with their real gun: one 3-minute match on Hard had 8 bot deaths, against 15 in the owner's with the old program (the person stood idle in the first). Not measured on Nightmare.
- An independent review of this round found a dozen faults that the tests had missed. The worst: a bot holding a launcher it could not fire at somebody standing next to it (up to 14 s of silence), and one press on the F8 row erasing the player's Custom difficulty. Each has a test now, checked to fail without its fix. A second review, of the fixes alone, found that from the second match of a server run on nobody would go to the lonely person: what the bots know in common is keyed by a clock that starts again with every match.
- A simulated target has to move or turn: one that never does is taken for dead, and the bot goes away (`deadStill`). A simulated body has to go down with the stairs, or it walks in place at the top of them.
- Limits on Easy and Medium (pauses, rolls) do not apply to a Custom difficulty: `own_level` in `usercmd_synth`.

## 1.0.0: after the owner's second round of matches (2026-12-29)
- Special weapons: in the owner's four matches the bots picked up nine and fired five, none in the match that was on Medium. A weapon is handed over by the same message as a capsule (`ItemHostMessage`), with the item 0x5300xxxx and the place (0 up, 1 down) instead of -1: `ItemReceiver.receive` passes it to `addHeavyWeaponToSlot`. Seen in the game: in the bag 0.2 s later. A Medium match with it had seven rounds fired. The host adds a note for the body's owner (`addPendingSyncHeavyWeapon`) and only `receiveItemFromHost`, that is, the next thing the body picks up, empties the list (`consumePendingSyncHeavyWeapons`), which puts the weapon back in its place: a handed one came back with the next herb, two times out of two. Nothing a client sends empties it, so the bot leaves that one alone (`share.track`). The host does not pass the message on either: the bot tells the friends' games itself (not seen with two games yet).
- Down: `SurvivorStatus.IsReaction` is `[[status+0x328]+0x18]+0x20` (the tags of the animation) and the bit at +0x350. 0x1000 in the matches seen. Staggers, throws, shocks and being on the floor all carry it; most bullet hits do not (some 17 in a match of 3 minutes, over five bots). Before, a bot went on at 1.6 m/s on average while down, up to 3.5 m; a person's body at 0.3 m/s. After: 0.02 to 0.43 m from where it was, in six cases of 1 to 4.5 s.
- The game can be played unseen: a fake `XINPUT1_3.dll` in the folder of a test copy, fed from outside, and the game on a desktop of its own. It asks for some 8 GB of memory: with less free, the PC runs short of it and other programs fail.
- Launcher: the status asked for every second takes some 60 ms and carries the settings as they were when it began. One that began before a save and arrived after it put the old choice back (`takeAsked`).

## 1.0.0: the owner's third round of matches (2026-12-29, night)
- Special weapons on the police station: 26 drawn and 33 rounds fired by the bots in two matches (some 8 minutes), five of them at the owner, who saw one at the most. Each was in hand for 2.1 s (median). Bots now walk with it in hand and hold it for 0.6 to 1.2 s before the first round. The game's own list of kills shows the launcher as the weapon.
- Tutorial and Training area: no special weapon ever turns up there, and bots were only handed one after that. A bot can hand things to a person by the same message, sent to `RemoteSlot_00` and so on: seen in the game, with two capsules on the screen and the weapon in the bag. The weapon given back with the next item (see above) then happens to the person too.
- A bot hands them over, so in a match of people alone nobody is born with anything.
- Tutorial map, a player as a creature: abilities worked, aim and attack did not. `TutorialManager.update` puts a lock on the player's own body every frame (+0xb8 dodge, b9 skill, ba aim, bb attack, bc ability), which only the script opens. In a match it now returns at once (`keeper/script.go`). `PlaygroundManager` has a like lock, but only its transformation dialog asks for it, and that is part of the script. Every other place in the game that asks for either manager belongs to the lessons (messages, item spawners, dummies): nothing else holds the player.
- Custom difficulty: files saved before the new numbers get the ones that were in effect (`fillTunes`): the creature went by the person's ability use.
- Two servers on one PC: the second one cannot have UDP 5070, and its game never leaves the matchmaking. Close the launcher before testing with another copy, or build the test with another port.
- Bots standing still: in a match on the police station a creature's blow threw a bot 11 m, to (-3.7, 5.2, -6.3), over the hall, where the grid has no floor. It stood there for 155 s, and another stood 35 s on the gallery because it was after it. `brain/stray.go` walks a stray body back (`Map.Main`, `Map.Back`) and leaves alone, for 10 s, a target that no path leads to.
- Bodies that leap: read from outside, the game shows a body up to 30 m away for one frame (it tries places against walls and puts it back). The bots gave that place back as their own whenever they only echo the body (down, dying, rooted in an execution), and the body went there: 25 of 71 reactions moved over 5 m, against 0 of 10 with the echo off. `internal/tracker/steady.go` believes a leap only when it stands.
- The same at the edges (2027-01-01): in the matches recorded for it a body held against a wall goes back and forth for up to 0.7 s, and 54 m in one execution even with the filter above, so two looks in a row could agree on the wrong place. Now three have to. A bot with no say over its body (down, dying, executing) also gives back only ground it can have got to, for as long as that lasts, and a creature stays with its victim until the execution ends (2.5 s at the most) instead of walking off at health 0, and backs off up to 1.2 m from a wall in front of it (`bots/footing.go`). Tested without the game only. Log: `holds still to finish`, `is not believed`. A player who executes a player is out of reach: no bot has a say in it.
- The limbo (2027-01-01): what the person playing saw was something else. When a creature gets hold of somebody and the person of this PC is one of the two, the game plays the execution with copies at a point set on the map for that creature (`JackManager.startAlternateSceneJack`). The tutorial has two points, both for the Hunter (1001); for the others the copies and the camera go to the default, (0, -10000, 0). Two bots never show it, which is why the tests missed it. `internal/keeper/scene.go` turns off the manager's own switch (`EnableAlternateJack`, +0xbc) while no scene is playing, and the execution plays where they stand. The manager comes with each map. Log: `[scene]`. Leaps of one frame still show in the local position (+0x30) of a held body against a wall; the world one (+0xb0) does not move, and nor does the screen.
- PlayStation controllers in the game (2027-01-01): the PC game only asks XInput (`XInputGetCapabilities` and `XInputGetState`, each through one jump, 0x4b351ed and 0x4b351e1); the engine's DualShock 4 and DualSense classes are empty on the PC. `internal/keeper/pad.go` puts a few lines after the game's code, in its memory only, that answer for the first controller with what `internal/gamepad` reads, good for one second at a time. No driver. A controller of Xbox in the first place wins. Seen in the hidden game with a made-up DualSense report by cable: menu, sticks, camera, pause, unplugged and plugged in again, 144 readings a second. Confirmed by the owner with a real DualSense by cable: the controller, rumble (the third jump, 0x4b351e7) and the panel with L3+R3. Not seen: Bluetooth, a DualShock 4. Buttons on the screen: `MessageManager.convertIconTagGamepad` adds `_PS4` to the name of a button only on a PlayStation or a Stadia, so we turn one byte around at 0x113a42e and give it the ending at 0x113a9d7. The table (IFNT b806cc0dc6886a2c, then `T_IconFont_UVS.uvs`) has those names, but the PC copy has no PlayStation picture, and the game shows nothing from a second picture even when one is there. So `internal/setup/padicons.go` puts ours under the Xbox one, in the same picture (top half untouched), in `re_chunk_000.pak.patch_002.pak`. It is a separate archive because launchers up to 1.0.2 take a file they do not know in patch_001 for another mod. Without that file the Xbox buttons stay (`setup.HasPadIcons`). Log: `[pad]`. The page "Controle PS (debug)" is temporary: see the top of `internal/launcher/debugpad_windows.go` for how to take it out.
- Keys and buttons in our own screens (2027-01-01): `setup.Buttons` reads the same picture from the player's game and adds our PlayStation drawings; `canvas.UseButtons` gives it to the launcher, the panel and the notices (nothing of it is in the exe; without the game `buttons_windows.go` draws them alike). In a text, a key is named between braces, as `{Enter}`, and `canvas.Marks` makes it one letter that is drawn as the icon; `{ok}` is whatever confirms on what the player holds. `RENASCIDO_CONTROLE=xbox|ps5` draws the test pictures with a controller.
- Crash minutes into a match (2027-01-01): the 256 MB for small objects again, this time filled by `CreatedEffectContainer.RequestCommand`, three a frame. The needle of a spark shot (0x7400) stays on the host after its light (an effect) is over, and `SparkShotSparkEffectPlayer.update` (0x15d9d60) keeps telling that effect where it is; nobody takes the notes any more. The game went down 103, 150 and 196 s after the shot. `internal/keeper/needle.go` has that function ask first whether the effect is over, in the game's memory only, so the gun stays in the game for people and bots. Log: `[needle]`. The use of that memory is at Reverse.exe+0x7c95c20: +0x258 used, +0x250 peak.
- Reliable messages that get lost (2027-01-01): nothing was ever sent again, and the game holds all that comes after the gap. One bot stood still and, as its word for the last step never arrived, the match did not end. `wire.AckOnly.Resend` sends it again after 1 s; `hurryResult` (`bots/hostbot.go`) has the others answer for it if the result takes over 3 s.

## Direct link, public list, chat and takeover (2026-12-31)
- Direct link (`internal/direct`): the two launchers find each other on the DHT (BEP 44 notes), learn their own addresses from public STUN servers and open the way from both sides at once. No server of ours and no cost, so no relay either: two connections that change the port for each destination may not link. The ways out are another host, or the home network and Radmin (`Advanced > Connection`). The invite copied by hand only replaces the DHT.
- It also asks the home router for a UDP port (UPnP, `internal/direct/openport.go`), renewed while the link is open, returned when it closes and with a 2-hour limit in case the program is killed. Without UPnP it goes on without the port.
- The short code makes both the place of the note and the key it is encrypted with. A public server's card (`internal/listing`) is readable by anyone and leads to the host's address: that is why every text on the subject says that a password or Accept decides who plays and does not hide the address. Do not promise more.
- Takeover (`internal/takeover`): some 10 s of silence, then the next in line opens the server. Only for members on the direct link. The match is lost and the code changes.
- Chat over the game (`internal/overlay`, `internal/hud`, `internal/typing`): a layered window drawn with the launcher's canvas (`internal/canvas`). The hook only looks for the key that opens the box, and holds it back from the game; the box then takes the focus and gives it back when it closes. Enter confirms in the menus of the game and does nothing in a match, so it only opens the box in a match (`overlay/keys.go`); the bodies stay in memory through the results, so the lobby has to agree (`panel.inMatch`). What is typed is never logged. Exclusive full screen shows no window on top.
- While the host does not answer, the launcher sends nothing: the message stays in the field, and the link numbers and the others' states are not shown as current.
- The pictures of the launcher in `docs/media` are drawn in memory by the tests of `internal/launcher` (`friendPictures`), with made-up people. Never use one with a real folder in it: it shows the name of the Windows account.
