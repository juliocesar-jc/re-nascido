package launcher

import (
	"os/exec"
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
		acts: []func(){func() { u.openFrom("", tabGame) }, nil}, since: u.t}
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

// playFriends opens the server to the network, and the game with it.
func (u *ui) playFriends() {
	switch {
	case u.noGame():
	case u.st.Online:
		u.do("play", u.set.body(), "", nil)
	default:
		u.sure("confirm_online", func() {
			body := u.set.body()
			body["play"] = true
			u.do("online", body, u.tr("fw_wait"), nil)
		})
	}
}

func (u *ui) reply(q request, yes bool) {
	u.do("reply", map[string]any{"id": q.ID, "yes": yes}, "", func(r map[string]any) {
		if u.answer(r) && yes {
			u.note(u.tr("accepted", q.Name))
		}
	})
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

func (u *ui) source(external, pick bool) {
	which := "steam"
	if external {
		which = "external"
	}
	wait := ""
	if external && (pick || u.st.Setup.Exe == "") {
		wait = u.tr("src_choose")
	}
	u.do("source", map[string]any{"source": which, "pick": pick}, wait, func(r map[string]any) {
		u.answer(r)
		if external && u.st.Setup.External { // the folder is the next thing to see to
			u.choosen("folder")
			u.reveal = true
		}
	})
}

func (u *ui) copy(s string) {
	if s != "" && u.w.copyText(s) {
		u.note(u.tr("copied"))
	}
}

// copyRoom copies the password and nothing else, so that it can be pasted anywhere.
func (u *ui) copyRoom() { u.copy(u.st.Room) }

type results struct {
	Error   string
	Results []struct{ Name, State, Text string }
}

func (u *ui) test() {
	u.do("check", nil, u.tr("wait"), func(r map[string]any) {
		var a results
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

// explain queues a test for when the game did not open or closed at once, and shows only what is wrong.
func (u *ui) explain() {
	u.explainPending = true
	u.tryExplain()
}

func (u *ui) tryExplain() {
	if !u.explainPending || u.box != nil || u.busy || u.edit != "" || u.leave > 0 {
		return
	}
	u.explainPending = false
	what, hint := "st_not_opened", "dt_failed_steam"
	if u.st.Launching == "closed" {
		what = "st_closed"
	}
	if u.st.Setup.External {
		hint = "dt_failed_ext"
	}
	u.do("check", nil, u.tr("explaining"), func(r map[string]any) {
		var a results
		decode(r, &a)
		var lines []readLine
		for _, x := range a.Results {
			if x.State != "ok" && x.Name != "Rede" { // a match opens without a network
				lines = append(lines, readLine{x.State, u.backend(x.Name), u.backend(x.Text)})
			}
		}
		if len(lines) == 0 {
			u.tell(u.tr(what) + "\n\n" + u.tr(hint))
			return
		}
		u.read(u.tr(what), append(lines, readLine{text: u.tr(hint)}))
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
	from := u.page
	if from == "read" { // a newer read replaces the page; keep the original Back target
		from = u.back
	}
	u.goTo(func() { u.back, u.page, u.head, u.lines, u.scroll = from, "read", head, lines, 0 })
}

// about shows what the project is, as the README tells it.
func (u *ui) about() {
	var lines []readLine
	for _, k := range []string{"about_what", "about_play", "about_origin", "about_legal", "about_link"} {
		lines = append(lines, readLine{text: u.tr(k)})
	}
	u.read(u.tr("about_head"), lines)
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
	done := "shortcut_created"
	if !on {
		done = "shortcut_removed"
	}
	u.do("shortcuts", map[string]any{"on": on}, "", func(r map[string]any) {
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
	exec.Command(systemExe("rundll32.exe"), "url.dll,FileProtocolHandler", "steam://install/1236300").Start()
}

// update leaves as soon as the new version is open: it waits for this one to close.
func (u *ui) update() { u.flushSave(); u.do("update", nil, u.tr("updating"), u.done) }

func (u *ui) done(r map[string]any) {
	if u.answer(r) {
		u.w.quit = true
	}
}

func (u *ui) checkUpdate() {
	u.do("checkupdate", nil, "", func(r map[string]any) {
		if !u.answer(r) {
			return
		}
		if u.offered = false; u.st.Update == "" {
			u.tell(u.tr("up_to_date"))
			return
		}
		u.offer()
	})
}

func (u *ui) remove() { u.flushSave(); u.do("remove", nil, u.tr("fw_wait"), u.done) }

func (u *ui) look(on bool) {
	set := func() { u.do("visual", map[string]any{"on": on}, u.tr("preparing"), nil) }
	if on {
		set()
		return
	}
	u.ask(u.tr("confirm_look_off"), set)
}
