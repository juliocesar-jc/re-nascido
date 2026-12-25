package launcher

import (
	"fmt"
	"os/exec"
	"strings"
)

// The buttons that do something. The rules (when to ask, what comes first) are here; the work is in internal/panel.

// sure asks first when the player is in a match, which the action would end.
func (u *ui) sure(question string, f func()) {
	if u.st.InMatch {
		u.ask(u.tr(question), f)
		return
	}
	f()
}

func (u *ui) noGame() bool {
	if u.st.Setup.Game != "" {
		return false
	}
	_, detail, _, _ := u.state()
	u.box = &dialog{text: u.tr("st_not_found") + "\n\n" + detail, labels: []string{u.tr("bt_open_game"), u.tr("pr_back")},
		acts: []func(){func() { u.open("options", tabGame) }, nil}, since: u.t}
	return true
}

func (u *ui) playBots() {
	if u.noGame() {
		return
	}
	play := func() { u.do("play", u.set.body(), "", nil) }
	switch {
	case u.st.Online:
		u.ask(u.tr("confirm_friends"), func() {
			u.do("stop", nil, "", func(r map[string]any) {
				if u.answer(r) {
					play()
				}
			})
		})
	case u.st.Server && !u.st.Game && (u.saveAt > 0 || u.st.RestartNeeded):
		u.do("restart", u.set.body(), "", func(r map[string]any) {
			if u.answer(r) {
				play()
			}
		})
	default:
		play()
	}
}

func (u *ui) playFriends() {
	switch {
	case u.noGame():
	case u.st.Online:
		u.do("play", u.set.body(), "", nil)
	case len(u.set.Friends) == 0:
		u.box = &dialog{text: u.tr("add_ip_first"), labels: []string{u.tr("bt_open_players"), u.tr("pr_back")},
			acts: []func(){func() { u.open("options", tabPlayers) }, nil}, since: u.t}
	case u.st.Radmin == "":
		u.tell(u.tr("radmin_no_vpn"))
	default:
		u.sure("confirm_online", func() {
			body := u.set.body()
			body["play"] = true
			u.do("online", body, u.tr("fw_wait"), nil)
		})
	}
}

func (u *ui) stopServer() {
	q := "confirm_stop"
	online := u.st.Online
	if online {
		q = "confirm_stop_online"
	}
	u.sure(q, func() {
		u.do("stop", nil, "", func(r map[string]any) {
			if u.answer(r) && online {
				u.note(u.tr("closed_friends"))
			}
		})
	})
}

func (u *ui) restart() {
	u.sure("confirm_restart", func() { u.do("restart", u.set.body(), "", nil) })
}

func (u *ui) join() {
	ip := radminIP(u.hostIP)
	if ip == "" {
		u.tell(u.tr("guest_no_ip"))
		return
	}
	u.do("join", map[string]any{"host_ip": ip, "port": 5080}, u.tr("guest_connecting"), nil)
}

func (u *ui) source(external, pick bool) {
	which := "steam"
	if external {
		which = "external"
	}
	wait := ""
	if external && (pick || u.st.Setup.Exe == "") {
		wait = u.tr("src_choose")
	}
	u.do("source", map[string]any{"source": which, "pick": pick}, wait, nil)
}

func (u *ui) copy(s string) {
	if s != "" && u.w.copyText(s) {
		u.note(u.tr("copied"))
	}
}

func (u *ui) address() string {
	ip := u.st.Radmin
	if p := u.st.Settings.Port; ip != "" && p != 0 && p != 5080 {
		ip = fmt.Sprintf("%s:%d", ip, p)
	}
	return ip
}

func (u *ui) steamOption() string {
	if u.st.Radmin == "" {
		return ""
	}
	return fmt.Sprintf("/Rebe/HjmUriStr:http://%s:%d", u.st.Radmin, max(u.st.Settings.Port, 1))
}

func (u *ui) invite() string {
	return strings.Join([]string{u.tr("inv_1"), "", u.tr("inv_2"), u.tr("inv_3"), u.tr("inv_4"), "", u.address(), "", u.tr("inv_5"), "", u.tr("inv_6")}, "\r\n")
}

func (u *ui) copyRoom() {
	s := u.tr("inv_room", u.st.Room)
	if a := u.address(); u.st.Online && a != "" {
		s += u.tr("inv_room_ip", a)
	}
	u.copy(s)
}

func (u *ui) test() {
	u.do("check", nil, u.tr("wait"), func(r map[string]any) {
		var a struct {
			Error   string
			Results []struct{ Name, State, Text string }
		}
		if decode(r, &a) != nil || a.Error != "" || len(a.Results) == 0 {
			u.tell(u.tr("test_fail") + "\n" + u.backend(a.Error))
			return
		}
		var lines []readLine
		bad, warn := 0, 0
		for _, x := range a.Results {
			lines = append(lines, readLine{x.State, u.backend(x.Name), u.backend(x.Text)})
			switch x.State {
			case "bad":
				bad++
			case "warn":
				warn++
			}
		}
		head := u.tr("test_ok")
		if bad > 0 {
			head = u.count(bad, "test_bad_1", "test_bads")
		} else if warn > 0 {
			head = u.count(warn, "test_warn_1", "test_warns")
		}
		u.read(head, lines)
	})
}

func (u *ui) log() {
	var lines []readLine
	for _, e := range u.st.Events {
		lines = append(lines, readLine{text: e})
	}
	if len(lines) == 0 {
		lines = []readLine{{text: u.tr("nothing_yet")}}
	}
	u.read(u.tr("sum_tech_log"), append(lines, readLine{text: "Config: " + u.st.Root}))
}

// read shows a page that is only text.
func (u *ui) read(head string, lines []readLine) {
	u.goTo(func() { u.back, u.page, u.head, u.lines, u.scroll = u.page, "read", head, lines, 0 })
}

func (u *ui) maxAccount(on bool) {
	switch {
	case u.st.Game:
		u.tell(u.tr("close_game"))
	case on && u.st.Setup.External:
		u.ask(u.tr("confirm_max"), func() { u.do("maxon", nil, "", u.long) })
	case on:
		u.ask(u.tr("confirm_max_steam"), func() { u.do("maxon", nil, "", u.long) })
	default:
		u.ask(u.tr("confirm_max_off"), func() { u.do("maxoff", nil, "", nil) })
	}
}

// long shows an answer that is too long for a note.
func (u *ui) long(r map[string]any) {
	if m, _ := r["msg"].(string); m != "" {
		u.tell(u.backend(m))
		return
	}
	u.answer(r)
}

func (u *ui) shortcut(on bool) {
	act, body, done := "setup", map[string]any{"block": false}, "shortcut_created"
	if !on {
		act, body, done = "uninstall", nil, "shortcut_removed"
	}
	u.do(act, body, "", func(r map[string]any) {
		if u.answer(r) {
			u.note(u.tr(done))
		}
	})
}

func (u *ui) firewall() {
	go func() {
		r := u.h.Do("firewall", nil)
		u.post(func() { decode(r, &u.fw) })
	}()
}

func (u *ui) clearFirewall() {
	u.do("clearfw", nil, u.tr("fw_wait"), func(r map[string]any) {
		u.answer(r)
		u.firewall()
	})
}

func (u *ui) steamInstall() {
	exec.Command("rundll32", "url.dll,FileProtocolHandler", "steam://install/1236300").Start()
}
