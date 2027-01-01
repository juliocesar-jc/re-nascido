// Package httpapi serves the game's HTTP services and the notification WebSocket.
// The launch option /Rebe/HjmUriStr:http://<host>:5080 points the game here over plain HTTP; port 443 with
// TLS (hosts-file setup) is auto-detected per connection.
package httpapi

import (
	"bufio"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"renascido/internal/paths"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"renascido/internal/lobby"
	"renascido/internal/logx"
)

const app = "RVS-B-WW"

// roomIdle is how long the game keeps a password room where nothing happens. Its own functions speak of 300 seconds;
// here a friend may still have to open the game.
const roomIdle = 15 * time.Minute

// randomHex is n random bytes as text.
func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b) // never fails: it ends the program instead
	return hex.EncodeToString(b)
}

// sessionKey and gcpToken only fill fields the game expects; new ones are drawn each time the program opens. They
// open nothing: who may connect is decided by address (see access.go).
var sessionKey, gcpToken = strings.ToUpper(randomHex(32)), randomHex(16)

// TUVer is the title update the server reports ("TUVer" in custom_property), one of PatchTypes; "" = not sent.
// The game takes its current patch from it (ExtraContentsManager.CurrentPatchType) and every character carries
// the patch that released it (CharacterSpawnData.PatchType), so it decides which characters can be picked.
// A value newer than the game's own content makes it say a newer version is available and drop the connection:
// on Steam build 11027038 TITLE_UPDATE_3_B and later do that, TITLE_UPDATE_3_5 is accepted and has every
// survivor (Canine, the last one, is missing on 2_B). Set with "serve --tu" (the panel's Game content setting).
var TUVer = DefaultTU

// DefaultTU is the newest title update the last Steam build accepts.
const DefaultTU = "TITLE_UPDATE_3_5"

// PatchTypes is app.village.ExtraContents.PatchType, oldest first.
var PatchTypes = []string{"PREMASTER", "MAIN_GAME", "TITLE_UPDATE_1_0", "TITLE_UPDATE_1_A", "TITLE_UPDATE_1_B",
	"TITLE_UPDATE_2_3", "TITLE_UPDATE_2_A", "TITLE_UPDATE_2_B", "TITLE_UPDATE_3_5", "TITLE_UPDATE_3_A",
	"TITLE_UPDATE_3_B", "TITLE_UPDATE_3_C", "TITLE_UPDATE_4_9", "TITLE_UPDATE_4_A", "TITLE_UPDATE_4_B"}

// ValidTU reports whether tu can be sent ("" = send nothing).
func ValidTU(tu string) bool {
	for _, p := range PatchTypes {
		if p == tu {
			return true
		}
	}
	return tu == ""
}

// customProperty: the keys app.village.network.CustomPropertyParser reads (its built-in stub also has
// maintenance.end_time, Version, EulaVer, OBT and LoserValue_NewCharacter).
func customProperty() string {
	m := map[string]any{
		"D2Deadline": "655122816000000000", "ELOFormulaConstant": "400", "MR_Factor": "1.0",
		"LoserValues": []any{map[string]any{"MR_Under": 1500, "LoserValue": 0.95},
			map[string]any{"MR_Under": 2000, "LoserValue": 0.9}, map[string]any{"MR_Under": 3300, "LoserValue": 0.9}},
		"Weapons": []any{}, "Skills": []any{}, "EulaVer": "0"}
	if TUVer != "" {
		m["TUVer"] = TUVer
	}
	b, _ := json.Marshal(m)
	return base64.StdEncoding.EncodeToString(b)
}

var services = []string{"mtms", "notification", "crossapp", "presence", "relationship", "messaging",
	"lastonemile", "playarea", "matchmaking", "gamesession"}

