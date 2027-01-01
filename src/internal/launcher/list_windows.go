package launcher

import (
	"fmt"
	"slices"
	"strconv"

	"renascido/internal/canvas"
	"renascido/internal/listing"
	"renascido/internal/panel"
	"renascido/internal/sfx"
)

// The page with the table of servers: search, code, filters, order and the lines. Only the lines on the screen are
// drawn, however many there are.

// The parts of the page, from the top. The arrows go from one to the next.
const (
	zoneTop    = iota // the fields and buttons
	zoneChips         // the filters
	zoneOrder         // the titles of the columns
	zoneList          // the servers
	topFind    = 0
	topCode    = 1
	topWays    = 2
	topPlay    = 3
	lineHeight = 40.0
)

type table struct {
	tableView
	find, code *field
	zone       int
	top4       int     // of the fields and buttons
	col        int     // of the titles
	sel        string  // id of the server
	at         int     // where it was, for when it goes away
	top        int     // the first line that shows
	rows       int     // lines that fit
	shown      []entry // as drawn last
}

func newTable() table {
	return table{find: newField(40, false), code: newField(1024, false), zone: zoneList, col: colSeats}
}

// lines are the servers to show now, and which of them is chosen (-1 = there is none).
func (u *ui) serverLines() ([]entry, int) {
	b := &u.table
	b.tableView.find = b.find.Text()
	l := b.pick(u.sight.entries(u.st.Hosts))
	i := slices.IndexFunc(l, func(e entry) bool { return e.id == b.sel })
	if i < 0 && len(l) > 0 { // it left: the one that took its place
		i = min(b.at, len(l)-1)
		if b.sel == "" {
			i = 0
		}
	}
	if i >= 0 {
		b.sel, b.at = l[i].id, i
	}
	return l, i
}

func (u *ui) openList(field int) {
	u.goTo(func() {
		u.page, u.tabAt, u.scroll = "join", u.t, 0
		u.table.zone, u.table.top = zoneList, 0
		if field >= 0 {
			u.table.zone, u.table.top4 = zoneTop, field
		}
		if u.readAt = u.t; true {
			u.refresh()
		}
	})
}

func (u *ui) chip(n int) {
	n = (n + chips) % chips
	if n != u.table.chip {
		u.table.chip, u.table.top, u.table.sel = n, 0, ""
		u.cue(sfx.Tab)
		u.habit()
	}
}

// order puts the table in the order of a column; again, the other way around; a third time, back to the usual one.
func (u *ui) order(col int) {
	b := &u.table
	letters := col == colName || col == colHost || col == colRegion || col == colDoor // these begin with the first
	switch {
	case b.sort != col:
		b.sort, b.up = col, letters
	case b.up == letters:
		b.up = !b.up
	default:
		b.sort, b.up = colNone, false
	}
	u.cue(sfx.Turn)
	u.habit()
}

func (u *ui) star(e entry) {
	if e.id == "" {
		return
	}
	u.cue(sfx.Turn)
	u.run("star "+e.id, func() error { u.p.FavoritePlace(e.id, e.host, e.name, !e.star); return nil }, nil)
}

// playNow goes to the server with more people that is open to all and has a seat.
func (u *ui) playNow() {
	if e, ok := best(u.sight.entries(u.st.Hosts)); ok {
		u.joinEntry(e)
		return
	}
	u.cue(sfx.Error)
	if u.sight.list.Loading {
		u.note(u.tr("tb_loading"))
		return
	}
	why := "tb_no_free"
	switch all := u.sight.entries(u.st.Hosts); {
	case slices.ContainsFunc(all, func(e entry) bool { return !e.closed && !e.other && !e.full() }):
	case u.sight.list.Trouble != "" && u.sight.list.Trouble != panel.ListEmpty && len(u.sight.list.Servers) == 0:
		why = "tb_no_free_list"
	case slices.ContainsFunc(all, func(e entry) bool { return !e.closed && !e.other }):
		why = "tb_all_full"
	default:
		why = "tb_no_free_none"
	}
	u.box = &dialog{text: u.tr(why), labels: []string{u.tr("mn_host"), u.tr("pr_back")}, acts: []func(){func() { u.enter("host", "open") }, nil}, since: u.t}
}

