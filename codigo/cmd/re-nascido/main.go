// RE-Nascido: offline server for Resident Evil Re:Verse.
//
//	RE-Nascido                       the launcher window, which starts/stops the server
//	RE-Nascido setup | uninstall     one-click install on Windows (internal/setup)
//	RE-Nascido play                  the launcher, and start the server and the game
//	RE-Nascido serve [ports...] [--bots N] [--players N] [--fill-wait S] [--root DIR]
package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"renascido/internal/paths"
	"renascido/internal/setup"
	"runtime"
	"strconv"
	"strings"

	assets "renascido"

	"renascido/internal/achievements"
	"renascido/internal/httpapi"
	"renascido/internal/launcher"
	"renascido/internal/navmake"
	"renascido/internal/panel"
	"renascido/internal/server"
	"renascido/internal/tracker"
)

// findRoot: the folder holding config/, data/ and logs/. A project folder (one with config/templates) next to the
// executable or in the working directory wins; otherwise the per-user data folder, which a lone executable
// fills from the files built into it (see unpack).
func findRoot() string {
	isRoot := func(d string) bool {
		_, err := os.Stat(filepath.Join(d, filepath.FromSlash(paths.Marker)))
		return err == nil || setup.Installed(d)
	}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		if d := filepath.Dir(exe); isRoot(d) {
			return d
		}
	}
	if wd, err := os.Getwd(); err == nil && isRoot(wd) {
		return wd
	}
	return dataDir()
}

// dataDir is the per-user folder: %LOCALAPPDATA%\RE-Nascido, or ~/.local/share/RE-Nascido.
func dataDir() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "RE-Nascido")
		}
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "RE-Nascido")
	}
	h, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		return filepath.Join(h, "AppData", "Local", "RE-Nascido")
	}
	return filepath.Join(h, ".local", "share", "RE-Nascido")
}

// keepIn is where setup keeps a copy of the program: the per-user data folder when that is the root (a lone
// download), nowhere ("") when the program already lives in a project folder.
func keepIn(root string) string {
	if root == dataDir() {
		return root
	}
	return ""
}

