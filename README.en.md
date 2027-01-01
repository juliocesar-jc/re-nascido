<div align="center">

[Português](README.md) · **English**

<img src="docs/media/banner.jpg" alt="RE:NASCIDO" width="100%">

# RE:NASCIDO

**The Resident Evil Re:Verse multiplayer, back again.**
With other people over the internet, without a VPN, or alone against bots.

![Windows](https://img.shields.io/badge/Windows-10%20%7C%2011-1a1a1a?style=for-the-badge&logo=windows&logoColor=white)
![Go](https://img.shields.io/badge/Go-1.27.5-1a1a1a?style=for-the-badge&logo=go&logoColor=white)
![Languages](https://img.shields.io/badge/languages-PT%20%7C%20EN%20%7C%20ES-c8102e?style=for-the-badge)

[Trailer](#trailer) · [What it is](#what-it-is) · [How to play](#how-to-play) · [The launcher](#the-launcher) · [In the game](#in-the-game-f8) · [Problems](#something-not-working) · [Security](#security) · [Technologies](#technologies) · [Build](#build)

</div>

<div align="center">
<img src="docs/media/launcher.gif" alt="The launcher in use: menu, list of servers, code, hosting, accepting somebody, chat and the score of the night" width="800">
</div>

## Trailer

<div align="center">

| Trailer | Version with other music |
|:---:|:---:|
| [![Watch the trailer on YouTube](docs/media/trailer.jpg)](https://youtu.be/77dyty4q0oo) | [![Watch the version with other music on YouTube](docs/media/trailer-2.jpg)](https://youtu.be/BIhXDr3Pnh0) |

<em>Click to watch on YouTube</em>
</div>

## What it is

The official Resident Evil Re:Verse server was shut down, and without it the game does not get past the connection screen. RE:NASCIDO is a server that runs on your own PC, with a launcher that takes care of everything: it starts the server, opens the game pointed at it and puts the bots or your friends in the match.

| What it has | What it is like |
|---|---|
| **Play with bots** | From 1 to 5 bots that walk around the map, aim, shoot, reload, dodge and come back as creatures |
| **Play with friends** | A direct link between the PCs, with no VPN and no IP: by a short code or from the public server list. You choose how people get in |
| **Everything in one program** | Installing, hosting, joining, updating and removing are all in the launcher |
| **Native launcher** | A Windows window in the style of the Resident Evil Requiem menus. No browser and no black console window |
| **In-game panel (F8)** | Accept and manage people, chat and change the next match, without leaving the game |
| **PS4 and PS5 controllers** | They work inside the game without Steam, with rumble and the PlayStation buttons on the screen. Xbox ones stay the same |
| **Achievements** | Earn them by playing, with a notice inside the game, or unlock all of them or only the ones you want |
| **Separate unlocks** | Maxed-out account, Premium Pass and the packs that were sold separately, each with its own option |
| **Chat and votes** | Write over the game with Enter and vote with F1 and F2, without leaving the match |
| **A server your way** | Password, approval, seats for friends, a helper, mute, disconnect and ban |
| **Tonight's score** | Adds up wins and points of the matches between people while the server is open |
| **The group goes on** | If the host drops, someone else in the group can take over the server |
| **Friends** | The list of your friends: who is hosting, who joins directly and who is blocked |
| **Bots your way** | Four difficulties (Easy to Nightmare), 11 characters, personalities and rage, names and fine settings for the bot as a human and as a BOW |
| **Three languages** | Portuguese, English and Spanish, switched on the spot |
| **Steam or folder** | Finds the game through Steam or uses the folder you point to |
| **Diagnostics** | One button tests everything and says, in plain language, what is missing |

Resident Evil and Re:Verse are trademarks of Capcom. This is an unofficial fan project, not affiliated with or endorsed by Capcom. **The game is not included here.**

<div align="center">
<img src="docs/media/match.gif" alt="Clips from a match with 5 bots in the police station" width="600">
<br><em>Match with 5 bots in the police station, played through the launcher</em>
</div>

## How to play

### You need

- 64-bit Windows 10 or 11.
- Resident Evil Re:Verse already on your PC, through Steam or in a folder. The right folder is the one that has the `re_chunk_000.pak` file.
- To play with other people: internet. [Radmin VPN](https://www.radmin-vpn.com) or the home network are the alternative, for when the direct link does not work.

### Download

**[RE-NASCIDO.exe](https://github.com/juliocesar-jc/re-nascido/releases/latest/download/RE-NASCIDO.exe)** (version 2.0.0) · [Release notes](https://github.com/juliocesar-jc/re-nascido/releases/latest) · [Changelog](CHANGELOG.md) <!-- x-release-please-version -->

It is a single file, for whoever hosts and whoever joins. Open it, and it installs itself in your Windows account, without asking for administrator, and creates the **RE-NASCIDO** shortcut. After that, the downloaded file can be deleted.

The first time, the launcher looks for the game on your PC and asks for your name. Click **Get ready and continue** and that is it.

![Get the game ready](docs/media/setup.jpg)

### Alone, against bots

1. Click **Play with bots**, choose how many bots, the difficulty and the map, and click **Open the game**.
2. In the game, go to **Standard Match > Start Matchmaking**. The bots join with you.

### With friends

The PCs link directly over the internet: no one needs a VPN or pays anything. Everybody needs the **same version** of RE:NASCIDO.

**Whoever hosts**

1. Click **Host a server**. In **Who can find it**, choose **Only with a code**, to play among friends, or **Everyone**, to show on the public list.
2. Open the server and send the **code** to whoever you want to join. It is short, like `ABCDE-FGHJK`, and stays hidden on the screen until you show it. With **Only with a code**, send the password too.
3. If someone asks to join, accept with **F8**, inside the game, or in the launcher.
4. In the game, go to **Standard Match > Start Matchmaking**.

**Whoever joins**

1. Click **Servers** and write the code in **I have a code**, choose a server from the list or use **Play now**, which looks for one with a seat and free entry.
2. If the host needs to accept you, wait. Then open the game from the launcher.
3. In the game, go to **Standard Match > Start Matchmaking**.

The match starts by itself when the host and all the friends with the game open are searching. If someone takes more than 1 minute, it starts without that person.

<details>
<summary><b>It did not connect?</b></summary>

<br>

The launcher links one PC straight to the other, for free, with no server of ours in the middle to relay the game. So not every pair connects: when both internet connections are of the hard kind, common on 4G, 5G and some providers, the link may not work. Try in this order:

1. Someone else in the group hosts.
2. **Servers > Other ways > Invite copied by hand**: an invite goes and an answer comes back. It helps when the code is not found; it does not solve two hard connections.
3. **Home network or Radmin VPN**: everyone joins the same network, the host chooses it in **Host > Advanced > Connection**, and the others join through **Other ways**.

</details>

<details>
<summary><b>What if the host drops?</b></summary>

<br>

After some 25 seconds without an answer, someone else in the group takes over the server, and usually in about a minute everyone is linked again. It takes at least three people on the server, and whoever takes over starts with it locked and off the public list. The match in progress is lost, and the code changes. It only works for those who joined over the internet, not over the home network or Radmin, and it depends on the group's connections being able to reach each other.

</details>

<details>
<summary><b>Would you rather choose the map or the teams?</b></summary>

<br>

The host creates a room in **Passcode Match**. The password appears by itself in the launcher and in everyone's F8. Friends choose **Passcode Match > Join Room**, click the password field and press **Ctrl+V**: RE:NASCIDO types the password.

Only people play in a Passcode Match. Bots never join it, whatever option is chosen, and at least 2 people are needed to start.

</details>

| Host | Join |
|---|---|
| ![Host page, with the options of the server](docs/media/host.jpg) | ![Public list of servers](docs/media/join.jpg) |

## The launcher

### Main menu

![Main menu](docs/media/menu.jpg)

In the right corner are your name and a heart monitor, which shows how the server is doing: stopped, opening the game, all running or in a match.

| Item | What it does |
|---|---|
| **Servers** | The public list, the servers on your network and the field for the code |
| **Host a server** | Opens your server, public or only with a code, shows the requests and who is on it |
| **Play with bots** | Number, difficulty, map and duration. Starts the server on this PC only and opens the game |
| **Friends** | Your friends, who is around and who can join |
| **Your profile** | Your name and what the others see of you |
| **Options** | Game, bots and system |
| **Quit** | Closes the launcher and stops the server. If there are people on the server or a game open with it, it asks first |

**Controls**

| Action | Keyboard and mouse | Xbox controller | PS4 and PS5 controller |
|---|---|---|---|
| Move through the menu | Arrows or mouse | D-pad or left stick | D-pad or left stick |
| Confirm | Enter or click | A | ✕ |
| Back | Esc or right button | B | ○ |
| Switch tabs or filters | Q and E | LB and RB | L1 and R1 |
| Play now, or the other action written at the bottom | R | X | □ |
| Refresh the list of servers | F5 | Menu (☰) | Options |
| Mark a server as a favourite | F | Y | △ |
| Copy the room's password, on the main menu | C | Y | △ |
| Write in the server's chat | Tab | View | Create or Share |
| Open the panel inside the game | F8 | Hold L3 + R3 | Hold L3 + R3 |

You can switch between the controller, the keyboard and the mouse at any time. The icons on the screen change along.

### Play with bots

![Play with bots page](docs/media/play-with-bots.jpg)

| Item | What changes |
|---|---|
| **Bots** | From 1 to 5 |
| **Difficulty** | Easy, Medium, Hard, **Nightmare** or Custom. With Custom, the settings appear right below, on two tabs: **Human** and **BOW**; the bots use abilities, dodges, rage and personalities that change during the match. They only start moving when the countdown ends, like you |
| **Map** | Random, Raccoon City Police Dept., Baker House, Village, Tutorial or Training area. Map selection is experimental. In the Tutorial and the Training area, only the map is used: the messages, missions and dummies are left out of the match. As the game puts no special weapons there, everybody starts the match with a special weapon and 1 or 2 virus capsules, and in the lives after that may be born with some too, bots included. This only applies to matches with bots |
| **Duration** | From 1 to 30 minutes; the game's default is 5. The game clock counts from the chosen time. It applies against bots and with friends |
| **Names and characters** | Opens the Bots tab, in Options |

The number of bots and the map apply only to the game with bots. The duration also applies for the host, in the matches you are in; in a **Passcode Match**, only if you were the one who created the room. Bots join the **Standard Match**, never a **Passcode Match**.

### Host

| Item | What it does |
|---|---|
| **Who can find it** | **Everyone**: the server shows on the public list. **Only with a code**: it shows on no list and asks for a code and a password |
| **Password** | Optional on a public server, with 8 characters or more |
| **Entry** | **With approval**, friends join directly and the others wait for you to accept. **Free**, anyone joins |
| **Seats for friends** | Seats that only your friends can take |
| **Welcome message** | A message for whoever joins, such as the rules of the server |
| **Region** | Shows on the list, so everyone can find a server nearby. Already chosen from the country set in Windows, without asking the internet |
| **Advanced > Connection** | **Internet** comes selected. The home network and Radmin VPN are here |
| **Duration** | From 1 to 30 minutes; the game's default is 5. It can be changed with the server open, and applies from the next match on |
| **Fill the Standard Match with bots** | Applies only to the Standard Match: the bots take the spots left over, alongside you and your friends. No friend is left out because of them. Bots never join a Passcode Match, only people. When off, only people play. It comes turned off, and can be turned on and off at any time, even with the server open. A match that has already started does not change |
| **Difficulty** | The same as in Play with bots, with the settings right below on Custom |
| **Friends** | Opens the list of your friends |

![Join request](docs/media/request.jpg)

With the server open, you can **lock** the entrance, **call everyone** to the match and see who is **Ready** and **tonight's score**. For each person, you can:

- **mute** them in the chat;
- **disconnect** them: they can come back after 5 minutes;
- **ban** them for 1 hour, for 1 day or forever, with a reason they read. It can be undone;
- make them a **helper**, who accepts requests, mutes, disconnects, locks and calls everyone. Helpers cannot ban.

### Servers

The list shows the public servers and those on your network, with filters and search. It has no owner: it lives on a public network, can take a while and may not show them all. When it does not answer, the code is still a way in. When a server is full, you can wait in the queue.

### Friends

![Friends page](docs/media/friends.jpg)

The list fills itself in, with those you have already accepted and those who have already received you. It shows who has a server open right now, who is on yours and when each person was last seen. For each person you can:

- give a **nickname**, which only you see;
- choose what happens **when they want to join**: they join directly, you are asked first or they are blocked;
- **join their server**, if it is open;
- **remove them from your server**, if they are on it;
- **remove them from the list**.

### Your profile

Your name, its colour in the chat and your favourite character. Here you also choose whether you are told when a friend opens a server, whether your friends are told when you open a public one, and what the **Game chat** is like: style, position, letter size, time on the screen and key, with an example that changes at once.

### Options > Game

![Game tab](docs/media/options-game.jpg)

- **Your name:** what your friends see in the server list and inside the game.
- **Game source:** **Steam** finds the game by itself. **External** uses the folder you choose, and recognizes the game's program even under another name.
- **RE:NASCIDO look:** the logo and the menu inside the game. It is only cosmetic, comes turned on, and can be removed and put back.
- **Skip the game's intro:** gets past the logos and the opening notice by itself and goes straight to the menu. It comes turned off.
- **Max out the account:** optional. Takes the Battle Pass to level 120 and the points to 999,999, unlocks the save's items, all the RE coins (survivor and creature) at the maximum level and the Pass level 10 achievement. Your earlier progress is kept, and **Restore my progress** brings it all back.
- **Unlock the Premium Pass:** the Premium side of the Battle Pass, without changing your level. It comes turned on.
- **Unlock all packs:** the 8 costume packs that were sold separately. It comes turned on.
- **Achievements:** the game's 12, to unlock all of them or only the ones you want. On Steam, they are the ones on your profile: Steam needs to be open, and the launcher asks before changing. On External, the ones you earn by playing appear in the corner of the screen, with a sound, and are kept on this PC; the launcher follows the game's save and the emulation's list, so what the game marks as completed shows up here and what you change here counts in the game. **See a sample notice** shows what it looks like.

The Premium Pass and the packs do not depend on the maxed-out account, and each one turns on and off by itself. The change applies from the next time the game opens through the launcher, and whatever is turned on stays unlocked until you close the game, even after a dropped connection. They have left the store and can no longer be bought.

![Achievements page](docs/media/achievements.jpg)

### Options > Bots

![Bots tab](docs/media/options-bots.jpg)

The difficulty, the behavior, and each bot's name and character. The characters are Leon, Claire, Hunk, Jill, Ada, Chris, Umber Eyes, Canine, Lobo, Night Howl and Tundra, or random.

<details>
<summary><b>All the bot settings</b></summary>

<br>

| Behavior | What it does |
|---|---|
| Shoot | When off, the bots only move and dodge |
| Shoot while moving | They shoot without stopping walking |
| Infinite ammo | They never need to reload |
| Become creature on death | They come back as a creature, just like a player |

| Fine setting | Range |
|---|---|
| Missed shots | 0 to 100% |
| Aim spread | 0 to 3 m |
| Shots per second | 1 to 12 |
| Shots per burst | up to 12 |
| Burst pause | from 0.3 s |
| Range | 5 to 50 m |
| Reaction time | from 0.2 s |
| Run speed | 1.5 to 5 m/s |
| Aim speed | 0.5 to 4 m/s |
| Min distance | 2 to 25 m |
| Max distance | 4 to 35 m |
| Dodge chance | 0 to 100% |
| Aim tracking | 1 to 40 |
| Target lead | 0 to 0.5 s |
| Target memory | 0 to 8 s |
| Ability use | 0 to 100% |
| Time between dodges | 0.5 to 10 s |
| Creature dodge | 0 to 100% |
| Reload at | 0 to 40 shots left |
| Special weapon chance | 0 to 100% in each life |
| Capsule chance | 0 to 100% in each life |
| Search for herbs and ammo | 0 to 80 m |

And those of the bot as a **BOW**, the creature it comes back as after dying:

<img src="docs/media/options-bots-bow.jpg" alt="The Custom difficulty on the BOW tab" width="720">

| Setting | Values |
|---|---|
| Ability use | 0 to 100% |
| Wait between abilities | 0 to 20 s |
| Blows in a row | 1 to 8 |
| Rest between combos | 0 to 4 s |
| Speed | 50 to 100% of the creature's speed |
| Reaction time | 0 to 3 s |
| Target memory | 0 to 15 s |

And those that apply to both sides:

| Setting | Values |
|---|---|
| Intelligence | Easy to Nightmare: flanking, waiting for the right moment, retreating and chaining abilities |
| Preference for players | -20 to 30 m |
| Bots on one target | 1 to 5 |
| Grudge | 0 to 100% for each death |

The fine settings appear right below the difficulty when it is on **Custom**. Switching to another one and back keeps your settings.

</details>

### Options > System

| System | Run tests |
|---|---|
| ![System tab](docs/media/options-system.jpg) | ![Result of Run tests](docs/media/test-everything.jpg) |

- **Language:** Portuguese, English or Spanish. It also applies to F8.
- **Launcher sounds:** the volume of the sounds of moving around, choosing and the notices (a friend asking to join, who came in or left), or off. The menu ones are read from your own copy of the game, each at the moment the game uses it; the program carries none of them. Where the game has no sound for something, or it cannot be read, one made by the program plays.
- **Run tests:** checks the game, the server, the network, the firewall and the in-game panel. It changes nothing. If the game does not open, the launcher runs this test by itself and shows only what failed.
- **In-game panel:** the key, from F5 to F11 or disabled (the default is **F8**), the controller buttons (**L3 + R3** or disabled), the quick notifications on top of the game and a preview to see what it looks like.
- **Check for updates:** the launcher also tells you by itself when a new version comes out, and updates with one click.
- **Advanced:** what almost no one needs to touch.
- **Report a bug:** opens the project's issues page on GitHub so you can tell what happened.
- **About:** explains what RE:NASCIDO is, where it came from, what you can do with it and the credits.
- **Remove RE:NASCIDO:** removes the program, the look, the shortcuts and the firewall permission. Your game progress stays. You can also remove it in **Installed apps**, in Windows.

<details>
<summary><b>What is in Advanced</b></summary>

<br>

![Advanced page](docs/media/advanced.jpg)

- **Who hosts:** **You**, with bots that play on their own, or a **recorded match**, with a bot that repeats what was recorded.
- **Game content:** defines which characters appear. 3.5, recommended, has them all.
- **Start the server only:** without opening the game.
- **Technical log:** what the server noted down, for whoever is going to help you.
- **Remove rules:** removes the firewall permission. Windows asks again when you host.
- **Shortcut:** creates or removes it, on the desktop and in the Start menu.

</details>

| English | Español |
|---|---|
| ![Menu in English](docs/media/menu-en.jpg) | ![Menu in Spanish](docs/media/menu-es.jpg) |

## In the game (F8)

<div align="center">
<img src="docs/media/overlay.jpg" alt="The F8 panel, with a friend asking to join" width="720">
</div>

F8 opens RE:NASCIDO on top of the match, without Alt+Tab. Use the arrows or WASD and Enter, or the mouse. On the controller, press both sticks in (**L3 + R3**) for half a second, move with the D-pad, confirm with A (✕) and close with B (○). The game does not pause and keeps reading the controller, so open the panel in a safe place.

- **With bots:** switches the difficulty at once, even in the middle of a match, changes the number, the map (the same as in the launcher) and the duration of the next match.
- **Whoever hosts:** accepts or refuses requests, manages who is on the server, calls everyone, starts a vote, sees who is already searching for a match, turns the bots that fill the Standard Match on or off and switches their difficulty.
- **Whoever joined someone's game:** marks **Ready**, chats, votes and sees what to choose in the game and, if there is a room, its password.

### Chat and votes

| ![Inside a server, with the chat at the side](docs/media/server.jpg) | ![Settings of the chat over the game, with the example at the side](docs/media/chat.jpg) |
|---|---|

- **Enter** opens the chat during a match. In the game menus, where Enter confirms, use **F7**. Enter sends and Esc closes. Choose the key in **Your profile > Game chat**. What you write does not reach the game, but the match does not stop: write in a safe place.
- **F1 and F2** vote when someone asks the group a question. On the controller, vote in the F8 panel.

The keys only work with the game in front. Outside it, they stay free for other programs.

### PS4 and PS5 controllers

Re:Verse on the PC only looks for Xbox controllers. With the game opened from the launcher, a PlayStation controller works too, with rumble and its own buttons on the screen. It does not need Steam and installs no driver. Connect the controller and open the game from RE:NASCIDO.

A PS5 one by cable was tested in the game. A PS4 one and Bluetooth were not yet: if something fails, [tell us](https://github.com/juliocesar-jc/re-nascido/issues).

## Something not working?

Start with **Options > System > Run tests**.

<details>
<summary><b>F8 does not show up</b></summary>

In the game's video options, use borderless window mode. In exclusive full screen, no window appears on top. Also check the key in **Options > System**.
</details>

<details>
<summary><b>The PS4 or PS5 controller does not work in the game</b></summary>

Open the game from the launcher: opened any other way, it only recognizes Xbox controllers. If an Xbox controller is connected too, that is the one that counts.
</details>

<details>
<summary><b>"Game not found"</b></summary>

Go to **Options > Game**. With the game outside Steam, switch to **External** and choose the folder that has `re_chunk_000.pak`. If you moved the folder, use **Change folder**.
</details>

<details>
<summary><b>My friend's server does not appear</b></summary>

The public list can take a while, and a server may not show on it. Ask for the code and write it in **Servers > I have a code**. A server that is **Only with a code** never shows on the list. Over Radmin or the home network, check that you are both on the same network.
</details>

<details>
<summary><b>The match with friends does not start</b></summary>

It waits up to 1 minute for anyone who has the game open and is not searching yet. See who is missing in **Host**: the person needs to appear as **Searching for a match**. At least two people searching are needed.
</details>

<details>
<summary><b>The game shows "Failed to connect to the network"</b></summary>

The server needs to be running beforehand, and the game needs to be opened through the launcher. Opened directly from its file, it does not know which server to connect to.
</details>

<details>
<summary><b>"Windows protected your PC"</b></summary>

Windows shows this warning for every new program that does not have a paid digital signature, and RE:NASCIDO is one of them. If you downloaded the file from this page, click **More info** and then **Run anyway**. The warning only appears the first time. If the file came from somewhere else, delete it and download it from here.
</details>

<details>
<summary><b>The antivirus flagged it</b></summary>

Do not allow it or create an exception. Tell whoever sent it to you or open an issue.
</details>

## Security

- **Closed by default.** With bots, the server only serves your own PC. It only opens to other people when you tell it to, and is closed again when the launcher reopens.
- **You choose how people get in.** With **Only with a code**, the code and the password are needed. On a public server, whoever is not your friend waits for you to accept, unless you set a password or leave the entry free. Each person has their own key, created by the launcher. Another person at the same address or with the same name has to ask again, and the room password only goes to those on the server.
- **A public server shows more.** The list shows the server name, the host, the region, how many people there are, whether it is in a match and how to get in. Someone who knows networks can find out your PC's internet address, even without joining: the password and Accept decide who plays, but do not hide the address. With **Only with a code** that is much harder.
- **Those who play together are linked directly.** So the PCs learn each other's internet addresses. Send the code only to people you know.
- **Firewall.** To host on the home network or a VPN, Windows asks for permission once, and the rule applies only to this program, on four ports (TCP 5080 and 5071, UDP 5070 and 5071), and only for local networks and VPNs. It goes away when you remove RE:NASCIDO.
- **Router.** For the direct link, the launcher asks your router for a port (UPnP), which only accepts those with the right key. If the router does not answer, it tries without it. The port closes with the link or, if the program is interrupted, within 2 hours.
- **Verified updates.** The launcher checks the versions on the project's GitHub page, without sending anything about you, and only opens a downloaded file if it is identical to the published one.
- **No secrets in the logs.** Steam tickets and tokens are not recorded.
- **The game files stay intact.** No original file changes. With the game open, the program reads the players' positions, so the bots know where you are, and makes some small changes in the game's memory:
  - it keeps the game from erasing the Premium Pass and the packs when it goes back to the title screen;
  - skips the opening logos, only if you turn that option on;
  - uses the match duration you chose;
  - during matches, turns off the Tutorial and Training area maps' own scripts;
  - shows executions where they happen, and not outside the map;
  - mends the spark shot, which filled the memory and closed the game;
  - hands the game what it reads from a PS4 or PS5 controller, and asks for the PlayStation buttons on the screen.

  None of this is saved: closing the game undoes it.

<details>
<summary><b>What the program changes on your PC</b></summary>

<br>

- It lives in `%LOCALAPPDATA%\Programs\RE-Nascido`, with the settings next to it, and creates two shortcuts and the entry in **Installed apps**.
- It puts up to three new files in the game folder, with images, texts, the PlayStation buttons and the unlock of the Premium Pass and the packs you leave turned on. Everything is built on your PC, from your game: the program only brings the RE:NASCIDO logo and phrases and the drawings of the PlayStation buttons, made by us. No original file changes.
- **Steam source:** if an old version left an address in the game's launch options, it is removed. Steam is only closed with your permission, and a copy of its file is kept next to it, as `localconfig.vdf.antes-do-RE-NASCIDO`.
- **Only for whoever hosts:** the Windows Firewall rule. It is the only moment that asks for administrator, besides removing that rule.
- **External source, with third-party emulation and others:** puts the achievement list in `steam_settings`, if there is none, and turns off only the emulation's achievement notice, so two do not appear. The previous file is kept next to it, and everything goes back when you remove the program.
- **Only if you choose "Max out the account":** changes the points, the level, the items and the RE coins in your progress, and keeps the previous one in `conta-guardada`.

Anyone who already used "Hospedar" and "Instalar Mod" only needs to open the new file: it carries over the settings, the friends list and the look, and replaces the shortcut.

</details>

## Technologies

| Part | Made with |
|---|---|
| **Server and bots** | [Go](https://go.dev), with HTTP, WebSocket and DTLS 1.2 over UDP |
| **Bot navigation** | Path grids with A* search, built on each person's PC from the collisions of the installed game's maps |
| **Launcher** | Go with Win32, Direct2D and DirectWrite, without a browser or UI library |
| **Controller** | XInput (Xbox) and HID (PS4 and PS5, by cable or Bluetooth) |
| **Direct link** | UDP with the DHT network of torrent programs, STUN and UPnP, with no server of ours |
| **Key and button icons** | Read from the installed game; the PlayStation ones are drawn by the program |
| **Sounds** | The menu ones, read from the installed game's `re_chunk_000.pak` and converted with [jfreymuth/vorbis](https://github.com/jfreymuth/vorbis) and the table from [ww2ogg](https://github.com/hcs64/ww2ogg); the rest, synthesized by the program. Played with the Windows audio API |
| **In-game panel** | A regular Win32 window, on top of the game |
| **Launcher backgrounds** | Read from the installed game's `re_chunk_000.pak`, with [klauspost/compress](https://github.com/klauspost/compress) (zstd) |
| **In-game look** | Built in Go on each person's PC, from the installed game (BC1 and BC7 textures and the game's texts) |
| **Build and tests** | PowerShell and GitHub Actions |
| **Fonts** | Cutive, Saira, Hind and Special Elite, all free |

The background images and the bot maps come from the game installed on your PC, not from the program. Without the game, the background is plain and the bots have nowhere to walk.

### How the pieces fit together

```mermaid
flowchart LR
    subgraph PC["Host's PC"]
        L["Launcher<br>RE-Nascido.exe"]
        S["Server"]
        B["Bots"]
        J["Re:Verse"]
        O["Panel (F8)"]
        L -- starts --> S
        L -- opens --> J
        L -- shows --> O
        S --- B
        J <-- "TCP 5080 · UDP 5070" --> S
        O -. on top .- J
    end
    subgraph Friend["A friend's PC"]
        L2["Launcher"]
        J2["Re:Verse"]
        L2 -- opens --> J2
    end
    L2 -- "finds by the code or the list and asks to join" --> L
    J2 <-- "direct link over the internet<br>(or home network, Radmin VPN)" --> S
```

The game accepts another server through a launch option of its own, `/Rebe/HjmUriStr:http://<ip>:5080`. That is the one the launcher uses.

To go deeper, see [architecture](src/docs/architecture.md), [protocol](src/docs/protocol.md), [bots](src/docs/bots.md) and [navigation](src/docs/navigation.md), in English.

## Privacy

There is no server of ours, no account and no sign-up, and we receive nothing about you. The program checks the project's GitHub page to know whether there is a new version.

For one PC to find another, it uses free public services: it asks servers of Google, Cloudflare and Twilio for its own internet address, and leaves and reads notes on the network that torrent programs keep among themselves, without offering or downloading any file. Like any site, those computers see the address of whoever talks to them. The note of a code is encrypted; what a public server shows on the list can be read by anyone.

What it changes on the PC, and how to remove everything, is in [Security](#security).

## Build

1. 64-bit Windows 10 or 11.
2. [Go 1.27.5](https://go.dev/dl/), installed or extracted in `tools\go-1.27.5`.
3. In PowerShell, in this folder:

```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

It tests, compiles and leaves `RE-NASCIDO.exe` in `dist`. It downloads nothing and does not touch Steam or the game. GitHub runs the same script on every push.

To build a numbered version, add `-Tag v1.0.1`: the number is also written into the file's information, and that requires having Node installed.

To send a version to players, follow [how to publish a version](docs/releasing.md).

Rebuilding the logo pieces that go inside the program (`src/internal/setup/brand.bin.gz`) also requires Node and ffmpeg. The game is not needed for that.

### What is here

| Folder | What it is |
|---|---|
| `src` | The server, the bots and the launcher (Go) |
| `visual-mod` | What generates the logo pieces used in the in-game look (Node) |
| `docs/media` | The images and animations on this page |
| `logo`, `banner` | The project's brand |
| `tools` | Scripts for the icon, the brand and the compiler |
| `build.ps1` | Tests and builds the program |
| `CHANGELOG.md` | What changed in each version |
| `CONTEXT.md`, `NOTES.md` | Context to continue the project and the history, in English |

### Precautions

- Do not put game files, saves, IPs, player lists or logs here. The `.gitignore` already covers the ones the program creates.

## Credits

- The RE:NASCIDO code is open, under the MIT license: see the [`LICENSE`](LICENSE) file.
- The Cutive, Saira, Hind and Special Elite fonts, with their licenses in [`fonts`](src/internal/canvas/fonts).
- Resident Evil and Re:Verse are trademarks of Capcom. This is an unofficial fan project, not affiliated with or endorsed by Capcom.
