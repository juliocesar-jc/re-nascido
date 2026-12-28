# Bots

In *You host* mode each bot is a fake account (`bot-1`..`bot-3`) that joins your match like a real player.
Your game simulates everything (damage, collision, the round); a bot only sends what a real client sends:
join messages, loading answers, ownership acceptances and an input stream.

## Lifecycle (internal/bots/hostbot.go)

1. **Join**: when the bot's DTLS connection carries the first real data from your game, the bot sends its
   generated join: a hello to each of the 113 static scene objects (`data/game/static_hello_ids.json`), then its
   own `PlayerJoin` with its name, account, slot and character loadout.
2. **Loading**: table-driven replies (`rpc_replies` in the script) answer each `ReadyProgress` phase and
   `DataCheck` with the bot's slot. Every ownership claim from the host is accepted.
3. **Spawn**: after the host confirms the bot's puppet and survivor body, the bot sends the survivor messages
   and `SurvivorReady`, then starts its input stream.
4. **Playing**: an 80 Hz tick reads the tracker's latest positions, asks the brain what to do, builds a
   5-command input window and sends it. Logs include `foe=<slot>` when a target is chosen; with no target a bot roams.
5. **Death, transformation and respawn**: every body creation record carries `Character/Player/<variant>` or
   `Character/BOW/<variant>`; the bots use that prefab as the authoritative form (survivor or creature and which
   character/bioweapon), never spawn-number parity. When the host claims a new body the stream switches to it, old
   target/aim/skill state is reset, a new survivor gets a full magazine, and the bot's grudges/mood stay with it — it
   is the same person in another body. Tracked body names refresh every 400 ms and a creation record updates the
   form immediately, even while the tracker still shows the previous name.

All bots share one process. Bot state is keyed by (your peer, bot peer).

## Guests (internal/bots/guest.go)

In a match with friends, the game of each guest also connects to every bot. The bots play in the host's game; to a
guest they only answer the handshake, "which slot are you" included (protocol.md). Without that answer the guest's
game leaves the match about 9 s later. What a guest sees of the bots comes from the host. This was checked with
simulated games, not yet with two real ones.

## Brain (internal/brain)

The brain always has a useful action: **approach** (target beyond `far`), **fight** (inside `near`..`far`,
strafing and holding a spot), **flank** (relocate to another spot in the band), **retreat** (target closer than
`near * 0.65`), **push** (no line of sight: walk to where the target was last seen), **reload** (fall back while
the magazine refills), **dodge** (roll or strafe), **search** (no target: walk reachable spots and look around)
and, for creatures, **chase**.

- **Targets** (`target.go`): every 1-2 s a bot scores everyone in the match, people and bots, survivor or creature.
  A transformed player is still the same opponent: transforming into a creature never gets respawn grace, and a
  target whose body changes form in the same slot is tracked and re-scored immediately. Creatures can hurt and be
  hurt by other creatures in RE:Verse, so creature bots do not ignore transformed players or other bioweapons; a
  body within ~4.2 m interrupts the choice lock and wins over distant targets. Survivor respawns keep a short 2 s
  safety window, creatures get none. Creature urgency fades over ~16 m; a grudge can tilt the choice between
  similar targets, but its bounded bonus never makes a bot run past someone right in front of it. Beyond
  `catchup` a survivor sprints with the gun down. Below, "you" is the chosen target.
- **Mood, grudges and rage** (`internal/bots/social.go`): a bot is one entity across survivor/creature forms and
  matches of a launcher session. Deaths are blamed on the most recent player aiming at the bot (or its last fight
  target) and accumulate a per-slot grudge that survives the victim transforming and the bot changing bodies. Rage
  grows with deaths, improves focus/aim and skill eagerness against that player, pushes movement/aggression and
  adds impulsive mistakes; it is bounded so closer visible threats still take priority. The mood changes every few
  seconds like an unpredictable person (calm, aggressive, vengeful, cautious, unpredictable, hot-headed,
  strategist), scaled by AI level; each mood adjusts target choice, distance, strafing/relocation, roll chance,
  aim/lead/spread, reaction time and skill cadence.
- **Navigation**: paths come from the map's walkability grid (`internal/nav`): A* over 0.5 m cells, straightened.
  When the game holds the bot back (its commanded position and the position your game resolved drift apart for
  0.4 s), the bot snaps to the real position, blocks that cell for 20 s and re-plans. Maps without a grid fall
  back to a bounded graph of places you have walked.