func (u *ui) listKey(k int) {
	b := &u.table
	l, at := u.serverLines()
	if at < 0 && b.zone == zoneList {
		b.zone = zoneTop
	}
	move := func(v *int, d, n int) {
		if to := max(0, min(*v+d, n-1)); to != *v {
			*v, u.selAt = to, u.t
			u.cue(sfx.Move)
		}
	}
	zone := func(d int) {
		to := b.zone + d
		if to == zoneList && at < 0 {
			return
		}
		move(&b.zone, to-b.zone, zoneList+1)
	}
	side := map[int]int{keyLeft: -1, keyRight: 1}[k]
	switch k {
	case keyPrev:
		u.chip(b.chip - 1)
		return
	case keyNext:
		u.chip(b.chip + 1)
		return
	case keyStar:
		if b.zone == zoneList && at >= 0 {
			u.star(l[at])
		}
		return
	case keyBack:
		u.cue(sfx.Back)
		if b.find.Len() > 0 {
			b.find.Clear()
			return
		}
		u.goTo(func() { u.page, u.menuAt = "", u.t })
		return
	}
	switch b.zone {
	case zoneTop:
		switch {
		case side != 0:
			move(&b.top4, side, 4)
		case k == keyDown:
			zone(1)
		case k == keyOK:
			u.useTop(b.top4)
		}
	case zoneChips:
		switch {
		case side != 0:
			u.chip(max(0, min(b.chip+side, chips-1)))
		case k == keyUp:
			zone(-1)
		case k == keyDown:
			zone(1)
		}
	case zoneOrder:
		c := u.columns()
		i := max(0, slices.IndexFunc(c, func(c column) bool { return c.id == b.col }))
		switch {
		case side != 0:
			move(&i, side, len(c))
			b.col = c[i].id
		case k == keyUp:
			zone(-1)
		case k == keyDown:
			zone(1)
		case k == keyOK:
			u.order(c[i].id)
		}
	case zoneList:
		switch k {
		case keyUp:
			if at == 0 {
				zone(-1)
				return
			}
			u.chooseLine(l, at-1)
		case keyDown:
			u.chooseLine(l, at+1)
		case keyLeft: // a screen at a time
			u.chooseLine(l, at-max(1, b.rows-1))
		case keyRight:
			u.chooseLine(l, at+max(1, b.rows-1))
		case keyOK:
			u.cue(sfx.Select)
			u.joinEntry(l[at])
		}
	}
}

func (u *ui) useTop(i int) {
	u.cue(sfx.Select)
	switch i {
	case topFind:
		u.writing(u.table.find)
	case topCode:
		u.writing(u.table.code)
	case topWays:
		u.enter("ways", "")
	case topPlay:
		u.playNow()
	}
}

func (u *ui) chooseLine(l []entry, i int) {
	b := &u.table
	if i = max(0, min(i, len(l)-1)); i < 0 || l[i].id == b.sel {
		return
	}
	b.sel, b.at, u.selAt = l[i].id, i, u.t
	if i < b.top {
		b.top = i
	} else if b.rows > 0 && i >= b.top+b.rows {
		b.top = i - b.rows + 1
	}
	u.cue(sfx.Move)
}

type column struct {
	id int
	x  float64
	w  float64
	t  string
}