// Server answers HTTP requests for one lobby.
type Server struct {
	Root  string
	Lobby *lobby.Lobby
	// Address is the one opened for friends ("" = this PC only); Allow accepts the friends' own addresses.
	Address string
	Allow   func(net.IP) bool
	// Hub answers everything under HubPath, for anybody who can reach this PC, and is what lets people in: with it, Allow
	// is asked again for each request, and who it does not accept gets nothing else. nil = there is none.
	Hub     http.Handler
	HubPath string

	mu     sync.Mutex
	srvs   []*http.Server
	lns    []net.Listener
	conns  map[net.Conn]bool // every open connection, WebSockets included
	closed bool
}

func logf(f string, a ...any) { logx.Log("http", f, a...) }

type reply struct {
	status int
	body   any // map / []byte
	ctype  string
}

func (s *Server) bases(r *http.Request) (string, string) {
	tls := r.TLS != nil
	host := r.Host
	if host == "" {
		if tls {
			host = "hjm.rebe.capcom.com"
		} else {
			host = "127.0.0.1:5080"
		}
	}
	if tls {
		return "https://" + host, "wss://" + host + "/"
	}
	return "http://" + host, "ws://" + host + "/"
}

// The game cuts the path out of the statistics address: without one it throws an exception every time it tries to send.
const telemetryPath = "/telemetry"

func makeToken(t int64) string {
	p, _ := json.Marshal(map[string]any{"iat": t, "exp": t + 7*86400, "linked": true})
	enc := strings.TrimRight(base64.StdEncoding.EncodeToString(p), "=")
	return "header." + enc + "." + randomHex(16)
}

