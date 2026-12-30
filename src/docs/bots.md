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
   form immediately. Until the tracker shows the new body (2 s at most) nobody goes for that slot: what is there is the old one.

All bots share one process. Bot state is keyed by (your peer, bot peer).

## Guests (internal/bots/guest.go)

In a match with friends, the game of each guest also connects to every bot. The bots play in the host's game; to a
guest they answer the handshake, "which slot are you" included (protocol.md): without that answer the guest's game
leaves the match about 9 s later. What a guest sees of the bots comes from the host.

A guest's game also asks every member of the match, bots included, for each network object before it takes its own
body. The host passes those requests on to the bots, and each bot answers every one of them through the host
(`answerPeerRequests`; "Requests among members" in protocol.md). Without the answers the guest stops at 96% of the
loading and the host drops it a minute later: this was the freeze of every match that had bots and a friend.

Checked on 28/12/2026 with two games open on one PC, one as the host and one coming in by the VPN address, in a
public match the lobby filled with four bots: both games loaded, the bots fought each other and the host (ten bot
deaths in the first 80 s), and the match ran its five minutes and ended by itself. Not yet checked between two PCs.

Bots play public matches only. A room with a password is for people alone, whatever the options: its owner can start
only once every other member has marked "ready", and the lobby never seats a bot there (`internal/lobby/seats.go`).

When studying a match, do not log every relayed packet on the signaling goroutine: it delays the bots' input enough
for their shots to stop counting, which looks like a bug of the match.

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
  target) and accumulate a per-slot grudge that survives the victim transforming and the bot changing bodies.
  Fat Molded Self Destruct deaths are treated as self-inflicted and do not blame a bystander. Rage grows with deaths,
  improves focus/aim and skill eagerness against that player, pushes movement/aggression and adds impulsive
  mistakes; it is bounded so closer visible threats still take priority. The mood changes every few seconds like
  an unpredictable person (calm, aggressive, vengeful, cautious, unpredictable, hot-headed, strategist), scaled by
  AI level; each mood adjusts target choice, fight distance (aggressive/hot moods close in, patient/cautious ones
  hold distance), strafing/relocation, roll chance, burst length/pauses, aim/lead/spread, reaction time and skill
  cadence. Nightmare bots also coordinate pressure more and vary flank angles instead of repeating one clock
  position.
- **Who gets hunted**: a creature stays on its victim until the victim dies. It lets go only after the victim has
  been out of sight for 6 s, or to turn on someone else who hits it from arm's length while the victim is out of
  reach. Between a person and a bot that are otherwise alike, the person is chosen (a 5 m head start); a bot that
  is clearly closer still wins. At most two bots go after the same target: a third looks elsewhere unless that
  target is within 4.2 m of it.
- **Against a creature**: a survivor walks backwards and to one side with the gun up (`kite`) while a creature
  is within 10 m, and rolls out of its reach when it gets within 3 m (the lower tiers miss that moment more
  often). It never walks up to a creature for a close-range move.
- **Navigation**: paths come from the map's walkability grid (`internal/nav`): A* over 0.5 m cells, straightened.
  When the game holds the bot back (its commanded position and the position your game resolved drift apart for
  0.4 s), the bot snaps to the real position, blocks that cell for 20 s and re-plans. Maps without a grid fall
  back to a bounded graph of places you have walked.
- **Picking spots**: reachable cells `near`..`far` m from the target with line of sight to it, scored so that each
  bot keeps its own side of the target (120° apart), stays `spacing` m away from other bots and their destinations,
  and doesn't cross the map. With `roam_chance` a survivor instead occasionally relocates 18-35 m away from a
  visible target for 12-25 s. With no target at all, both survivors and creatures visit reachable spots (or trail
  nodes) and look around instead of standing still.