// columns are those that fit: with the chat open the table has half of the page.
func (u *ui) columns() []column {
	x, w := u.margin(), u.tableWidth()
	parts := []struct {
		id    int
		w     float64
		title string
	}{{colName, .325, "col_name"}, {colHost, .155, "col_host"}, {colRegion, .13, "col_region"}, {colSeats, .085, "col_seats"}, {colState, .125, "col_state"}, {colDoor, .09, "col_door"}}
	left := 40.0
	if w < 760 {
		parts = append(parts[:0], parts[0], parts[3], parts[5])
		parts[0].w, parts[1].w, parts[2].w = .48, .15, .16
	}
	var r []column
	for _, p := range parts {
		r = append(r, column{p.id, x + left, w*p.w - 12, u.tr(p.title)})
		left += w * p.w
	}
	return r
}

func (u *ui) tableWidth() float64 {
	w := u.c.W - 2*u.margin()
	if u.chatOpen() {
		x, _, _, _ := u.dockAt()
		return x - u.margin() - 26
	}
	return w
}

func (u *ui) drawList() {
	c, b, s := u.c, &u.table, u.sight
	lx := u.drawPageHead(u.tr("mn_join"))
	l, at := u.serverLines()
	b.shown = l
	if at < 0 && b.zone == zoneList {
		b.zone = zoneTop
	}
	in := canvas.Ease((u.t - u.tabAt) / .25)
	fade := c.Fade
	c.Fade = fade * in
	full := c.W - 2*lx
	f, bold, small := u.font("sans", 16, false), u.font("sans", 16, true), u.font("sans", 14, false)

	// the fields and the two buttons
	const y0 = 116.0
	at4 := func(i int) bool { return b.zone == zoneTop && b.top4 == i }
	fw := full * .345
	codeW, waysW, playW := full*.255, full*.175, full*.18
	gap := (full - fw - codeW - waysW - playW) / 3
	x := lx
	for i, w := range []float64{fw, codeW, waysW, playW} {
		r := canvas.Box(x, y0, w, 42)
		pointer := pointHand
		switch i {
		case topFind, topCode:
			fd, hint := b.find, "tb_find"
			if i == topCode {
				fd, hint = b.code, "tb_code"
			}
			pointer = pointText
			u.drawField(fd, r, u.tr(hint), at4(i))
		case topWays:
			if at4(i) {
				u.kit.FocusRow(r)
			} else {
				c.Outline(r, canvas.Grey(1).Alpha(map[bool]float64{true: .5, false: .28}[u.over(r)]), 1)
			}
			c.Text(small, c.Fit(small, u.tr("tb_ways"), w-16), x+w/2, y0+21, canvas.Grey(.85), canvas.Centre)
		case topPlay:
			c.Fill(r, canvas.Grey(map[bool]float64{true: 1, false: .84}[at4(i) || u.over(r)]))
			if at4(i) {
				c.Outline(r.Grow(3), canvas.Grey(1).Alpha(.7), 1.3)
			}
			c.Text(bold, c.Fit(bold, u.tr("tb_play"), w-16), x+w/2, y0+21, canvas.Grey(.04), canvas.Centre)
		}
		u.touch(hit{r: r, pointer: pointer, click: func() {
			b.zone, b.top4 = zoneTop, i
			u.useTop(i)
		}})
		x += w + gap
	}

	// the filters
	names := []string{"chip_all", "chip_seat", "chip_open", "chip_star", "chip_recent", "chip_friend", "chip_near"}
	need, pad := 0.0, 28.0
	for _, n := range names {
		need += c.Width(small, u.tr(n))
	}
	pad = min(pad, (full-need-8*float64(len(names)-1)-60)/float64(len(names)))
	x = lx
	for i, n := range names {
		t := u.tr(n)
		w := c.Width(small, t) + pad
		r := canvas.Box(x, y0+54, w, 30)
		on := i == b.chip
		if on {
			c.Fill(r, canvas.Grey(.24))
		}
		if on && b.zone == zoneChips {
			c.Outline(r.Grow(1), canvas.Grey(1), 1.6)
		}
		c.Outline(r, canvas.Grey(1).Alpha(map[bool]float64{true: .6, false: .2}[on]), 1)
		c.Text(small, t, x+w/2, y0+69, canvas.Grey(map[bool]float64{true: 1, false: .65}[on || u.over(r)]), canvas.Centre)
		u.touch(hit{r: r, pointer: pointHand, click: func() { b.zone = zoneChips; u.chip(i) }})
		x += w + 8
	}
	if x+u.kit.CapWidth(keyPrev)+u.kit.CapWidth(keyNext)+8 < lx+full {
		x += 4
		x += u.kit.Cap(keyPrev, x, y0+69) + 5
		u.kit.Cap(keyNext, x, y0+69)
	}

	// the titles of the columns
	w, foot := u.tableWidth(), c.H-60
	head := y0 + 108
	columns := u.columns()
	for _, k := range columns {
		t := k.t
		if b.sort == k.id {
			t += map[bool]string{true: " ▴", false: " ▾"}[b.up]
		}
		r := canvas.Box(k.x-6, head-14, k.w+6, 28)
		on := b.zone == zoneOrder && b.col == k.id
		if on {
			c.Outline(canvas.Box(k.x-6, head-13, min(k.w+6, c.Width(small, t)+12), 25), canvas.Grey(1).Alpha(.8), 1.2)
		}
		ink := .5
		if on || b.sort == k.id || u.over(r) {
			ink = .9
		}
		c.Text(small, c.Fit(small, t, k.w), k.x, head, canvas.Grey(ink), canvas.Left)
		u.touch(hit{r: r, pointer: pointHand, click: func() { b.zone, b.col = zoneOrder, k.id; u.order(k.id) }})
	}
	c.Line(lx, head+15, lx+w, head+15, canvas.Grey(.22), 1)

	// the servers
	top := head + 16
	end := foot - 26
	b.rows = max(1, int((end-top)/lineHeight))
	b.top = max(0, min(b.top, len(l)-b.rows))
	if len(l) == 0 {
		u.drawNoServers(lx, top, w, end)
	}
	for n := 0; n < b.rows && b.top+n < len(l); n++ {
		u.drawLine(l, b.top+n, columns, lx, top+float64(n)*lineHeight, w, f, bold, small)
	}
	if len(l) > b.rows { // where in the list we are
		x, room := lx+w+9, float64(b.rows)*lineHeight
		c.Line(x, top, x, top+room, canvas.Grey(.29), 1.2)
		h := max(18, room*float64(b.rows)/float64(len(l)))
		c.Fill(canvas.Box(x-2, top+(room-h)*float64(b.top)/float64(len(l)-b.rows), 4, h), canvas.Grey(.51))
	}
	u.touch(hit{r: canvas.Box(lx, top, w, end-top), wheel: func(n float64) { b.top = max(0, min(b.top-int(n*3), len(l)-b.rows)) }})

	// what the list is made of, and how old it is
	open, seats := 0, 0
	for _, e := range s.entries(u.st.Hosts) {
		if !e.closed {
			if open++; !e.full() && !e.other {
				seats++
			}
		}
	}
	left := u.count(open, "tb_count_1", "tb_count") + " · " + u.tr("tb_seats", strconv.Itoa(seats))
	if len(s.list.Servers) == 0 && (s.list.Trouble != "" || s.list.At.IsZero()) { // what there is comes from this network
		switch {
		case open > 0:
			left = u.count(open, "tb_near_1", "tb_near_n")
		case s.list.Trouble != "" && s.list.Trouble != panel.ListEmpty:
			left = u.tr("tb_no_list")
		default:
			left = ""
		}
	} else if b.find.Len() > 0 || b.chip != chipAll {
		left = u.tr("tb_some", strconv.Itoa(len(l)), strconv.Itoa(open))
	}
	c.Text(small, left, lx, foot-6, canvas.Grey(.55), canvas.Left)
	right := u.age()
	rw := c.Width(small, right)
	rr := canvas.Box(lx+w-rw-10, foot-20, rw+20, 28)
	k := canvas.Grey(map[bool]float64{true: 1, false: .55}[u.over(rr)])
	if s.list.Trouble != "" && s.list.Trouble != panel.ListEmpty && !s.list.Loading {
		k = amber
	}
	c.Text(small, right, lx+w, foot-6, k, canvas.Right)
	u.touch(hit{r: rr, pointer: pointHand, click: u.refreshNow})
	c.Fade = fade
}

