# Changelog

## [2.0.0](https://github.com/juliocesar-jc/re-nascido/compare/v1.0.2...v2.0.0) (2027-01-01)


### ⚠ BREAKING CHANGES

* **direct:** play with friends over the internet without a VPN
* **direct:** everybody who plays together needs 2.0.0, and the in-game panel now opens with L3 + R3 on the controller instead of View + Menu.

### Added

* **direct:** ask the home router for a port by UPnP, and give it back when the link closes ([60b1a4d](https://github.com/juliocesar-jc/re-nascido/commit/60b1a4d09b26208585895d525fb6d6b1ced520cd))
* **direct:** join by a short code, like ABCDE-FGHJK, or by an invite copied by hand when the code is not found ([60b1a4d](https://github.com/juliocesar-jc/re-nascido/commit/60b1a4d09b26208585895d525fb6d6b1ced520cd))
* **direct:** play with friends over the internet without a VPN ([60b1a4d](https://github.com/juliocesar-jc/re-nascido/commit/60b1a4d09b26208585895d525fb6d6b1ced520cd))
* **direct:** switch to the fastest way while playing, and link again by itself after a change of network ([60b1a4d](https://github.com/juliocesar-jc/re-nascido/commit/60b1a4d09b26208585895d525fb6d6b1ced520cd))
* **gamepad:** PlayStation controllers work in the game, with rumble and their own buttons on the screen ([ed8d129](https://github.com/juliocesar-jc/re-nascido/commit/ed8d129853b49f01af1f2932c127685912a9a6f6))
* **hub:** choose a helper, who accepts, mutes, disconnects, locks the server and calls everybody while the host plays ([8e41941](https://github.com/juliocesar-jc/re-nascido/commit/8e41941d44b90687c84b7a993a6a65bb90167d50))
* **hub:** let people in freely, with a password or one by one, and keep seats for friends ([8e41941](https://github.com/juliocesar-jc/re-nascido/commit/8e41941d44b90687c84b7a993a6a65bb90167d50))
* **hub:** manage the server and the people in it ([8e41941](https://github.com/juliocesar-jc/re-nascido/commit/8e41941d44b90687c84b7a993a6a65bb90167d50))
* **hub:** mute, disconnect or ban somebody, for a while or for good, with a reason the person reads ([8e41941](https://github.com/juliocesar-jc/re-nascido/commit/8e41941d44b90687c84b7a993a6a65bb90167d50))
* **hub:** ready button, call to the match, votes, a welcome message and a queue for when the server is full ([8e41941](https://github.com/juliocesar-jc/re-nascido/commit/8e41941d44b90687c84b7a993a6a65bb90167d50))
* **hub:** text chat for the whole server, with a limit against spam ([8e41941](https://github.com/juliocesar-jc/re-nascido/commit/8e41941d44b90687c84b7a993a6a65bb90167d50))
* **hud:** notices, achievements, votes and chat over the game in the look of the launcher ([102ee19](https://github.com/juliocesar-jc/re-nascido/commit/102ee19e6bfd173813e07735e02622c853ecd707))
* **hud:** write in the chat over the game with Enter or F7, without the keys reaching the game ([102ee19](https://github.com/juliocesar-jc/re-nascido/commit/102ee19e6bfd173813e07735e02622c853ecd707))
* **launcher:** chat of the server at the side of every page, and ping, variation and loss in numbers ([3a8fa92](https://github.com/juliocesar-jc/re-nascido/commit/3a8fa92dbfacbe865b73071c0fcab7e80c7a0f1a))
* **launcher:** choose the region of the server by the country set in Windows, without asking the internet ([3a8fa92](https://github.com/juliocesar-jc/re-nascido/commit/3a8fa92dbfacbe865b73071c0fcab7e80c7a0f1a))
* **launcher:** hide the code and the passwords until asked to show them, for who streams ([3a8fa92](https://github.com/juliocesar-jc/re-nascido/commit/3a8fa92dbfacbe865b73071c0fcab7e80c7a0f1a))
* **launcher:** new pages for servers, hosting, friends and profile ([3a8fa92](https://github.com/juliocesar-jc/re-nascido/commit/3a8fa92dbfacbe865b73071c0fcab7e80c7a0f1a))
* **launcher:** profile with name, colour in the chat and favourite character, and notices when a friend opens a server ([3a8fa92](https://github.com/juliocesar-jc/re-nascido/commit/3a8fa92dbfacbe865b73071c0fcab7e80c7a0f1a))
* **launcher:** refresh the list of servers with F5, Menu or Options, and copy the room's password with the controller ([3a8fa92](https://github.com/juliocesar-jc/re-nascido/commit/3a8fa92dbfacbe865b73071c0fcab7e80c7a0f1a))
* **launcher:** the game's own drawings of keys and buttons everywhere, for keyboard, Xbox and PlayStation ([3a8fa92](https://github.com/juliocesar-jc/re-nascido/commit/3a8fa92dbfacbe865b73071c0fcab7e80c7a0f1a))
* **listing:** public list of servers, without a server of ours ([d873470](https://github.com/juliocesar-jc/re-nascido/commit/d87347015fb54bd9be7dfae93b6606f2b0479e57))
* **overlay:** in-game panel rebuilt with tabs for people, chat, match and server, with sounds, WASD and the controller ([3a8fa92](https://github.com/juliocesar-jc/re-nascido/commit/3a8fa92dbfacbe865b73071c0fcab7e80c7a0f1a))
* **score:** score of the night ([2f2e306](https://github.com/juliocesar-jc/re-nascido/commit/2f2e306102d4d44289ff0397c24a34d977f6c765))
* **takeover:** somebody else of the group keeps the server when the host falls ([6db2dc2](https://github.com/juliocesar-jc/re-nascido/commit/6db2dc2a3c8944fad2bfdd7111cb09302e357059))


### Fixed

* **bots:** end the match on time even when a message of a bot gets lost ([ace8d1e](https://github.com/juliocesar-jc/re-nascido/commit/ace8d1e898de35ac383d05272d31b692e5e84b11))
* **bots:** keep bodies on the map when an execution happens against a wall ([ace8d1e](https://github.com/juliocesar-jc/re-nascido/commit/ace8d1e898de35ac383d05272d31b692e5e84b11))
* **keeper:** play executions where they happen on the tutorial map, instead of in the void ([034f3e7](https://github.com/juliocesar-jc/re-nascido/commit/034f3e708ff5db75cc00a293161a5e7eed5f66f7))
* **keeper:** stop the spark shot from filling the memory of the game and closing it minutes later ([034f3e7](https://github.com/juliocesar-jc/re-nascido/commit/034f3e708ff5db75cc00a293161a5e7eed5f66f7))
* **launcher:** keep the controller's notice until the opening sound is over ([3a8fa92](https://github.com/juliocesar-jc/re-nascido/commit/3a8fa92dbfacbe865b73071c0fcab7e80c7a0f1a))
* **overlay:** no longer offer to turn off the server to who plays alone, which left the game stuck ([3a8fa92](https://github.com/juliocesar-jc/re-nascido/commit/3a8fa92dbfacbe865b73071c0fcab7e80c7a0f1a))
* **overlay:** open the panel with L3 + R3, because View + Menu also opened the pause menu of the game ([3a8fa92](https://github.com/juliocesar-jc/re-nascido/commit/3a8fa92dbfacbe865b73071c0fcab7e80c7a0f1a))
* **panel:** keep the list of friends when the PC turns off while saving or the file is busy ([3a8fa92](https://github.com/juliocesar-jc/re-nascido/commit/3a8fa92dbfacbe865b73071c0fcab7e80c7a0f1a))

## [1.0.2](https://github.com/juliocesar-jc/re-nascido/compare/v1.0.1...v1.0.2) (2026-12-30)


### Added

* **launcher:** menu sounds and PlayStation controller support ([43dd002](https://github.com/juliocesar-jc/re-nascido/commit/43dd0029fc9bbb5469de0315a455c5ed241223af))

## 1.0.1 (2026-12-30)

Small fixes. Nothing changes in the matches.

### Fixed
- **Error messages only in Portuguese:** three messages now also come in English and Spanish: no saved progress found on this PC, Steam not found when opening the game, and an installation folder that already has other things in it.
- **Old server address in Steam:** "Run tests" said to close Steam and open RE:NASCIDO again, but that did not clear the address an old version had left. Now it does: the launcher clears it when it opens with Steam closed, and keeps a copy of Steam's file first. The advice also says to close RE:NASCIDO.
- **README:** it now says every kind of change the program makes in the memory of the open game. The program itself does the same as before.

## 1.0.0 (2026-12-29)

The first final version of RE:NASCIDO.

### Added
- **Bots use the special weapons:** they go and get the launchers that turn up on the map about a minute into the match, walk with them in hand, fire their one round at somebody at the right distance and go back to their own gun. When you pick one up, a bot or two get the same one, and now and then a bot comes back with one. On every difficulty: more often, and sooner, the higher it is.
- **Tutorial and Training area with something to fight for:** the game puts no special weapons on these two maps. There, everybody starts the match with a special weapon and 1 or 2 virus capsules, bots included. In the lives after that, each person is born with 0, 1 or 2 capsules and may be born with a special weapon, never with nothing two lives running, and so may the bots. It applies to matches with bots.
- **Difficulty and every map from the F8 panel:** the difficulty changes without restarting anything, even in the middle of the match. Custom is among them, and its numbers are kept while you try the others. The maps are the same as in the launcher, with the Tutorial and the Training area. A change made in the launcher now counts at once too.
- **Custom difficulty in two tabs, Human and BOW:** the creature has its own ability use, blows in a row, rest, speed, reaction and memory. There are also new settings for the special weapons, the capsules, the items, the dodges, the reload, the grudge, how many bots go after one target and how much they prefer players.
- **Match duration with friends too:** whoever opens the server chooses from 1 to 30 minutes, and it can be changed while the server is open. It applies from the next match on. In a Passcode Match, it applies when you are the one who creates the room.
- **Premium Pass and packs each with their own option**, right below "Max out the account". Each one turns on and off by itself. Both come turned on, as before.

### Changed
- **Easy, Medium and Hard are easier**, with a clear difference between one level and the next. Bots on these levels take longer to react, miss more, attack in shorter sequences, use fewer abilities and get fewer virus capsules. On Easy, they also gang up on you less. Nightmare has not changed. Anyone who was using one of these levels moves to the new numbers automatically; the Custom difficulty stays as it is.
- **The program only offers final versions.** Test versions never again show up as an update for anyone.
- **The in-game look is now built on your PC.** Before, the program shipped with the loading screens, the results screens and some of the game's texts already modified. Now it ships only with the RE:NASCIDO logo and phrases, and builds the rest from your game, at setup time, in less than a second. What you see in the game is the same. Anyone who already had the look gets the new one automatically, the first time they open the game.
- **The bot maps are also built on your PC**, from your game, the first time the server starts. It takes less than a second, and the result is the same as what used to come ready-made.
- **Less of the game here:** the background images, the ready-made maps and the copy of the official server's response have left the repository. The program still includes a recorded network match, the numbers the game uses to recognize objects and each character's equipment, which the bots need to join the match.
- **Library that reads the game file updated** (klauspost/compress 1.21.0), with the fix for two known security flaws.
- **Tutorial and Training area as plain maps:** when you pick one of them for a match, the messages, the missions and the dummies stay out of it, and so does the tutorial's lock that kept a player's creature from aiming and attacking. The game's own tutorial and training, from its menu, did not change.
- **Bots wait for the countdown:** they stand still, without aiming or using abilities, until the round starts, just like you.
- **Smaller download:** the program went from 18.5 MB to about 11 MB, with nothing left out.

### Fixed
- **Bodies thrown across the map:** a bot that was hit, a dying one, or a creature in the middle of an execution could jump many metres, off the map even, and take its victim along. It no longer happens.
- **Bots standing still for good:** a hard blow could throw a bot to a ledge or behind a rail, and it stayed there, with whoever was after it. Now it walks back, bots leave a target alone when there is no way to it, and give up sooner on an item they cannot reach.
- **Human bots that walked while stunned or on the floor:** the body now stays where the game puts it until it is up again, just like yours.
- **Changes that the launcher undid:** now and then, an option changed a moment ago went back to what it was, and the next change saved it that way.
- **Bots standing on a virus capsule:** a bot that already had two kept trying to get a third one, because it did not count those it had been given.
- **Bots that aimed without firing on Medium:** the pause between two bursts could last over two seconds with the gun on you. Now it lasts about one at the most.
- **Bots that lived rolling on Easy:** they dodge far less.
- **Nobody around after being born far away**, above all in the police station: the game chooses where everybody is born, and now one or two bots, the nearest ones that are not in a fight, go all the way to a person who is alone on their side of the map.
- **Bots holding somebody else's gun:** almost all of them told the game that they had Claire's. Now each one tells it the gun it really carries.
- **Match clock with the wrong duration:** with another duration chosen, the game showed 5 minutes and ended early, or stopped the clock at the start. Now it counts from the chosen time, on everyone's screen.
- **Match stuck with the clock stopped:** if a bot lost messages from the game at the start of the round, it never reported that it was ready, and time did not move for anyone. Now the bot asks again for what it lost, the others cover for its absence, and the server holds more messages when they all arrive at once.
- **Shifted background behind the logo on the results screens:** a piece of the scenery appeared out of place around the logo. Now the logo is applied directly on top of your game's image.
- **Bots leave a dying body alone:** a bot that lost all its health kept walking while it turned into a creature. Now the body stays where it falls, and the creature only starts to play when its first animation is over, just like yours.
- **Creatures hitting the dead:** a bot now knows at once when a creature has died and goes for somebody else. It also leaves a fallen victim much sooner, does not go back to it, and does not attack the spot where somebody is about to come back.

## 1.0.0 RC7 (2026-12-28)

Only the bot AI changed, and it applies to matches alone and with friends.

### Fixed
- **Human bot abilities that did not show up:** the game waits for a second signal to release the effect (the grenade leaving the hand, the healing kicking in, the drone taking off), and the bots only sent the first one. Now they send both. Lasting effects, such as Chris's resistance, night vision and stances, stay on instead of ending in less than a second.
- **Bot standing still after turning into a creature:** while the body is transforming it does not obey, and the bot understood there was a wall in front of it, until it had boxed itself in. Now it waits for the transformation and starts walking again as many times as needed. If it stays still after that, it drops the attack and walks off.
- **Hunk and Ada in a T-pose:** Ada's hook and Hunk's two abilities (invisibility and the blade) showed up with no animation on a bot's body, and bots stopped using them. Ada fights with her weapon and kick, Hunk only with his weapon, and he now reports the right weapon to the game.
- **Full-body strikes cut off halfway:** the kick and the punch have time to finish before the bot goes back to walking and shooting.
- **Abilities at the right time:** the kick and the punch only come out with the target in reach, and Claire only heals herself when she is hurt.
- **Bots did not react to shots in the back:** now they notice their health dropping, find out who shot and turn around, faster the higher the difficulty.
- **Sliding on stairs:** they walk more slowly on steps and ramps.
- **Bot stuck on a door corner:** it notices within half a second that its body is not moving, takes a step to the side and carries on.

### Added
- **Bots go looking for herbs, viruses and ammo:** out of combat, a hurt bot goes to a green herb, and a bot with fewer than two virus capsules goes after them to come back as a stronger creature, even if they are on the other side of the map. Two bots do not go after the same item, and they only give up the search if they get shot or an enemy comes close.
- **More creature variety:** the game places few virus capsules on the map, and almost every bot came back as a Fat Molded. Now some of the bots get a capsule during their life, and sometimes two, more on Nightmare and fewer on Easy. The ones on the map and yours do not change.
- **Bot ammo runs out** when Infinite ammo is turned off: each life starts with one magazine plus 150 shots, and the bot looks for an ammo box when its reserve gets low. If there is no box within reach, it gets a magazine after a few seconds.

### Changed
- **Creatures use their own abilities more:** the energy cost of Jack, Super Tyrant and Lycan is now the game's, they are born with a full bar, do not spend the ability during the transformation and hold the button until the previous strike ends, so the game does not ignore the request.

## 1.0.0 RC6 (2026-12-28)

### Fixed
- **New file that opened the old program:** anyone who already had RC6 installed and opened a newer file of the same version stayed on the old program, with no warning. Now the most recently built file replaces the installed one.
- **Human bot abilities that did not show up:** each character has its two abilities in its own order and with its own animation type, and the bots' table was swapped for 8 of the 11 characters. Two out of every three uses asked the game for an ability the character does not have. The table is now the one from the game's data, and Hunk's invisibility uses the right slot.
- **Creature standing still and striking at the air:** creature bots used a "heavy attack" that no creature has; the game ignored it and the bot just stood there. It was the strike they used the most. It is gone.
- **Premium Pass and packs that disappeared:** the game erased the list of packs every time it went back to the title screen (a dropped connection was enough) and showed "The following content has been removed". Now RE:NASCIDO prevents this while the game is open, and the packs stay until you close the game. No game file is changed.
- **Match with friends and bots that froze at 96%:** the game of whoever joined never finished loading when there were bots in the match, and a minute later everyone had to close the game. The bots now answer the friend's game with what it expects from each participant, and the match loads and runs to the end with friends and bots together.
- **Bots standing still the whole match:** if the server found the game at the very moment it was opening, it did not know where to read the positions and the bots did not move until the game was closed. Now it tries again until it succeeds.
- **Passcode Match that would not start:** with bots in the room, the option to start disappeared for whoever created it, because the game waits for everyone's "ready". Now the Passcode Match is for people only: no bot joins it, whatever option is chosen, and whoever created the room starts when the friends are ready.
- **Password room that closed after 2 minutes:** whoever created the room and waited for a friend was removed from it after 2 minutes, with the notice "You were removed from the match by the host due to a long period of inactivity". Now the room waits 15 minutes.
- **Ctrl+V in the room password** put a "V" in front of the password.
- **In-game panel** flickered while open. Now it is solid the whole time.
- **Installer with the game outside Steam:** when you choose External, the button to show the game folder appears right below, and Install is only enabled after the folder is chosen.

### Added
- **Skip the game's intro**, in Options > Game: the game opens without showing the logos, and RE:NASCIDO gets past the opening notice and the title screen to the menu by itself. It comes turned off. The logos are skipped in the memory of the running game, without touching any of its files; if the game is not the version the program knows, they are skipped one by one with the key, as before.
- **Fill the Standard Match with bots** (previously "Bots with friends") can be turned on and off at any time, with the server open, in the launcher and in the in-game panel (F8). When on, the bots take the spots left over in the Standard Match, alongside you and your friends. Only people join a Passcode Match.

### Changed
- **RE:NASCIDO look** comes turned on, with a direct explanation of what it does, and asks for confirmation before turning off.
- **Max out the account** makes it clear that it is optional and comes turned off.
- **More human bot aim**, on every difficulty: they miss more from far away, against someone running sideways and on the first shot after finding someone, and they steady their aim after a few shots at the same target. Getting out of their sight makes the aim start over.
- **Bots react like people:** faster to what is in front of them, slower to someone who appears from the side, from behind or from far away, and instantly to someone who has just hit them. You can get the first shot on any bot, even on Nightmare, by coming from where it is not looking.
- **Bots that fight like people, on every difficulty:**
  - **Abilities on the game's real cooldown:** bots pressed an ability every 1 or 2 seconds on Nightmare, and each one left them standing still for a moment. Now each ability only comes back when the game recharges it (5 to 15 seconds, read from the game's data). The difficulty only changes how long the bot takes to notice it is back.
  - **Creatures with the real energy bar:** creature abilities spend the same energy they spend for a person and wait for the bar to fill.
  - **Combos:** right up against you, the creature chains one attack into another. On Nightmare it gives you no breathing room while you are in reach; on Easy and Medium there is a gap between combos to run away or fight back.
  - **Creature does not let go of the victim:** it stays on the same target until it dies. It only gives up if it loses sight of it for 6 seconds, or to retaliate against someone hitting it from close by.
  - **Aim at moving targets:** bots aimed up to 1.4 meters ahead of someone running, and the shot in this game hits instantly; only someone standing still got shot, and the higher the difficulty, the worse it was. Now the aim only anticipates the real delay, and the difficulty says how much of that delay the bot makes up for.
  - **Shooting to kill on Hard and Nightmare:** they react faster, are less affected by a target that is far, running or coming from the side, and no longer cut the burst down to 2 to 4 shots from far away. On Nightmare the pause between bursts is also shorter. Easy and Medium do not change.
  - **Truly invisible Hunk:** the bot's invisibility ended in less than a second, in the middle of its own animation. Now it lasts as long as it does in the game, and ends when he shoots or uses the blade.
  - **Bot that looks around:** on Hard and Nightmare, a bot that is on top of someone and gets aimed at by another person, from the side or from behind, turns to them in less than a second. On Easy and Medium it finishes what it was doing first.
  - **Bot sliding while shooting:** the bot walked with its weapon aimed, and its body slid without moving its legs. Now it shoots standing still and moves by running, weapon lowered: it fires the burst, runs to another spot, stops and shoots again.
  - **Bot striking at thin air:** after killing someone, the creature kept attacking the fallen body. Now the bot lets go of anyone who stayed motionless while being hit and goes after whoever is alive.
  - **Bot that walked right past:** with two bots already on one person, a third one ignored them even when they were standing right in front of it. Now anyone in sight within 9 meters is never left to the others.
  - **Creature standing still near the target:** it stopped at the range of a ready ability even without seeing the target, or without being able to use it, and stayed there without attacking. Now it only stops with the target in sight, and if the ability does not come out within half a second it goes for melee.
  - **Close-range strike:** with the kick, the punch, the blade or the charge ready, the bot closes in while shooting, lands the hit and goes back to shooting, on any difficulty.
  - **Stealthy Hunk:** he turns invisible, stops shooting and comes after you with the blade. On Hard and Nightmare he circles around to come at your back.
  - **Against a creature:** the survivor bot backs off while shooting and rolls out of reach when it gets close.
  - **Targets:** between a person and a similar bot, the bot picks the person. At most two bots go after the same person at the same time, unless that person is right up against them.
- The project now has its own name everywhere: code, folders, launcher texts and project page.
- `RE-NASCIDO.exe` now shows name, version and license in Properties > Details.

## 1.0.0 RC5 (2026-12-27)

### Bots, rage and difficulty
- **Transformation fixed:** each body's form comes from the authoritative prefab (`Character/Player/...` or `Character/BOW/...`) received along with its creation, no longer from the parity of the name/spawn. A player transformed into a creature never gets respawn grace, remains a target even when right next to the bot and keeps the rage the bot already had against them. Creatures now attack **all** players (humans and transformed), including when they are beside them; anyone who gets close breaks the target selection lock.
- **Survivor abilities:** the `St8c` field (`skillBits`) is now actually filled in (Active+Trigger on the edge, Active during execution, release with an increase of PrecedeID), along with the correct `Precede` request for each character and movement type (full body vs upper body). Bots use attack, defense, device and buff abilities while approaching, fighting, retreating and chasing, not only while standing and shooting. Per-character table in `internal/bots/skills.go` (Leon, Claire, Hunk, Jill, Chris, Ada, Umber Eyes, Canine, Lobo, Night Howl, Tundra and fallback).
- **Creatures:** real mapping of the controls (R1 = Active Ability 2 / `SPECIAL_SKILL` `0x10`, L1 = Active Ability 1 / `ULTIMATE_SKILL` `0x20`) and an honest profile per BOW: Fat Molded uses R1 Enrage (buff without locking movement; second R1 = leap) and L1 Self Destruct only at melee range (2.2 m) after fighting enraged on Hard/Nightmare, never at 4.5 m; Hunter uses R1 Acid Spray at a distance (8 m, with `LookAt`) and L1 Devour only up close (2.2 m); Jack uses R1 Whirlwind (4.5 m) and L1 punch (2.1 m); Super Tyrant uses R1 leap (5.5 m) and L1 dash (7 m); Nemesis uses R1 Rocket Launcher (holds ~0.85 s aiming and releases to fire, long range) and L1 tentacles (8 m); Lycan/unknown ones stay at short range. No ability starts outside its real range, without LOS/proximity or without the body facing; held attacks root the brain, do not fight with walking and are canceled if the target dies, switches, changes floor, disappears behind cover or gets out of range. A 0.35 m hysteresis in `creature_follow` and a 0.12 s recovery ended the start/stop jitter; each BOW has its own walking speed instead of getting +15% on Nightmare. Death by Self Destruct does not blame a random player for the grudge. Heavy attack (`HEAVY_ATTACK`) comes in on Hard/Nightmare.
- **Persistent rage and personalities:** the bot is a single entity across survivor and creature and across launcher matches. Deaths to a player generate a per-slot grudge that grows with the number of deaths, survives the transformation of both the player and the bot itself, and influences target choice, aim focus, ability use, approach, risks and impulsive mistakes — with a limit so it never ignores someone right in front of it. The mood changes every few seconds and after deaths among seven personalities (calm, aggressive, vengeful, cautious, unpredictable, hot-blooded, strategist), scaled by difficulty.
- **New Nightmare difficulty:** fourth option in the selector (Easy, Medium, Hard, Nightmare, Custom), with more aggressive reaction, aim, memory, abilities, rage and mechanics. Easy/Medium use abilities rarely and slowly; Hard/Nightmare use all of them with increasing frequency. Settings saved from RC3/RC4 are migrated automatically to the new presets.
- **Extra tactics:** roll with three stamina charges and recharge (only against a threat up to 24 m away), roll direction seeking cover, retreat to cover on the map, creature chase with interception based on the target's speed, chance of repositioning/strafe by personality, variation of the flanking angle, and aim focus/reaction adjusted by mood and rage. Aggressive bots with a melee ability ready advance to its range (`WantClose`/pressure) and prioritize that ability over ranged buffs.
- **End of the jitter and command conflicts:** firing stance (`HOLD_WHEEL|FOCUS_HOLD`) held during the whole burst instead of toggling on every shot; full-body abilities root movement and lock dodges until they finish (before, a roll cut the skill halfway); the start of a skill already zeroes movement on the same tick; the end of a skill emits a clean frame (`St8c=0`, `PrecedeID+1`) with 0.16 s before chaining the next one; reload and skill do not start during the roll's displacement; creatures keep a stable walking phase with hysteresis and no longer overwrite `rotationY` while walking (they stopped fighting with `WHEEL`/`watchDirTarget`).
- **Trigger and ammo discipline:** bursts get shorter at long range and against fast targets; their size is limited when the magazine is low (it does not empty the magazine in one burst), a tactical reload happens between bursts with low ammo when the target is not right up close, and at short distance it only reloads when the magazine is almost dry; pauses vary with patience/impulse/strategy.
- **Smarter Nightmare, not just maxed-out numbers:** Nightmare's raw aim/reaction values are no longer all at the extreme maximum; the strength comes from tactics exclusive to level 3 (coordinated focus with a lower crowding cost, approach for melee skills, varied flanking, higher mood/rage intensity, ability cadence and real use of the BOW abilities), keeping an honest speed and no status cheating.
- **Forms and telemetry:** bot logs show variant, mood, target, death/rank and each survivor/creature ability used; new tests cover classification by prefab, transformed targets, rage, personalities, the `St8c`/`PrecedeID` sequence and creature abilities emitted by the real flow.


## 1.0.0 RC4 (2026-12-27)

### Added
- **Report a bug** and **About**, in Options > System > Program: the first opens the project's issues page on GitHub; the second explains what RE:NASCIDO is, where it came from and the credits.
- **RE coins** in "Max out the account": all the survivor and creature ones are unlocked at the maximum level, along with the items. They remain only in the maxed-out account, and **Restore my progress** undoes it.
- Four new fine settings for bots on the Custom difficulty: aim tracking, target lead, target memory and ability use.

### Changed
- **Bot AI rethought** on all three difficulties: they chase, approach, retreat, flank, push after whoever went out of sight, dodge and aim with lead and aim tracking. Far from the target (beyond `catchup`) they run with the weapon lowered; in combat they reload during pauses when ammo is low, look for cover with no line of sight to reload, give priority to a creature right up close and only use abilities when they are fighting. The difficulties also change aim, memory and the chance of using abilities.
- **Zombie/creature bots** chase only the survivors, stop at attack distance, attack nonstop and use the special and ultimate abilities according to the difficulty. When there is no one to chase, they walk around the map instead of standing still.
- **Survivor bots** use the character's abilities in combat and keep shooting while walking and dodging.
- **Achievements on External** now follow the game's own record in the save, in addition to the emulation's list and the launcher's copy: what the game marks as completed shows up in the launcher, and what is marked in the launcher counts in the game.

### Fixed
- Creature bots stood still looking at other zombies instead of chasing and attacking the survivors.
- A bot could be treated as the wrong creature or survivor when the round restarted, and stood still or had swapped behavior.
- Achievements earned by playing in External mode did not show up in the launcher or in the save when the emulator did not record them.
- When a bot was replaced by a person, the person who inherited the spot is no longer treated as a bot or as a creature by the other bots' AI; the connection's player list is updated the moment the bot leaves; and a 2-spot room no longer loses the connection when the friend takes the bot's spot. The connection signal is also renewed if the initial countdown had already expired.
- The launcher could open two independent windows if it was clicked twice at startup, and two copies of the downloaded file could try to install at the same time.
- Changes made immediately before a panel action could be discarded; clicks on close during a long action did not respond; opening a reading page inside another lost the Back button's destination; and the diagnosis of a failure to open the game could be skipped if a dialog was open.
- Creating or removing shortcuts in the options also touched the achievement blocker and the firewall; now it touches only the shortcuts.
- Removal did not uninstall the achievement blocker and could delete shortcuts before detecting that the game was open or that the DLL could not be restored.
- Panel/setup/save errors appeared untranslated in English and Spanish, and old firewall/folder errors were not recognized by the translator.
- Texts from the Steam achievement helper were read with an index computed on a trimmed copy different from the one used in the cut.
- "Max out the account" did not allow going back to the saved progress when the current save had been deleted or corrupted.
- The account could be marked as achieved in the panel without being in the game's save or in the emulation's list, and simultaneous syncing could lose achievements or write a partial save.
- An old, broken or other mod's look could be accepted just by the marker or overwritten; the marker was written before the pak, leaving the look appearing installed when the swap failed.
- A pak with an absurd entry count, a giant declared size or compression larger than declared could cause excessive memory consumption or a panic; navigation maps with an invalid cell could break the bots' spots; scenery offsets could overflow in modified files.
- Launcher niceties: losing mouse capture left a drag stuck, the clipboard could be used without a valid lock, and a failure to create the D3D target left the partial target for the next frame.
- The panel key toggled twice when held down, and the panel kept the old scale when changing monitors.


### Security and stability
- **Server and friends joining:** the server's discovery response is now signed with IP, port and announcement data; the join response is also signed, and the address has to match the server contacted. Player nonces are validated and unique.
- **Sessions and transport:** anyone removed from the room loses the session immediately; strong DTLS alerts only end authenticated connections; the first DTLS contact is answered without allocating state; memory and packet limits were added to streams, fragments, held lists, messages and bots.
- **Local HTTP server:** web pages open in the browser can no longer talk to the local API or to the notification WebSocket; form content types are also refused.
- **Launcher:** a second opening does not create another window or another installation; settings are written atomically and are not lost when closing during a change; the window closes cleanly during long actions.
- **Installation and removal:** the achievement blocker is installed atomically, recreates the marker if it disappears and restores the original DLL even without the marker; removal also cleans up broad firewall rules, confirms the cleanup and only deletes shortcuts after validating the game; the configured game executable is respected both when removing and when installing.
- **Firewall and system tools:** `netsh.exe` and `rundll32.exe` are called from the real system directory, not via `PATH`/`SystemRoot`; the game folder is only accepted with `re_chunk_000.pak`.
- **Save, achievements and maxed-out account:** atomic writing with a unique temporary file and verification before the swap; `Unlock`/`SetCleared` do not leave the save half-done on error; achievement syncing is serialized; "Restore my progress" works even with the current save deleted or corrupted.
- **Game files:** the look is only recognized with a valid pak, another mod is never overwritten, the marker is written after the pak and the embedded files are not decompressed on every check; reading of the pak, navigation and scenery offsets have limits against malformed files.
- **In-game panel:** the configured external executable is recognized, the key no longer toggles by auto-repeat and the DPI follows the change of monitor.
- **Messages and version:** installation, save, firewall and folder errors appear translated in PT/EN/ES; the build injects the tag's version so the executable and the release are never different.

### Not yet tested
- A complete match with the real game on this RC4 (bots, creatures and two PCs over Radmin VPN), nor achievements on a real Steam profile.
- The complete installation/removal/UAC flow on a clean Windows and the game open during update/removal; the tests on Windows covered the launcher, the panel, the setup (shortcuts, blocker, save), the network and the game files.

## 1.0.0 RC3 (2026-12-27)

### Added
- **Premium Pass and costume packs** unlocked for everyone. They have left the store and can no longer be bought. "Max out the account" unlocks all the items at once, with the Battle Pass level 10 achievement.
- **Achievements**, in Options > Game: shows the game's 12 and unlocks all of them or only the chosen ones. On Steam, they are the ones on the person's profile, and the launcher asks before changing.
- On External, achievements earned by playing appear in the corner of the screen, with a sound, and are kept in the launcher.
- **Friends**, in the main menu: who is hosting, who is on your server and when each person was last seen. You can give a nickname, let them join directly, be asked first, block, remove from the server and remove from the list.
- The game panel opens with the controller: hold View + Menu. You can change it to L3 + R3 or turn it off.
- With the game in front and a room open, Ctrl+V types the room password. F8 also has a button for this.

### Changed
- Difficulty got the Custom option, and the twelve settings appear right below it in Play with bots, Host and Options > Bots.
- "Fill with bots" comes turned on and fills the match up to 6 spots, whatever number is chosen in Play with bots.
- Copying the password copies only the password, without the surrounding text.
- Bots choose their target among everyone in the match, people and bots. Before, they only went after the host.

### Fixed
- Anyone joining a friend's game dropped with "The network connection was lost" a few seconds after everyone had joined, when there were bots: the bots did not respond to the guests' game.
- A bot could keep a person's spot in the password room. Now it leaves when someone arrives.
- Anyone who closed the game kept occupying an empty spot in the room.
- The spot saved for a friend stayed empty forever if they did not join. Now it is saved for 2 minutes, and then a bot fills it. If the friend arrives later, the bot leaves.
- The host could be disconnected when a bot gave its spot to a person.
- The launcher kept showing the controller buttons when the person went back to the mouse.
- The icon on the Windows taskbar sometimes appeared empty.

### Not yet tested
- A match with bots between two real PCs, from start to finish, after these fixes. The automated tests simulate the two games.
- The Premium Pass and pack items seen inside the game. The game recognized the 9 packs on a separate copy.
- Achievements on a Steam profile. The communication with Steam was tested with an emulator.
- The controller shortcut and Ctrl+V of the password with the game open.

## 1.0.0 RC2 (2026-12-26)

### Added
- Everything in a single program, `RE-NASCIDO.exe`. It installs itself without administrator, sets up the game, hosts, joins, updates and removes itself.
- The launcher finds servers on the same network, by name. No one needs to send or type an IP.
- Join request: the host accepts each person once, in the launcher or with F8.
- Playing with friends without a password: everyone goes to Standard Match > Start Matchmaking, and the match starts when everyone is searching. Anyone who takes more than 1 minute waits for the next one. The password room remains for those who want to choose the map.
- The launcher looks for the game on the PC the first time and fills in the folder.
- "Play with bots" got its own page, with number, difficulty, map and duration.
- If the game does not open, the launcher tests everything by itself and shows only what failed.
- F8, the notices and the install and remove messages now appear in Portuguese, English and Spanish.
- Each person chooses their own name.
- Hosting on any VPN, or on the home network.
- New version notice, with one-click update.
- The F8 of whoever joins shows the room password.

### Changed
- The main menu directly shows the three ways to play.
- Options went from five tabs to three (Game, Bots and System). What almost nobody uses went to Advanced.
- "Overlay" is now called "In-game panel", and the project's name is RE:NASCIDO on every screen.
- The launcher only asks before quitting if there are friends on the server or a game open.
- Windows asks for firewall permission only the first time, and not for every match.
- The "Hospedar" and "Instalar Mod" programs are gone. The settings, friends list and look of anyone who was already using them are carried over.

### Fixed
- Friends lost access about 40 seconds after the server opened: the program did not recognize its own running server and deleted the firewall rules.
- On a slow PC, "Play with friends" gave up after 10 seconds with "The firewall rules were not ready". Now it waits up to 1 minute.
- The server dropped from the room anyone who went 10 seconds without answering, which happens on a slow PC loading the map. Now it waits up to 1 minute.
- If the host closed and reopened the server, the friend could only get back by closing the game. Now their launcher keeps trying while the game is open.
- The room password appeared without the final letter, which the game requires.
- When someone's game gave up waiting on a slow PC, the server treated it as an attack and dropped the connection.
- Anyone who waited for friends in the Standard Match for more than 2 minutes got stuck on "Searching for opponents" until reopening the game. Now the search continues while the person is connected.
- On a slow PC, the match with bots might never start: the game repeated a packet before seeing the response, the bots answered again with another number, and the game started ignoring the bots.
- The launcher could close by itself after heavy use of F8 and the notices.
- With the game already open, "Open the game" seemed to do nothing. Now it brings the game to the front.
- If the game opened and closed right away, the launcher said nothing. Now it warns and looks for the reason.
- The notice that RE:NASCIDO had been removed came out in the Windows language, and not the chosen one.
- During setup, the launcher said "Game not found" while it was still searching.
- One of the loading tips covered the "Change Tip" text.
- "Check for updates" blamed the internet when the project page was not public.
- "Run tests" reported a problem on the server port that did not exist.
- With the game still loading, F8 opened, but the arrows and Enter did not respond.

### Not yet tested
- A match between people from start to finish. On two virtual machines without a graphics card, the server brings the two together in the Standard Match, but the games are too slow and give up before the map opens. Through the password room, both reached the map and dropped right after.
- One-click updating, which depends on the project being public.
- A real controller.

## 1.0.0 RC (2026-12-25)

First public release candidate. Numbering starts over at 1.0.0.

### Added
- Native Windows launcher, in the style of the Resident Evil Requiem menus, in Portuguese, English and Spanish, with keyboard, mouse and controller.
- Matches against 1 to 5 bots, with three difficulties, 11 characters and fine tuning.
- Matches with friends over Radmin VPN, only for the IPs on the list, with temporary rules in the Windows Firewall.
- Bots filling the room with friends (off by default).
- Overlay on top of the game (F8), quick notices and automatic room code.
- Game source: Steam or External (a chosen folder).
- "Max out the account", optional, with the previous progress saved.
- "Run tests", which checks game, server, network, firewall and overlay.
- "Hospedar" and "Instalar Mod" installers, with an illustrated guide.
- Own look inside the game.

### Fixed
- The game closed by itself at around 2 minutes in matches with bots.
- The F8 key did not respond inside the game.
- The game stopped at the EULA screen without the official servers.

### Changed
- The HTML and WebView2 interface was replaced by the native window.
- The program no longer calls PowerShell for the firewall or for the shortcut.

### Not yet tested
- A friend joining from another PC and a match between people.
- A real controller.
- The installers on someone else's PC.