- **Creatures** (`internal/bots/creatures.go`): controls follow the real game: R2 = normal attack, **R1 = Active
  Skill 2 (`SPECIAL_SKILL` 0x10)** and **L1 = Active Skill 1 (`ULTIMATE_SKILL` 0x20)**. Each BOW has its own
  honest walk speed, ability ranges and use rules:
  - Fat Molded: R1 Enrage (self-buff, can start while approaching, no movement root), second R1 while enraged leaps
    at 2.0-4.6 m; L1 Self Destruct is a point-blank suicide blast (2.2 m), only used on Hard/Nightmare after
    fighting enraged for a moment, never at range.
  - Hunter Gamma: R1 Acid Spray (medium-range projectile at 8 m with `LookAt`/aim ray); L1 Devour only in melee
    reach (2.2 m).
  - Jack Baker: R1 Chainsaw Whirlwind (forward spin at 4.5 m); L1 Welcome to the Family punch in melee (2.1 m).
  - Super Tyrant: R1 Leaping Strike (5.5 m leap) and L1 Dashing Strike (7 m dash) are gap closers used from their
    real ranges, then melee/heavy attacks take over.
  - Nemesis: R1 Rocket Launcher (hold ~0.85 s with `LookAt` aim, release to fire; long range 28 m); L1 Pursuing
    Tentacles at medium range (8 m) with `LookAt` aim.
  - Lycan/default: conservative close pounce/frenzy at 2.8-4.2 m; unknown bioweapons never swing beyond melee.
  No action starts without its real range, line of sight/close proximity and facing (ranged skills use the aim ray
  instead of body facing). A held normal/heavy/dash/leap/projectile action turns the brain `Rooted`/stops chasing
  and is cancelled if the target dies, switches, goes up another floor, hides behind cover or leaves the action's
  range. A `0.12 s` recovery plus walk-start/stop hysteresis with a 0.35 m deadband around `creature_follow` stops
  the walk cycle from flipping every tick (the old "shaking in place" look). Ranged/gap skills stop the chase at
  their real range while ready and affordable, and only with the victim in sight on the same floor; buffs and
  Self Destruct do not. A creature that has stood at skill range for 0.6 s without the skill coming out
  (the choice was not taken, or the victim is in the gap between the skill's shortest reach and the normal
  attack's) goes in for the melee for the next 3 s instead of waiting there.
- **Difficulty is how well a bot copes, not different rules**: the surprise and hard-shot penalties are scaled by `grip()` (1 on Easy and Medium, 0.6 on Hard, 0.3 on Nightmare), the reaction time by `quick()` (1, 1, 0.85, 0.6), and the long-range burst cut is 0.55 then 0.5 on Easy and Medium, 0.8 then 0.75 on Hard, none then 0.8 on Nightmare, whose pause between bursts is also 0.7 of the configured one.
- **Stealth stays on while the bot says so**: the host ends a remote Stealth on the first command without the slot's active bit, so the bot keeps Stealth's own Active bit (slot 2 for Hunk: 0x10; 0x1 is the blade's) set for the skill's hold plus active time and drops it when it fires or uses the blade.
- **Creature skills cost what they cost a person**: a skill energy bar of 100 that refills per second (Fat Molded
  5, Nemesis 8, the others 10), a cost per skill (Fat Molded Enrage 60; Hunter acid 25, devour 40; Nemesis rocket
  50, tentacle 40; Jack, Super Tyrant and Lycan 50 each, the dearest value found, because their tables could not
  be told apart) and the game's own short recharge after each use. The numbers were read from the game's
  parameter files. A new creature starts at 60, because the game's starting value is not known. On top of that a
  bot takes a moment to notice a skill is usable again: 0.1-0.35 s on Nightmare, 2.2-4.5 s on Easy.
- **Combos**: in reach, normal attacks come in strings. Easy: 2-3 swings, then the full `creature_attack_pause`.
  Medium: 3-4, then 65% of it. Hard: 4-6, then a third of it.
  Nightmare: no rest at all for as long as the victim is in reach, with skills thrown in the moment the energy pays
  for them. There is no heavy blow: no creature's control table maps `0x8`, so `creature_heavy_bits` is off (0, and
  8 counts as 0).
- **Shooting**: only with line of sight on the grid, within `shoot_range`, after a `reaction` delay and outside
  a 2 s grace period after the target respawns (never after a creature transformation). With `move_shoot` (default) a bot keeps walking its path while the gun
  is up, at `aim_speed` instead of `speed`; without `move_shoot` it stands still to shoot and does not strafe in
  the band. One aim offset per burst (`miss_chance` of them clear misses 1.2-2.2 m beside the
  target, otherwise within `spread`), eased toward at `aim_track` and led `lead` s ahead of where the target is
  moving. The aim stays on the target between bursts; after losing sight a bot stays alert for `memory` s, so
  peeking back out draws fire at once. Bursts of `burst` shots at `fire_rate`, then `burst_pause`; trigger
  discipline shortens bursts at long range or against fast movers, caps the burst when the magazine is low so a
  spray does not empty the gun, and varies burst length/pause with mood/impulse for human unpredictability.
- **Human error**: the `reaction` delay is scaled by `surprise` (0.85 for a target in front, up to 1.6 from behind,
  up to +25% far away, 0.7 for somebody who has just hit the bot), and spread and miss chance are scaled by
  `aimStrain` (distance beyond `far`, a target running across the line of fire, the first burst after finding
  someone; steadier from the fourth burst on the same target). Both apply at every difficulty.
- **Reload**: handled in hostbot exactly like a real client (see protocol.md); the brain stops firing while
  reloading, seeks a reachable spot that breaks line of sight to the target (`Map.Spots` + `Map.LOS`) and holds
  cover while the magazine refills; without a grid or cover it backs away to a safe direction. When the magazine
  drops to `reload_threshold` or less with nobody to shoot, the target out of sight or out of range, it starts the
  reload during that lull instead of waiting to empty the gun in the open. It also reloads **between bursts**
  (when `precede ATTACK` is not held) if the target is not right in its face; close range keeps fighting until the
  magazine is nearly dry (`reload_threshold/3`), then reloads at the burst pause.
- **Dodging**: when a human/bot aims at a bot within 24 m (facing within `aim_cone_deg`; the cone narrows with
  distance, from full at 15 m to 3° at 40 m), it rolls (`roll_chance`) or strafes sideways onto walkable floor, at
  most every `dodge_cooldown` s (scaled slightly by caution/cunning). A failed side-step does not consume the
  cooldown. Rolls are locked while a skill is active and cannot start while a roll animation is still moving, so a
  dodge never cuts a skill/reload short or fights the animation. In a fight, bots also strafe sideways in the band.
- **Skills** (`internal/bots/skills.go`): each character variant maps two active skills with the slot and the
  motion type the game's data gives them (slot = place in the character's skill list; FULL_BODY, UPPER_BODY or NONE:
  a skill with no motion of its own sends its slot bits and no Precede order), plus range and hold; the bot can start skills in approach, fight, retreat or
  push whenever a target is in range and visible, never while reloading/rolling/in mid-roll. Self-buffs/defensive
  skills (range 0) work off line-of-sight; offensive/melee skills require aim/line-of-sight. The command sets both
  the matching `Precede` order (`0x1000..0x8000`) and non-zero `St8c` skillBits (Active|Trigger edge, then Active,
  released with a PrecedeID bump; full-body skills drop `FOCUS_HOLD` and aim ray). Full-body skills root the brain
  movement and lock dodges until they finish; after a skill ends the bot sends one clean released frame
  (PrecedeID bump + `0.16 s` grace) before chaining another, avoiding conflicting animation orders. A bot with a ready close skill (`Kick`,
  `HiddenBlade`, `HotDogger`, `ChargeFist`, `Charge`, etc.) presses into its range, firing as it goes
  (`WantClose`/pressure), on every difficulty, and picks it over a self-buff at close range.