func (s *Server) respond(r *http.Request, body []byte) reply {
	p := r.URL.Path
	rel := path.Clean("/" + p)[1:]
	// IsLocal rejects anything that would leave the folder (on Windows "\\", drive letters and device names too).
	if f := filepath.Join(paths.Root(s.Root).Responses(), filepath.FromSlash(rel)); rel != "" && filepath.IsLocal(filepath.FromSlash(rel)) {
		if st, err := os.Stat(f); err == nil && !st.IsDir() {
			data, _ := os.ReadFile(f)
			logf("serving override file config/responses/%s", rel)
			return reply{200, data, "application/json; charset=utf-8"}
		}
	}
	httpBase, wsBase := s.bases(r)
	seg := strings.Split(strings.TrimRight(p, "/"), "/")
	t := time.Now().Unix()
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	acct := lobby.AccountForIP(ip)
	nick := s.Lobby.Nickname(acct)
	m := r.Method
	ok := func(v any) reply { return reply{200, v, ""} }
	trim := strings.TrimRight(p, "/")

	if strings.HasPrefix(p, "/v1/matchmaking") || strings.HasPrefix(p, "/v1/gameSession") {
		req := map[string]any{}
		if strings.TrimSpace(string(body)) != "" {
			var v any
			if err := json.Unmarshal(body, &v); err != nil {
				return reply{400, map[string]any{"error": "Invalid JSON."}, ""}
			}
			if mm, ok := v.(map[string]any); ok {
				req = mm
			}
		}
		q := map[string]string{}
		for k, v := range r.URL.Query() {
			q[k] = v[len(v)-1]
		}
		header := func(k string) string {
			if k == "Host" {
				return r.Host // Go keeps it out of r.Header; the lobby sends the player's game back to this address
			}
			return r.Header.Get(k)
		}
		res, err := s.Lobby.Handle(acct, m, p, q, header, req)
		if err != nil {
			if ae, ok := err.(*lobby.APIError); ok {
				logf("lobby error %d: %s", ae.Status, ae.Msg)
				return reply{ae.Status, map[string]any{"error": ae.Msg}, ""}
			}
			return reply{500, map[string]any{"error": err.Error()}, ""}
		}
		return ok(res)
	}
	if asked := lobby.NoticesIn(p + " " + string(body)); len(asked) > 0 {
		if v := s.noticeReply(p, asked); v != nil {
			return ok(v)
		}
	}
	switch {
	case strings.HasPrefix(p, "/systems/") && strings.HasSuffix(p, "/system.json"):
		return ok(map[string]any{"json_ver": "1.0.1", "api_timeout": 60000, "mtm": httpBase, "mtms": httpBase,
			"tmr": httpBase + telemetryPath, "nkm": "", "selector": httpBase, "working_state": "alive", "custom_property": customProperty()})
	case p == "/v1/selector/destination":
		var svc []any
		for _, n := range services {
			ep := httpBase
			if n == "notification" {
				ep = wsBase
			}
			svc = append(svc, map[string]any{"name": n, "endpoint": ep, "apiTimeout": 30000})
		}
		// abandonedTimeout is used by the password room alone: how long its creator may wait for a friend, or sit on a
		// ready room, before the game closes it as "inactive".
		return ok(map[string]any{
			"notificationTransportParameter": map[string]any{"reconnectRetryNum": 5, "reconnectWaitTime": 5000, "reconnectCapTime": 30000},
			"gameSessionParameter":           map[string]any{"sureNotificationTimeout": map[string]any{"defaultTimeout": 60000}, "abandonedTimeout": roomIdle.Milliseconds()},
			"matchmakingParameter":           map[string]any{"sureNotificationTimeout": map[string]any{"defaultTimeout": 60000}},
			"authsessionParameter":           map[string]any{"gameServiceActivatedAfterOpenTime": 1},
			"services":                       svc})
	case strings.HasPrefix(p, "/v1/steam-steam/sign/") || strings.HasPrefix(p, "/v1/refresh/") || trim == "/v1/token/refresh":
		return ok(map[string]any{"rebe_token": makeToken(t), "gcp_token": gcpToken, "gcp_token_expire": t + 7*86400})
	case p == telemetryPath:
		return ok(map[string]any{}) // match statistics: nobody keeps them
	case strings.HasPrefix(p, "/v1/open/"):
		return ok(map[string]any{"expires_at": t + 86400, "session_key": sessionKey})
	case strings.HasPrefix(p, "/v1/verify/"):
		return ok(map[string]any{"id_token": map[string]any{"sub": acct, "sub_nickname": nick}})
	case strings.HasPrefix(p, "/v1/close/"), strings.HasPrefix(p, "/v1/accuse/"):
		return ok(map[string]any{})
	case trim == "/v1/batch-get/service-id/reverse":
		return ok(map[string]any{"matched": []any{map[string]any{"sub": acct}}, "unmatched": []any{}})
	case trim == "/v1/batch-get/service-id":
		return ok(map[string]any{"matched": []any{map[string]any{"service": "steam", "sub": acct, "service_user_id": acct}}, "unmatched": []any{}})
	case strings.HasPrefix(p, "/v1/service_profile/by_sub"):
		sub := acct
		if len(seg) > 4 {
			sub = seg[4]
		}
		return ok(map[string]any{"users": []any{map[string]any{"service": "steam", "sub": sub, "service_profiles": []any{
			map[string]any{"service": "steam", "service_user_id": sub, "nickname": s.Lobby.Nickname(sub)}}}}})
	case strings.HasPrefix(p, "/v1/nickname/by_match"):
		sub := acct
		if len(seg) > 4 {
			sub = seg[4]
		}
		return ok(map[string]any{"users": []any{map[string]any{"service": "steam", "sub": sub,
			"nicknames": []any{map[string]any{"service": "steam", "nickname": s.Lobby.Nickname(sub)}}}}})
	case p == "/v1/crossapp/apps":
		return ok(map[string]any{"apps": []any{map[string]any{"name": "reverse"}}})
	case trim == "/v1/presence/presence/get" || trim == "/v1/presence/gamesession":
		return ok(map[string]any{"presences": []any{map[string]any{"accountId": acct, "online": true, "lastOfflineChangedAt": 0,
			"apps": []any{map[string]any{"app": "reverse", "platform": "steam", "service": "steam", "userId": acct, "gamesessionIds": []any{}}}}}})
	case p == "/v1/relationship/1stparty":
		return ok(map[string]any{"requestList": []any{}, "relations": []any{}})
	case strings.HasPrefix(p, "/v2/relationship/relation"):
		if m == "GET" {
			return ok(map[string]any{"amount": 0, "relations": []any{}})
		}
		return ok(map[string]any{})
	case strings.HasPrefix(p, "/v2/relationship/friend/request"):
		if m == "GET" {
			list := []any{}
			if r.URL.Query().Get("requestType") != "SENT" {
				for _, a := range s.Lobby.NoticeAccounts() {
					list = append(list, map[string]any{"accountId": a, "createdAt": t})
				}
			}
			return ok(map[string]any{"amount": len(list), "requestType": "FRIEND_REQ", "requestList": list})
		}
		return ok(map[string]any{})
	case strings.HasPrefix(p, "/v1/playarea/user"):
		return ok(playarea(app))
	case strings.HasPrefix(p, "/v1/lastonemile/playarea/"):
		pid := seg[len(seg)-1]
		pa := playarea(pid)
		pa["playarea"], pa["region"] = pid, pid
		return ok(pa)
	case p == "/v1/messaging/message":
		if m == "GET" {
			kind, list := r.URL.Query().Get("messageType"), []any{}
			if kind == "" {
				kind = "GAME_INV"
			}
			for _, a := range s.Lobby.NoticeAccounts() {
				list = append(list, lobby.NoticeMessage(a, kind))
			}
			return ok(map[string]any{"messages": list})
		}
		h := md5.Sum([]byte(strconv.FormatInt(t, 10)))
		return ok(map[string]any{"messageId": hex.EncodeToString(h[:])})
	}
	lp := strings.ToLower(p)
	if strings.Contains(lp, "/eula") || strings.Contains(lp, "/privacy") || strings.Contains(lp, "/manual") {
		return reply{200, []byte("<html><body><h1>Terms</h1><p>Accepted.</p></body></html>"), "text/html; charset=utf-8"}
	}
	logf("!! UNHANDLED ENDPOINT %s %s - returning {}", m, safeURI(r))
	return ok(map[string]any{})
}