- **Picking spots**: reachable cells `near`..`far` m from the target with line of sight to it, scored so that each
  bot keeps its own side of the target (120° apart), stays `spacing` m away from other bots and their destinations,
  and doesn't cross the map. With `roam_chance` a survivor instead occasionally relocates 18-35 m away from a
  visible target for 12-25 s. With no target at all, both survivors and creatures visit reachable spots (or trail
  nodes) and look around instead of standing still.
- **Creatures**: a creature chases and intercepts its target (leading the target's velocity) at `creature_speed`
  and stops at `creature_follow` m to strike. Each bioweapon variant has its own skill ranges (`internal/bots/creatures.go`):
  Nemesis fires its rocket/lock-on skills at range, Hunter uses its ranged acid, gap closers such as Tyrant/Jack/Lycan
  dash from mid range, and Fat Molded stays close. Ranged skills send `LookAt` with an aim ray, have separate
  special/ultimate/heavy cooldowns and stop the chase at skill range while a ranged skill is ready. Hard/Nightmare
  also use `HEAVY_ATTACK` (`0x8`) against close targets; Easy/Medium do not. Normal attacks obey
  `creature_attack_pause`; specials/ultimates are never gated to the 1.9 m melee reach anymore.
- **Shooting**: only with line of sight on the grid, within `shoot_range`, after a `reaction` delay and outside
  a 2 s grace period after the target respawns (never after a creature transformation). With `move_shoot` (default) a bot keeps walking its path while the gun
  is up, at `aim_speed` instead of `speed`; without `move_shoot` it stands still to shoot and does not strafe in
  the band. One aim offset per burst (`miss_chance` of them clear misses 1.2-2.2 m beside the
  target, otherwise within `spread`), eased toward at `aim_track` and led `lead` s ahead of where the target is
  moving. The aim stays on the target between bursts; after losing sight a bot stays alert for `memory` s, so
  peeking back out draws fire at once. Bursts of `burst` shots at `fire_rate`, then `burst_pause`.
- **Reload**: handled in hostbot exactly like a real client (see protocol.md); the brain stops firing while
  reloading, seeks a reachable spot that breaks line of sight to the target (`Map.Spots` + `Map.LOS`) and holds
  cover while the magazine refills; without a grid or cover it backs away to a safe direction. When the magazine
  drops to `reload_threshold` or less with nobody to shoot, the target out of sight or out of range, it starts the
  reload during that lull instead of waiting to empty the gun in the open.
- **Dodging**: when a human aims at a bot (facing within `aim_cone_deg`; the cone narrows with distance, from full
  at 15 m to 3° at 40 m), it rolls (`roll_chance`) or strafes sideways onto walkable floor, at most every
  `dodge_cooldown` s. A failed side-step does not consume the cooldown. In a fight, bots also strafe sideways in
  the band.
- **Skills** (`internal/bots/skills.go`): each character variant maps two active skills with their motion type
  (full/upper body, melee/device/toggle range and hold); the bot can start skills in approach, fight, retreat or
  push whenever a target is in range, never while reloading/rolling. The command sets both the matching `Precede`
  order (`0x1000..0x8000`) and non-zero `St8c` skillBits (Active|Trigger edge, then Active, released with a
  PrecedeID bump; full-body skills drop `FOCUS_HOLD` and aim ray). Cadence scales from ~30-60 s on Easy to
  ~1.3-3 s on Nightmare and shortens with rage/SkillLove; `skill_chance` multiplies it and is configurable.
  Creature specials/ultimates use per-variant ranges, `LookAt` aim for ranged attacks, separate cooldowns, and
  are used on both approach and melee; `creature_heavy_bits` enables heavy attacks on Hard/Nightmare.
- **Height**: from the position your game resolved, otherwise from the grid's floor.

## Characters
`PlayerJoin` carries the character (`StartUpType`) and character-specific costume/weapon fields. The bots only
use loadouts seen in a real PlayerJoin. Your game sends yours to every bot, so each character you play as host
is learned into `data/game/loadouts.json` (the panel's events show `learned loadout for ...`). Bots are given
different learned characters; the panel can pin one per bot (`bot_characters` in the script).

## Configuration reference

`config/bot_script.json` is written by the panel from a template. Keys under `usercmd_synth`:

| Key | Default | Meaning |
|---|---|---|
| `mode` | roam | brain mode |
| `hz` | 80 | input rate |
| `shoot` | true | bots shoot |
| `move_shoot` | true | shoot while walking a path (off: stand still to shoot) |
| `aim_speed` | 1.8 | walk speed with the gun up, m/s |
| `hold_walk_bits` | 320 (0x0140) | `petientBits` sent while walking with the gun up (protocol.md); 272 (0x0110) is the standing-aim value |
| `creature` | true | control the creature body after death |
| `creature_attack_bits` | 4 | creature normal attack input (4 = normal attack, 0 = never attack) |
| `creature_skill_bits` | 16 (0x0010) | creature special skill input bit |
| `creature_ultimate_bits` | 32 (0x0020) | creature ultimate input bit |
| `creature_heavy_bits` | 8 (0x0008) | creature heavy attack bit (used on Hard/Nightmare) |
| `ai_level` | 2 | 0 Easy, 1 Medium, 2 Hard, 3 Nightmare; scales advanced tactics, mood intensity, skill cadence and creature abilities |
| `creature_attack_range` | 1.9 | m: press the attack when this close to the target |
| `creature_speed` | 4.2 | m/s of the creature's walk loop (its start phase covers 1.4 m/s) |
| `creature_follow` | 1.3 | m: distance at which the creature stops and strikes |
| `creature_attack_pause` | [0.8, 1.5] | s between normal attacks |
| `survivor_skills` | true | survivor bots try their character skills in combat |
| `skill_chance` | 0.95 | scaling factor for using special attacks and skills (multiplies the cooldown gap) |
| `reload_threshold` | 12 | start a reload during a lull when the magazine is this low (0 = off) |
| `fire_rate` | 8 | shots per second within a burst |
| `burst` | [5, 10] | shots per burst (min, max) |
| `burst_pause` | [0.4, 1.0] | seconds between bursts |
| `miss_chance` | 0.05 | fraction of bursts aimed as clear misses |
| `spread` | 0.25 | m, aim offset of other bursts |
| `shoot_range` | 28 | m |
| `reaction` | [0.3, 0.7] | s before opening fire after seeing you |
| `memory` | 3 | s a bot stays alert after losing sight of a target: if it reappears within this it fires without a new reaction delay |
| `lead` | 0.22 | s of the target's movement the bot aims ahead of it |
| `aim_track` | 24 | how fast the aim follows its target, 1/s (higher snaps faster) |
| `speed` | 3.9 | run speed, m/s |
| `near`, `far` | 7, 14 | preferred distance from you, m |
| `catchup` | 24 | m; further than this a survivor sprints toward the target with the gun down and does not shoot |
| `warp` | 150 | m; further than this the bot is placed near you |
| `spacing` | 9 | m between bots |
| `roam_chance` | 0.3 | chance a relocation is a wander away from you |
| `roll_chance` | 0.7 | roll instead of strafe when dodging |
| `dodge_cooldown` | 1.8 | s |
| `aim_cone_deg` | 12 | your facing within this of a bot counts as aiming at it |
| `turn_rate` | 7 | rad/s body turn speed |

Other script keys: `organic_join` (generated join), `rpc_replies` / `survivor_ready` (templated replies;
`{slot}`, `{puppet}`, `{A}`, `{B}` are filled per bot), `index_replies`, `accept_ownership`, `ack_only_data`,
`player_join_account`, `bot_characters`, `joiner_replay` (fallback recorded join).

## Bot hosts mode
`config/templates/bot-hosts.json` replays a recorded host session (`data/recordings/host_timer7_f2722fd2.log`) with
event gates: recorded host packets after `PlayerReady`, `SurvivorReady` and each `RPCGameModeSysn` are held
until your game sends the same message. You get a full match with timer, but the hosting bot is a recording.

## Status lines
Every 2 s per bot in `logs/server_stdout.log`:
```
[hostbot] bot 2 cmd=(x,y,z) host=(x,y,z) d_xz=0.32 dy=0.00 state=fight ammo=34 shots=16 reload=n los=y foe=0
```
`cmd` is where the bot wants to be, `host` where your game has it. A large `d_xz` means it is blocked.