- **Skill effects**: a skill's Ctl bit (`ctl` in `skills.go`) goes up a moment into the press; the host waits for it to
  release the effect (grenade, heal, mine, drone). Lasting effects (`keep`: Tough, NVD, SmellSearch, WingShooter,
  AttackStance, Stealth) keep their Active bit for as long as they last. Ada's HookShot is `off`: on a bot's body it slides
  and jumps without an animation. Hunk's Stealth and HiddenBlade are `off` for the same reason, so he uses no skill. `skillMoment.fits` decides whether it is the time for a skill.
- **Errands** (`errand.go`): out of a fight a survivor walks onto a herb (health under 80%), a virus capsule (fewer than
  two) or an ammo box (reserve at 100 or less, `infinite_ammo` off). The tracker reads the item spots and the survivors'
  health from the host's game; when it cannot, errands are off and ammo does not run out.
- **Being hit** (`Brain.Hit`): a drop in its own health makes a survivor look for the nearest one facing it in plain
  view and turn to them, after 0.15 s (Nightmare) to 0.9 s (Easy).
- **Corners** (`Brain.unpin`): a survivor whose body stays put for 0.5 s while asked to move steps aside, on
  alternating sides, and plans again.
- **Capsules** (`capsules.go`): the host picks the creature by the capsules held at death and spawns few of them, so a
  bot may send itself the host's own pickup message (`bot_capsules` in `usercmd_synth`, on by default).