func (u *ui) refreshNow() {
	if !u.sight.list.Loading {
		u.cue(sfx.Turn)
		u.refresh()
	}
}

// age says when the list was read.
func (u *ui) age() string {
	l := u.sight.list
	reload := canvas.Marks("{reload} ") + u.tr("pr_reload")
	key := " · " + reload
	switch {
	case l.Loading:
		return u.tr("tb_reading")
	case l.Trouble == panel.ListSpoiled:
		return u.tr("tb_spoiled") + key
	case l.Trouble != "" && l.Trouble != panel.ListEmpty: // an empty list did answer
		return u.tr("tb_offline") + key
	case l.At.IsZero():
		return reload
	}
	if n := int(u.now().Sub(l.At).Minutes()); n >= 1 {
		return u.tr("tb_age", strconv.Itoa(n)) + key
	}
	return u.tr("tb_fresh") + key
}

// drawNoServers says why there is nothing in the table, and what can be done.
func (u *ui) drawNoServers(x, y, w, end float64) {
	c, l := u.c, u.sight.list
	head, text, wait := "tb_none", "tb_none_text", false
	switch {
	case u.table.find.Len() > 0 || u.table.chip != chipAll:
		head, text = "tb_filtered", "tb_filtered_text"
		if u.table.chip == chipNear {
			text = "tb_near_text"
		}
	case l.Loading || l.At.IsZero() && l.Trouble == "":
		head, text, wait = "tb_loading", "tb_loading_text", true
	case l.Trouble == panel.ListOffline:
		head, text = "tb_offline", "tb_offline_text"
	case l.Trouble == panel.ListSpoiled:
		head, text = "tb_spoiled", "tb_spoiled_text"
	}
	mid := y + (end-y)*.36
	c.Text(u.font("sans", 21, true), u.tr(head), x+w/2, mid, canvas.Grey(.92), canvas.Centre)
	h := c.Para(u.font("sans", 16, false), u.tr(text), x+w/2-min(w-40, 620)/2, mid+20, min(w-40, 620), canvas.Grey(.65), canvas.Centre)
	if wait {
		u.kit.Dots(x+w/2, mid+h+42)
	}
}

