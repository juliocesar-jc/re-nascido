package achievements

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Steam takes a program that talks to it for the game until that program closes. So the talking is done by a second,
// short-lived copy of this one ("achievements" as its first argument), and the launcher only reads what it answers.

const (
	appID     = "1236300"
	Argument  = "achievements" // first argument of the short-lived copy
	steamFile = "steam_api64.dll"
	patience  = 12 * time.Second
)

// Steam is the player's profile, through the library that came with the game in Dir.
type Steam struct {
	Exe string // this program
	Dir string // the game folder, as Steam says
}

type reply struct {
	Error string  `json:"error,omitempty"`
	List  []State `json:"list,omitempty"`
}

func (s Steam) run(args ...string) ([]State, error) {
	cmd := exec.Command(s.Exe, append([]string{Argument, s.Dir}, args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	cmd.Env = append(os.Environ(), "SteamAppId="+appID, "SteamGameId="+appID)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	late := time.AfterFunc(2*patience, func() { cmd.Process.Kill() })
	defer late.Stop()
	b, _ := io.ReadAll(io.LimitReader(out, 1<<20))
	cmd.Wait()
	var r reply
	if i := strings.LastIndex(strings.TrimSpace(string(b)), "\n"); json.Unmarshal(b[i+1:], &r) != nil { // the library may write lines of its own
		return nil, errors.New("a Steam não respondeu")
	}
	if r.Error != "" {
		return nil, errors.New(r.Error)
	}
	return r.List, nil
}

// List asks Steam for the achievements.
func (s Steam) List() ([]State, error) { return s.run() }

// Set changes the ones in want and returns the list after that.
func (s Steam) Set(want map[string]bool) ([]State, error) {
	var args []string
	for id, on := range want {
		if !Known(id) {
			return nil, errors.New("unknown achievement")
		}
		args = append(args, map[bool]string{true: "+", false: "-"}[on]+id)
	}
	return s.run(args...)
}

// Helper is the short-lived copy: args are the game folder and the changes ("+3" gives, "-3" takes back).
func Helper(args []string, out io.Writer) int {
	var r reply
	if len(args) == 0 {
		r.Error = "no game folder"
	} else if list, err := talk(args[0], args[1:]); err != nil {
		r.Error = err.Error()
	} else {
		r.List = list
	}
	b, _ := json.Marshal(r)
	fmt.Fprintf(out, "\n%s\n", b)
	if r.Error != "" {
		return 1
	}
	return 0
}

// call runs a function of the library. What args point at must not move meanwhile, which the directive sees to.
//
//go:uintptrescapes
func call(lib *syscall.DLL, missing *string, name string, args ...uintptr) uintptr {
	p, err := lib.FindProc(name)
	if err != nil {
		*missing = name
		return 0
	}
	r, _, _ := p.Call(args...)
	return r
}

func talk(dir string, changes []string) ([]State, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, c := range changes {
		if len(c) < 2 || c[0] != '+' && c[0] != '-' || !Known(c[1:]) {
			return nil, errors.New("unknown achievement")
		}
	}
	lib, err := syscall.LoadDLL(filepath.Join(dir, steamFile))
	if err != nil {
		return nil, errors.New("não achei a parte da Steam na pasta do jogo")
	}
	missing := ""
	yes := func(r uintptr) bool { return byte(r) != 0 } // a C++ bool only fills the lowest byte
	if !yes(call(lib, &missing, "SteamAPI_Init")) {
		if missing != "" {
			return nil, errors.New("a versão do jogo na Steam mudou, e não sei falar com ela")
		}
		return nil, errors.New("abra a Steam e entre na sua conta primeiro")
	}
	defer call(lib, &missing, "SteamAPI_Shutdown")
	var stats uintptr
	for _, v := range []string{"SteamAPI_SteamUserStats_v011", "SteamAPI_SteamUserStats_v012", "SteamAPI_SteamUserStats_v013"} {
		if p, err := lib.FindProc(v); err == nil {
			if stats, _, _ = p.Call(); stats != 0 {
				break
			}
		}
	}
	if stats == 0 { // the way the game itself does it
		user := call(lib, &missing, "SteamAPI_GetHSteamUser")
		name := append([]byte("STEAMUSERSTATS_INTERFACE_VERSION011"), 0)
		stats = call(lib, &missing, "SteamInternal_FindOrCreateUserInterface", user, uintptr(unsafe.Pointer(&name[0])))
	}
	if stats == 0 {
		return nil, errors.New("a versão do jogo na Steam mudou, e não sei falar com ela")
	}
	if p, err := lib.FindProc("SteamAPI_ISteamUserStats_RequestCurrentStats"); err == nil { // newer libraries do it alone
		p.Call(stats)
	}
	read := func() (list []State, ok bool) {
		for i := 1; i <= Count; i++ {
			s := State{ID: fmt.Sprint(i)}
			name := append([]byte(s.ID), 0)
			var got [8]byte
			var when uint32
			if !yes(call(lib, &missing, "SteamAPI_ISteamUserStats_GetAchievementAndUnlockTime", stats, uintptr(unsafe.Pointer(&name[0])),
				uintptr(unsafe.Pointer(&got[0])), uintptr(unsafe.Pointer(&when)))) {
				return nil, false
			}
			if s.Earned = got[0] != 0; s.Earned {
				s.When = int64(when)
			}
			list = append(list, s)
		}
		return list, true
	}
	pump := func(until time.Duration, done func() bool) bool {
		for end := time.Now().Add(until); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			call(lib, &missing, "SteamAPI_RunCallbacks")
			if done() {
				return true
			}
		}
		return false
	}
	var list []State
	if !pump(patience, func() (ok bool) { list, ok = read(); return ok }) {
		if missing != "" {
			return nil, errors.New("a versão do jogo na Steam mudou, e não sei falar com ela")
		}
		return nil, errors.New("a Steam não mandou as suas conquistas; veja se ela está conectada e se o jogo é desta conta")
	}
	if len(changes) == 0 {
		return list, nil
	}
	for _, c := range changes {
		do := "SteamAPI_ISteamUserStats_SetAchievement"
		if c[0] == '-' {
			do = "SteamAPI_ISteamUserStats_ClearAchievement"
		}
		name := append([]byte(c[1:]), 0)
		if !yes(call(lib, &missing, do, stats, uintptr(unsafe.Pointer(&name[0])))) {
			return nil, errors.New("a Steam não aceitou a mudança")
		}
	}
	if !yes(call(lib, &missing, "SteamAPI_ISteamUserStats_StoreStats", stats)) {
		return nil, errors.New("a Steam não aceitou a mudança")
	}
	pump(2*time.Second, func() bool { return false }) // time for it to reach the profile
	if list, ok := read(); ok {
		return list, nil
	}
	return nil, errors.New("a Steam não respondeu")
}