- **Special weapons** (`weapons.go`): launchers are items 0x5300xxxx, the low half being the weapon type. The host hands one to
  whoever walks onto it, for one round, in the shortcuts "up" or "down" (`Gear.Slots`, read from the host's game). The bot asks
  for it with CHANGE_WEAPON and, from then on, its type and place in `weaponSync`; the game puts it in hand in some 0.3 s. It is put away when somebody gets too
  near for it, and nothing else that needs the hands (a reload, an ability) starts until the bot has its own gun back.
  Bots are also handed some (`armory.go`): one or two when a person picks one up, and now and then one in a life, once they
  have begun to turn up in the match. With nobody in sight the bot walks with the weapon in hand, and holds it for a moment
  before it fires (`settleGun`).
- **Born with something** (`births.go`): on the Tutorial (4) and the Training area (5) the game puts no special weapon. A bot hands each new
  body of a person 0 to 2 capsules and, in one life out of three, a special weapon; the bots get theirs at birth there.
- **Custom difficulty** (`own_level`): `brain.Tuned` holds the settings that ours have no number for, those of the creature among them
  (`bow_*`). They are only read with `own_level` on; ours keep to their tables.
- **Down**: while the game has a survivor staggered, thrown or on the floor (`SlotPos.Down`), its bot sends the body's own place
  and nothing else.
- **A person alone** (`brain/visit.go`): with nobody within 24 m of a person for half a second, the nearest one or two bots with no
  fight in view go all the way to them; if every bot has a fight, the nearest one goes after 6 s, unless it is under fire.
- **Waking up** (`wakeUp` in `hostbot.go`): a creature body that has not moved since the transformation has its walk
  started over every second; one that stops for 2 s out of reach (6 s in reach) drops its attack and walks straight on.
- **Skill cooldowns are the game's own** (`cooldown` in `skills.go`, read from the game's parameter files: 5 to
  15 s, with a new body arriving half charged). A skill is never pressed again before the game has recharged it.
  The difficulty only changes how long the bot takes to notice it is back: at once on Nightmare (x1.0-1.08 of the
  cooldown), x1.05-1.35 on Hard, x1.3-2.0 on Medium, x1.8-3.2 on Easy, shorter with rage/SkillLove;
  `skill_chance` scales that extra wait. The two skills of a character can follow each other after a short pause
  (0.25-0.7 s on Nightmare, 2.5-5 s on Easy).