// noticeReply answers questions about the made-up senders of a notice (their names, mostly).
func (s *Server) noticeReply(p string, asked []string) map[string]any {
	logf("NOTICE: game asked %s about %v", p, asked)
	list := func(f func(a string) map[string]any) []any {
		var r []any
		for _, a := range asked {
			r = append(r, f(a))
		}
		return r
	}
	switch {
	case strings.HasPrefix(p, "/v1/nickname/by_match"):
		return map[string]any{"users": list(func(a string) map[string]any {
			return map[string]any{"service": "steam", "sub": a,
				"nicknames": []any{map[string]any{"service": "steam", "nickname": s.Lobby.Nickname(a)}}}
		})}
	case strings.HasPrefix(p, "/v1/service_profile/by_sub"):
		return map[string]any{"users": list(func(a string) map[string]any {
			return map[string]any{"service": "steam", "sub": a, "service_profiles": []any{
				map[string]any{"service": "steam", "service_user_id": a, "nickname": s.Lobby.Nickname(a)}}}
		})}
	case strings.HasPrefix(p, "/v1/batch-get/service-id"):
		return map[string]any{"unmatched": []any{}, "matched": list(func(a string) map[string]any {
			return map[string]any{"service": "steam", "sub": a, "service_user_id": a}
		})}
	case strings.HasPrefix(p, "/v1/presence/"):
		return map[string]any{"presences": list(func(a string) map[string]any {
			return map[string]any{"accountId": a, "online": true, "lastOfflineChangedAt": 0, "apps": []any{}}
		})}
	}
	return nil
}

func playarea(id string) map[string]any {
	return map[string]any{"set": map[string]any{"area": id, "region": id}, "auto": map[string]any{"area": id, "region": id},
		"areas": []any{map[string]any{"name": id, "regions": []any{map[string]any{"name": id, "state": "up", "latency": 1}}}}}
}

// StatePath is ours, not the game's: the friends' installer asks it whether the server is up and which room is open.
// Only invited addresses get this far (access.go).
const StatePath = "/re-nascido"

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	room := s.Lobby.Room()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]any{"app": "RE-NASCIDO", "sala": room.Code, "na_sala": room.Players})
}