func (u *ui) drawLine(l []entry, i int, columns []column, x, y, w float64, f, bold, small canvas.Face) {
	c, b, e := u.c, &u.table, l[i]
	chosen := i == b.at && b.sel == e.id
	on := chosen && b.zone == zoneList && u.field == nil
	r := canvas.Box(x, y, w, lineHeight)
	k := canvas.Grey(.8)
	if on {
		u.kit.FocusRow(r)
		k = canvas.Grey(1)
	}
	if e.closed || e.other {
		k = canvas.Grey(.45)
	}
	mid := y + lineHeight/2
	u.touch(hit{r: r, pointer: pointHand, hover: func() {
		if u.field == nil && (b.sel != e.id || b.zone != zoneList) {
			b.zone, b.sel, b.at, u.selAt = zoneList, e.id, i, u.t
			u.cue(sfx.Move)
		}
	}, click: func() {
		u.writing(nil)
		b.zone, b.sel, b.at = zoneList, e.id, i
		u.cue(sfx.Select)
		u.joinEntry(e)
	}})
	sr := canvas.Box(x+4, y+4, 32, lineHeight-8)
	if e.star {
		c.Text(f, "★", x+13, mid, canvas.RGB(.95, .78, .35), canvas.Left)
	} else if chosen || u.over(sr) {
		c.Text(f, "☆", x+13, mid, canvas.Grey(map[bool]float64{true: .9, false: .4}[u.over(sr)]), canvas.Left)
	}
	u.touch(hit{r: sr, pointer: pointHand, click: func() { u.star(e) }})
	name := e.name
	if name == "" {
		name = u.tr("h_server_of", e.host)
	}
	state, door, seats, region := u.tr("tb_menu"), u.tr("door_free"), fmt.Sprintf("%d/%d", e.players, e.seats), ""
	if e.queue > 0 {
		seats += fmt.Sprintf(" +%d", e.queue)
	}
	if e.match {
		state = u.tr("tb_match")
	}
	switch e.door {
	case listing.Password:
		door = u.tr("door_pass")
	case listing.Confirm:
		door = u.tr("door_ask")
	}
	if slices.Contains(listing.Regions, e.region) {
		region = u.tr("rg_" + e.region)
	}
	if e.near {
		region = u.tr("chip_near")
		if e.name == "" { // of the network we only hear who and how many
			state = "–"
		}
	}
	switch {
	case e.closed:
		state, door, seats = u.tr("tb_closed"), "–", "–"
	case e.other:
		state, door = u.tr("srv_version"), "–"
	}
	action := ""
	if on && !e.closed && !e.other {
		action = u.tr("btn_join_short")
		if e.full() {
			action = u.tr("btn_queue")
		}
		if e.id == u.sight.Host.ID && u.sight.inside() {
			action = u.tr("btn_view")
		}
	}
	for _, k1 := range columns {
		face, t := f, map[int]string{colName: name, colHost: e.host, colRegion: region, colSeats: seats, colState: state, colDoor: door}[k1.id]
		if k1.id == colName {
			face = bold
		}
		c.Text(face, u.cutFit(face, t, k1.w, k1.id == colName || k1.id == colHost), k1.x, mid, k, canvas.Left)
	}
	if action != "" {
		c.Text(small, action, x+w-14, mid, canvas.Grey(1), canvas.Right)
	}
	c.Line(x, y+lineHeight, x+w, y+lineHeight, canvas.Grey(.13), 1)
}