- **Hunk's ambush** (not in use while his skills are `off`): after Stealth (within 20 m of a survivor) the bot holds its fire and walks up for
  `HiddenBlade` (`stalk`), as long as the blade will be charged by the time it arrives. Hard and Nightmare go
  round to the target's back; Easy and Medium walk straight in. Full-body skill start suppresses this tick's movement too; upper-body skills keep aiming/moving.
  Survivor command conflicts are also removed at the firing stance: `HOLD_WHEEL|FOCUS_HOLD` is kept for the whole
  burst (not toggled only on shot frames), so high Nightmare fire rates no longer make the gun/body stutter.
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
| `move_shoot` | true | move between bursts: run to another spot, sidestep (off: hold the spot). A bot never moves with the gun up |
| `aim_speed` | 1.8 | unused since bots stopped walking with the gun up (kept for old scripts) |
| `hold_walk_bits` | 320 (0x0140) | `petientBits` sent while walking with the gun up and the trigger released (protocol.md); with the trigger down the stance is the captured firing one; 272 (0x0110) is the standing-aim value |
| `creature` | true | control the creature body after death |
| `creature_attack_bits` | 4 | creature normal attack input (4 = normal attack, 0 = never attack) |
| `creature_skill_bits` | 16 (0x0010) | creature special skill input bit |
| `creature_ultimate_bits` | 32 (0x0020) | creature ultimate input bit |
| `creature_heavy_bits` | 8 (0x0008) | creature heavy attack bit (used on Hard/Nightmare) |
| `ai_level` | 2 | 0 Easy, 1 Medium, 2 Hard, 3 Nightmare; scales tactics (pressure/flank/close-skill push), mood intensity, skill cadence, ability use and trigger discipline rather than just raw aim |
| `creature_attack_range` | 1.9 | m: press the attack when this close to the target |
| `creature_speed` | per BOW profile | override walk-loop speed, m/s (profile speeds: Fat Molded 3.10, Hunter 4.25, Jack 3.80, Super Tyrant 4.15, Nemesis 3.45, Lycan 4.35, default 3.90; start phase 1.4 m/s) |
| `creature_follow` | 1.3 | m: distance at which the creature stops and strikes |
| `creature_attack_pause` | [0.8, 1.5] | s of rest after a string of normal attacks (all of it on Easy, 65% on Medium, a third on Hard, none on Nightmare) |
| `infinite_ammo` | false | off: 50 rounds plus a reserve of 150 per life, refilled at ammo boxes |
| `survivor_skills` | true | survivor bots try their character skills in combat |
| `skill_chance` | 0.95 | scaling factor for using special attacks and skills (below 1, the bot waits longer past the real cooldown) |
| `reload_threshold` | 12 | lull reload threshold; also enables tactical reload between bursts at low ammo and caps low-magazine bursts (0 = off) |
| `fire_rate` | 8 | shots per second within a burst |
| `burst` | [5, 10] | shots per burst (min, max) |
| `burst_pause` | [0.4, 1.0] | seconds between bursts |
| `miss_chance` | 0.05 | fraction of bursts aimed as clear misses |
| `spread` | 0.25 | m, aim offset of other bursts |
| `shoot_range` | 28 | m |
| `reaction` | [0.3, 0.7] | s before opening fire after seeing you |
| `memory` | 3 | s a bot stays alert after losing sight of a target: if it reappears within this it fires without a new reaction delay |
| `lead` | 0.22 | how much of the delay the bot makes up for when aiming at a moving target: 0.29 is all of it, 0 none (the delay itself, about 0.03 to 0.18 s, is measured, see `leadTime`) |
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

## Before the round and after a death
- **Countdown**: the host takes a bot's commands as soon as its body exists, seconds before the player can move. Until the
  bot is told that the countdown is over (`roundSteps`), it stands still with no target, no skill and no errand
  (`botState.held`). If nobody ever tells it, it starts after 90 s.
- **The dead**: a survivor's health can be read, so it is dropped at zero. A creature's cannot (the game keeps it
  encrypted, and we leave it so): a creature that lies still for 1.3 s under attack is taken for dead and left alone for
  6 s, unless it moves, hits back or comes back in another body. If the same body is still there after that, it was only
  standing still, and is not taken for dead again. Nobody whose health can be read and is above zero ever is.
- **Coming back**: from the moment the host announces a new body until the tracker sees it, what is at that place is the
  old one, and nobody goes for it (2 s at most).

## Status lines
Every 2 s per bot in `logs/server_stdout.log`:
```
[hostbot] bot 2 cmd=(x,y,z) host=(x,y,z) d_xz=0.32 dy=0.00 state=fight ammo=34 shots=16 reload=n los=y foe=0
```
`cmd` is where the bot wants to be, `host` where your game has it. A large `d_xz` means it is blocked.