// browserSimplePost tells whether a state-changing lobby request uses a content type a cross-origin form or fetch can
// send without a CORS preflight. The game itself sends JSON (or no body), so this costs nothing and blocks CSRF.
func browserSimplePost(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return false
	}
	if !strings.HasPrefix(r.URL.Path, "/v1/matchmaking") && !strings.HasPrefix(r.URL.Path, "/v1/gameSession") {
		return false
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	return ct == "text/plain" || ct == "application/x-www-form-urlencoded" || ct == "multipart/form-data"
}

// ServeHTTP logs and answers one request (or upgrades to the notification WebSocket).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.knownHost(r) {
		logf("REQUEST for unknown host refused")
		http.Error(w, "unknown host", http.StatusForbidden)
		return
	}
	if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" {
		logf("REQUEST from a web page refused")
		http.Error(w, "not for web pages", http.StatusForbidden)
		return
	}
	if s.Hub != nil && strings.HasPrefix(r.URL.Path, s.HubPath) { // asked all the time: out of the log
		s.toHub(w, r)
		return
	}
	if s.stranger(r) {
		w.Header().Set("Connection", "close")
		http.Error(w, "not here", http.StatusForbidden)
		return
	}
	if browserSimplePost(r) {
		logf("REQUEST with a browser form content type refused: %s", r.URL.Path)
		http.Error(w, "unsupported content type", http.StatusUnsupportedMediaType)
		return
	}
	// A launch option typed with a "/" at the end makes the game ask for "//systems/...".
	if strings.HasPrefix(r.URL.Path, "//") {
		r.URL.Path, r.URL.RawPath = "/"+strings.TrimLeft(r.URL.Path, "/"), ""
	}
	if r.URL.Path == StatePath { // asked every few seconds, so it stays out of the log
		s.state(w, r)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		logf("REQUEST %s %s refused: %v", r.Method, r.URL.Path, err)
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	// The login requests carry the player's Steam ticket and tokens: headers and login bodies are never logged.
	msg := fmt.Sprintf("REQUEST %s %s%s", r.Method, r.Host, safeURI(r))
	if len(body) > 0 && !logBody(r.URL.Path) {
		msg += fmt.Sprintf("\nBODY (%d bytes, not logged)", len(body))
	} else if len(body) > 0 {
		b := string(body)
		if len(b) > 4000 {
			b = b[:4000]
		}
		msg += fmt.Sprintf("\nBODY (%d bytes): %s", len(body), mask(b))
	}
	logf("%s", msg)
	if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		s.websocket(w, r)
		return
	}
	rep := s.respond(r, body)
	var data []byte
	switch b := rep.body.(type) {
	case []byte:
		data = b
	default:
		data, _ = json.Marshal(b)
		if rep.ctype == "" {
			rep.ctype = "application/json; charset=utf-8"
		}
	}
	w.Header().Set("Content-Type", rep.ctype)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Server", "nginx")
	w.WriteHeader(rep.status)
	if r.Method != "HEAD" {
		w.Write(data)
	}
	d := mask(string(data))
	if len(d) > 500 {
		d = d[:500]
	}
	logf("RESPONSE %d %s -> %s", rep.status, safeURI(r), d)
}

// ---------------------------------------------------------------- WebSocket (notification hub)

