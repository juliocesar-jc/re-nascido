package lobby

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"reverse-offline/internal/logx"
	"reverse-offline/internal/paths"
)

// The game has no free-text message from the server, but it shows the name of whoever sends a friend request or a
// match invitation. Each line of config/aviso.txt becomes the name of one made-up sender. No file, no notice.

const (
	noticePrefix = "aviso-"
	noticeLines  = 5
	noticeWidth  = 31 // longest name the game takes
)

// noticeDelay leaves the player time to get from the login to the main menu.
var noticeDelay = 15 * time.Second

// Notices are the lines to show, already cut to what fits in a name.
func (l *Lobby) Notices() []string {
	b, err := os.ReadFile(paths.Root(l.Root).Notice())
	if err != nil {
		return nil
	}
	var r []string
	for _, line := range strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n") {
		if line = strings.TrimSpace(line); line != "" && len(r) < noticeLines {
			r = append(r, trunc(line, noticeWidth))
		}
	}
	return r
}

// NoticeAccounts are the made-up senders, one for each line.
func (l *Lobby) NoticeAccounts() []string {
	var r []string
	for i := range l.Notices() {
		r = append(r, noticePrefix+strconv.Itoa(i+1))
	}
	return r
}

// noticeName is the line a made-up sender carries.
func (l *Lobby) noticeName(account string) string {
	n, _ := strconv.Atoi(strings.TrimPrefix(account, noticePrefix))
	if lines := l.Notices(); n >= 1 && n <= len(lines) {
		return lines[n-1]
	}
	return "Aviso"
}

// IsNotice reports a made-up sender.
func IsNotice(account string) bool { return strings.HasPrefix(account, noticePrefix) }

var noticeID = regexp.MustCompile(`aviso-\d+`)

// NoticesIn finds the made-up senders the game asks about in a request.
func NoticesIn(text string) []string {
	seen := map[string]bool{}
	var r []string
	for _, a := range noticeID.FindAllString(text, noticeLines*4) {
		if !seen[a] {
			seen[a] = true
			r = append(r, a)
		}
	}
	return r
}

// NoticeMessage is one entry of the game's message list ("FRIEND_REQ" or "GAME_INV").
func NoticeMessage(account, kind string) map[string]any {
	return map[string]any{"messageType": kind, "from": account, "referenceId": account, "read": false,
		"createdAt": time.Now().Unix(), "content": map[string]any{"sessionId": account}}
}

// sendNotices tells a game that has just connected that the messages arrived.
func (l *Lobby) sendNotices(c *Conn) {
	time.Sleep(noticeDelay)
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.conns[c.Account][c] {
		return
	}
	who := l.NoticeAccounts()
	for _, a := range who {
		for _, kind := range []string{"FRIEND_REQ", "GAME_INV"} {
			// The game reads the kind beside "data" and the sender inside it.
			c.publishData("messaging:received", map[string]any{"messageType": kind, "data": NoticeMessage(a, kind)})
		}
	}
	if len(who) > 0 {
		logx.Log("hub", "sent %d notice line(s) to %s", len(who), c.Account)
	}
}