// cutFit is Fit for a text that may be of a stranger: there it is no fault of ours that it does not fit.
func (u *ui) cutFit(f canvas.Face, s string, w float64, stranger bool) string {
	if stranger {
		keep := u.c.Cut
		u.c.Cut = nil
		defer func() { u.c.Cut = keep }()
	}
	return u.c.Fit(f, s, w)
}

// writingPrompts are the keys while something is written in the chat.
func (u *ui) writingPrompts() []prompt {
	return []prompt{{Key: keyOK, Text: u.tr("pr_send")}, {Key: keyBack, Text: u.tr("pr_back")}}
}

// listPrompts are the keys that work on the page.
func (u *ui) listPrompts() []prompt {
	back := prompt{Key: keyBack, Text: u.tr("pr_back")}
	b := &u.table
	if u.field == b.find || u.field == b.code {
		return []prompt{{Key: keyOK, Text: u.tr(map[bool]string{true: "btn_join_short", false: "pr_done"}[u.field == b.code])}, {Key: keyBack, Text: u.tr("pr_cancel")}}
	}
	if u.field != nil {
		return u.writingPrompts()
	}
	var l []prompt
	switch b.zone {
	case zoneList:
		e := entry{}
		if b.at < len(b.shown) {
			e = b.shown[b.at]
		}
		if !e.closed && !e.other {
			l = append(l, prompt{Key: keyOK, Text: u.tr("btn_join_short")})
		}
		l = append(l, prompt{Key: keyStar, Text: u.tr("pr_star")})
	case zoneTop:
		l = append(l, prompt{Key: keyOK, Text: u.tr(map[bool]string{true: "pr_write", false: "pr_ok"}[b.top4 < topWays])})
	case zoneOrder:
		l = append(l, prompt{Key: keyOK, Text: u.tr("pr_order")})
	}
	if f := u.extra(); f.text != "" {
		l = append(l, prompt{Key: keyExtra, Text: f.text})
	}
	return append(l, back)
}