func (s *Server) websocket(w http.ResponseWriter, r *http.Request) {
	h := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "no hijack", 500)
		return
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetDeadline(time.Time{}) // the request time limit must not end the notification channel
	resp := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
		base64.StdEncoding.EncodeToString(h[:]) + "\r\n"
	if p := r.Header.Get("Sec-WebSocket-Protocol"); p != "" {
		resp += "Sec-WebSocket-Protocol: " + strings.TrimSpace(strings.Split(p, ",")[0]) + "\r\n"
	}
	rw.WriteString(resp + "\r\n")
	rw.Flush()
	logf("WEBSOCKET upgraded on %s", r.URL.Path)
	// All writes go through one bounded queue: a stalled page or friend must never block the lobby lock while
	// its notification is being sent.
	out := make(chan []byte, 512)
	done := make(chan struct{})
	failed := atomic.Bool{}
	go func() {
		for {
			select {
			case buf := <-out:
				conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if _, err := conn.Write(buf); err != nil {
					failed.Store(true)
					conn.Close()
					return
				}
			case <-done:
				return
			}
		}
	}()
	defer func() {
		failed.Store(true)
		close(done)
	}()
	send := func(payload []byte, op byte) error {
		if failed.Load() {
			return errors.New("websocket closed")
		}
		n := len(payload)
		head := []byte{0x80 | op}
		switch {
		case n < 126:
			head = append(head, byte(n))
		case n < 65536:
			head = binary.BigEndian.AppendUint16(append(head, 126), uint16(n))
		default:
			head = binary.BigEndian.AppendUint64(append(head, 127), uint64(n))
		}
		buf := append(head, payload...)
		select {
		case out <- buf:
		case <-done:
			return errors.New("websocket closed")
		default:
			failed.Store(true)
			conn.Close()
			return errors.New("websocket send queue full")
		}
		if op == 1 {
			d := mask(string(payload))
			if len(d) > 500 {
				d = d[:500]
			}
			logf("WS -> %s", d)
		}
		return nil
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	account := lobby.AccountForIP(ip)
	var hub *lobby.Conn
	defer func() {
		if hub != nil {
			s.Lobby.HubDisconnect(hub)
		}
	}()
	br := rw.Reader
	for {
		op, data, err := readFrame(br)
		if err != nil {
			logf("WEBSOCKET closed: %v", err)
			return
		}
		logf("WS <- op=%d len=%d", op, len(data))
		if hub != nil {
			s.Lobby.Seen(account)
			hub.Goodbye.Store(op == 8)
		}
		switch op {
		case 8:
			send(nil, 8)
			return
		case 9:
			send(data, 0xA)
		case 1:
			var msg map[string]any
			json.Unmarshal(data, &msg)
			cmd, _ := msg["command"].(string)
			logf("WS <- command %q", cmd)
			switch {
			case cmd == "session_assign":
				if hub == nil {
					hub = lobby.NewConn(account, func(t string) error { return send([]byte(t), 1) })
					s.Lobby.HubAssign(hub)
				}
				hub.Ack(cmd)
			case cmd == "session_refresh":
				b, _ := json.Marshal(map[string]any{"dataFormatType": "CMD_RESPONSE", "command": cmd})
				send(b, 1)
			case cmd == "retransmission" && hub != nil:
				args, _ := msg["args"].(map[string]any)
				hub.Replay(args)
			default:
				logf("WS unknown command %q - not answered", cmd)
			}
		}
	}
}

func readFrame(r *bufio.Reader) (byte, []byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	op := hdr[0] & 0x0f
	n := uint64(hdr[1] & 0x7f)
	switch n {
	case 126:
		var b [2]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, nil, err
		}
		n = binary.BigEndian.Uint64(b[:])
	}
	if n > maxBody {
		return 0, nil, fmt.Errorf("frame too large")
	}
	var mask [4]byte
	if hdr[1]&0x80 != 0 {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return 0, nil, err
	}
	for i := range data {
		data[i] ^= mask[i%4]
	}
	return op, data, nil
}

// ---------------------------------------------------------------- listeners (TLS auto-detect)

type peekConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *peekConn) Read(b []byte) (int, error) { return c.r.Read(b) }

type acceptResult struct {
	c   net.Conn
	err error
}

type autoListener struct {
	net.Listener
	tls  *tls.Config
	port int
	gate *gate
	srv  *Server
	once sync.Once
	ch   chan acceptResult
}

// start accepts connections and triages each one in its own goroutine, so a silent connection never delays the
// others waiting for the first byte that tells plain HTTP from TLS.
func (l *autoListener) start() {
	l.once.Do(func() {
		l.ch = make(chan acceptResult, 256)
		go func() {
			for {
				c, err := l.Listener.Accept()
				if err != nil {
					l.ch <- acceptResult{err: err}
					return
				}
				leave, ok := l.gate.enter(c.RemoteAddr())
				if !ok {
					c.Close()
					continue
				}
				gc := &gatedConn{Conn: c, leave: leave, srv: l.srv}
				if !l.srv.track(gc) {
					gc.Close()
					continue
				}
				logf("TCP CONNECT from %s on port %d", c.RemoteAddr(), l.port)
				if l.tls == nil {
					l.ch <- acceptResult{c: gc}
					continue
				}
				go l.triage(gc)
			}
		}()
	})
}