// unpack puts the built-in files that are missing into root (all of them on a first run without a project folder).
func unpack(root string) {
	n, err := assets.Extract(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot write the program's files to %s: %v\n", root, err)
		os.Exit(1)
	}
	if n > 0 {
		fmt.Printf("wrote %d built-in file(s) to %s\n", n, root)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  RE-Nascido [--port P] [--no-window]        the launcher
  RE-Nascido play [--port P] [--no-window]   the launcher + start the server and the game (Windows)
  RE-Nascido setup [--achievements block|allow] [--game DIR]
                                                   one-click install: shortcuts, optional achievement blocker (Windows)
  RE-Nascido uninstall [--game DIR]           undo setup
  RE-Nascido serve [ports...] [--bots N] [--players N] [--fill-wait S] [--root DIR] [--tu PATCH|none]
                         [--listen IP --friend IP...]  also accept these friends, on this PC's address IP
  RE-Nascido tools ...                        developer tools (run without arguments for help)`)
	os.Exit(2)
}

// listenAddr checks the address opened for friends: one specific IPv4 address of this PC, never "all networks".
func listenAddr(a string) string {
	ip := net.ParseIP(a).To4()
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() {
		fmt.Fprintf(os.Stderr, "%q is not a single IPv4 address\n", a)
		os.Exit(2)
	}
	if ip.IsLoopback() {
		return ""
	}
	return ip.String()
}

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "serve" {
		serve(args[1:])
		return
	}
	if len(args) > 0 && args[0] == "firewall" { // started by the panel, as administrator
		os.Exit(panel.FirewallHelper(args[1:]))
	}
	if len(args) > 1 && args[0] == achievements.Argument { // started by the panel, to talk to Steam
		os.Exit(achievements.Helper(args[1:], os.Stdout))
	}
	if len(args) == 3 && args[0] == "finish-remove" { // started by leave
		os.Exit(finishRemove(args[1], args[2]))
	}
	if len(args) > 0 && args[0] == "remove" { // the button in Windows' own list of programs
		exe, _ := os.Executable()
		p := &panel.Panel{Root: findRoot(), Exe: exe, Lang: launcher.Language, Say: launcher.Translate}
		removeFromWindows(5090, p)
		return
	}
	if len(args) > 0 && args[0] == "tools" {
		tools(args[1:])
		return
	}
	if len(args) > 0 && (args[0] == "setup" || args[0] == "uninstall") {
		os.Exit(install(args[0] == "uninstall", args[1:]))
	}
	autoPlay := false
	if len(args) > 0 && args[0] == "play" {
		autoPlay, args = true, args[1:]
	} else if len(args) > 0 && args[0] == "panel" {
		args = args[1:]
	}
	port, window := 5090, true
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--no-window":
			window = false
		case "--port":
			if i+1 >= len(args) {
				usage()
			}
			i++
			port, _ = strconv.Atoi(args[i])
		default:
			usage()
		}
	}
	root := findRoot()
	if window && runtime.GOOS == "windows" && root == dataDir() { // the file that was downloaded
		if !installLock() {
			return
		}
		installSelf(port)
	}
	launcher.LetFront()
	if !singleInstance(port, autoPlay) {
		return
	}
	if autoPlay {
		if msg, ok := panel.RemotePlay(port); ok {
			fmt.Println(msg)
			panel.RemoteFront(port)
			return
		}
	} else if window && panel.Running(port) {
		panel.RemoteFront(port)
		return
	}
	exe, _ := os.Executable()
	if setup.Installed(root) { // it may have just been updated
		assets.Refresh(root)
		os.RemoveAll(filepath.Join(root, "atualizacao"))
	}
	unpack(root)
	p := &panel.Panel{Root: root, Exe: exe, KeepIn: keepIn(root), AutoPlay: autoPlay, Lang: launcher.Language, Say: launcher.Translate}
	cleanRemovers() // of an earlier removal, which cannot delete itself
	if !window {
		p.Prepare()
		fmt.Fprintln(os.Stderr, p.Serve(port))
		os.Exit(1)
	}
	p.Front, p.Quit = launcher.Focus, launcher.Quit
	p.Prepare()
	go p.Serve(port) // if something else has the port, only "open it twice" stops working
	err := launcher.Run(launcher.Host{Do: p.Do, Logo: panel.Logo})
	spoken = p.Language()
	if err != nil {
		launcher.Alert(say("O RE:NASCIDO não conseguiu abrir a janela.") + "\n\n" + err.Error())
		os.Exit(1)
	}
	if p.Removed() {
		leave(exe, root)
	}
}

// install is "setup" (one-click install) and "uninstall". It returns the exit code.
func install(undo bool, args []string) int {
	game, choice := "", ""
	for i := 0; i < len(args); i++ {
		if (args[i] == "--game" || args[i] == "--achievements") && i+1 < len(args) {
			if args[i] == "--game" {
				game = args[i+1]
			} else {
				choice = args[i+1]
			}
			i++
		} else {
			usage()
		}
	}
	root := findRoot()
	setTrackerGame(game)
	if undo {
		lines, err := setup.Uninstall(game, tracker.GameRunning())
		for _, l := range lines {
			fmt.Println(l)
		}
		if err != nil {
			fmt.Println("\nNot finished:", err)
			return 1
		}
		fmt.Printf("\nUninstalled. To remove everything, delete %s\n(a Steam launch option set by hand is still there).\n", root)
		return 0
	}
	if choice != "" && choice != "block" && choice != "allow" {
		usage()
	}
	if choice == "" {
		fmt.Println("Steam achievements: playing offline against bots can unlock Re:Verse achievements on your Steam profile.")
		fmt.Println("  B = block them while this is installed (the game's steam_api64.dll gets a wrapper; uninstall undoes it)")
		fmt.Println("  A = allow them (the game's files are not touched)")
		in := bufio.NewReader(os.Stdin)
		for choice == "" {
			fmt.Print("Block or allow? [B/A]: ")
			line, err := in.ReadString('\n')
			switch strings.ToLower(strings.TrimSpace(line)) {
			case "b", "block":
				choice = "block"
			case "a", "allow":
				choice = "allow"
			}
			if err != nil && choice == "" {
				fmt.Println("\nNo answer - nothing was changed. Run setup again, or: RE-Nascido setup --achievements block|allow")
				return 1
			}
		}
		fmt.Println()
	}
	exe, _ := os.Executable()
	unpack(root)
	lines, err := setup.Install(exe, keepIn(root), game, choice == "block", tracker.GameRunning())
	for _, l := range lines {
		fmt.Println(l)
	}
	if err != nil {
		fmt.Println("\nNot finished:", err)
		return 1
	}
	fmt.Printf("\nDone. Double-click \"%s\" on your desktop to play: it starts the server and the game.\n", setup.ShortcutName)
	fmt.Println("Then search for a public match in the game; the bots fill the lobby.")
	return 0
}

func serve(args []string) {
	root := findRoot()
	nbots, players, fill := 0, 2, 15
	var ports []int
	listen, tu := "", httpapi.DefaultTU
	friends := map[string]bool{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		val := func() string {
			if i+1 >= len(args) {
				usage()
			}
			i++
			return args[i]
		}
		num := func() int {
			n, err := strconv.Atoi(val())
			if err != nil {
				usage()
			}
			return n
		}
		switch a {
		case "--bots":
			nbots = num()
		case "--players":
			players = num()
		case "--fill-wait":
			fill = num()
		case "--root":
			root = val()
		case "--listen":
			listen = listenAddr(val())
		case "--friend":
			ip := listenAddr(val())
			if ip == "" {
				usage()
			}
			friends[ip] = true
		case "--tu":
			tu = val()
			if tu == "none" {
				tu = ""
			}
			if !httpapi.ValidTU(tu) {
				fmt.Fprintf(os.Stderr, "--tu: %q is not \"none\" or one of %v\n", tu, httpapi.PatchTypes)
				os.Exit(2)
			}
		default:
			n, err := strconv.Atoi(a)
			if err != nil {
				usage()
			}
			ports = append(ports, n)
		}
	}
	if len(ports) == 0 {
		ports = []int{5080}
	}
	if (listen != "") != (len(friends) > 0) {
		fmt.Fprintln(os.Stderr, "--listen and --friend go together: the server only opens for people named one by one")
		os.Exit(2)
	}
	unpack(root)
	if nav := paths.Root(root).Nav(); nbots > 0 && !navmake.Ready(nav) {
		game, err := setup.GameDir()
		if err == nil {
			err = navmake.Make(filepath.Join(game, "re_chunk_000.pak"), nav)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "the bots have no maps to walk on:", err)
		}
	}
	if _, err := server.Start(server.Options{Root: root, Ports: ports, Bots: nbots, Players: players, FillWait: fill, TU: tu,
		Listen: listen, Allow: func(ip net.IP) bool { return friends[ip.String()] }}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	select {}
}