func (l *autoListener) triage(gc *gatedConn) {
	gc.SetReadDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReader(gc)
	first, err := br.Peek(1)
	if err != nil {
		logf("connection from %s closed without sending anything", gc.RemoteAddr())
		gc.Close()
		return
	}
	gc.SetReadDeadline(time.Time{})
	pc := &peekConn{gc, br}
	var out net.Conn = pc
	if first[0] == 0x16 {
		out = tls.Server(pc, l.tls)
	}
	select {
	case l.ch <- acceptResult{c: out}:
	default:
		out.Close()
	}
}

func (l *autoListener) Accept() (net.Conn, error) {
	l.start()
	r := <-l.ch
	return r.c, r.err
}

// Listen serves the API on each address and port (plain HTTP and, if certs/server.crt exists, TLS on the same port).
func (s *Server) Listen(addrs []string, ports []int) (int, error) {
	var tcfg *tls.Config
	if cert, err := tls.LoadX509KeyPair(filepath.Join(paths.Root(s.Root).Certs(), "server.crt"),
		filepath.Join(paths.Root(s.Root).Certs(), "server.key")); err == nil {
		tcfg = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	}
	n := 0
	g := &gate{allow: s.Allow, hub: s.Hub != nil, open: map[string]int{}}
	for _, addr := range addrs {
		for _, port := range ports {
			ln, err := net.Listen("tcp4", net.JoinHostPort(addr, strconv.Itoa(port)))
			if err != nil {
				logf("Skipping %s port %d: %v", addr, port, err)
				continue
			}
			n++
			srv := &http.Server{Handler: s, ReadHeaderTimeout: 60 * time.Second,
				ReadTimeout: 2 * time.Minute, IdleTimeout: 5 * time.Minute, MaxHeaderBytes: 64 << 10, ConnContext: withConn}
			s.mu.Lock()
			s.srvs = append(s.srvs, srv)
			s.lns = append(s.lns, ln)
			s.mu.Unlock()
			go srv.Serve(&autoListener{Listener: ln, tls: tcfg, port: port, gate: g, srv: s})
			logx.Log("main", "[RE-Nascido] listening on %s:%d (plain HTTP%s)", addr, port, map[bool]string{true: " + TLS", false: ""}[tcfg != nil])
		}
	}
	if n == 0 {
		return 0, fmt.Errorf("no port could be bound")
	}
	return n, nil
}

// track remembers an open connection; false = the server is closing.
func (s *Server) track(c net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	if s.conns == nil {
		s.conns = map[net.Conn]bool{}
	}
	s.conns[c] = true
	return true
}

func (s *Server) untrack(c net.Conn) {
	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
}

// Drop ends the connections of one address, except the ones that only spoke to the hub: they still have to hear why.
func (s *Server) Drop(ip string) {
	s.mu.Lock()
	var open []net.Conn
	for c := range s.conns {
		if h, _, _ := net.SplitHostPort(c.RemoteAddr().String()); h == ip {
			if g, ok := c.(*gatedConn); ok && s.Hub != nil && !g.game.Load() {
				continue
			}
			open = append(open, c)
		}
	}
	s.mu.Unlock()
	for _, c := range open {
		c.Close()
	}
}

// Close frees the ports and ends every connection.
func (s *Server) Close() {
	s.mu.Lock()
	s.closed = true
	var open []net.Conn
	for c := range s.conns {
		open = append(open, c)
	}
	srvs, lns := s.srvs, s.lns
	s.mu.Unlock()
	for _, l := range lns {
		l.Close()
	}
	for _, v := range srvs {
		v.Close()
	}
	for _, c := range open {
		c.Close()
	}
}

var _ = url.Parse
