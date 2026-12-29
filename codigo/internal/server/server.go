// Package server runs the game server (HTTP API, signaling, bots, tracker) inside the calling program, and can
// stop it again. The panel and the "serve" command both use it.
package server

import (
	"net"
	"os"
	"sync"

	"renascido/internal/bots"
	"renascido/internal/brain"
	"renascido/internal/httpapi"
	"renascido/internal/keeper"
	"renascido/internal/lobby"
	"renascido/internal/logx"
	"renascido/internal/paths"
	"renascido/internal/signaling"
	"renascido/internal/tracker"
)

// Options says how the server runs.
type Options struct {
	Root     string
	Ports    []int
	Bots     int
	Players  int               // public match size
	FillWait int               // seconds before bots fill a match
	TU       string            // see httpapi.TUVer
	Listen   string            // this PC's address opened for friends; "" = this PC only
	Allow    func(net.IP) bool // the only other addresses accepted; asked again for every connection
}

// Server is a running server.
type Server struct {
	http *httpapi.Server
	sig  *signaling.Directory
	tr   *tracker.Tracker
	lb   *lobby.Lobby
	ck   *keeper.Clock
	once sync.Once
}

// answers says who the HTTP side talks to besides loopback: the friends, and this PC through its own Radmin
// address, which is how "Testar tudo" checks that the server is open.
func (o Options) answers(ip net.IP) bool {
	return o.Allow != nil && o.Allow(ip) || o.Listen != "" && ip.String() == o.Listen
}

// Start opens the server; nothing is left running if it fails. One server at a time.
func Start(o Options) (*Server, error) {
	root := paths.Root(o.Root)
	os.MkdirAll(root.Logs(), 0o755)
	logx.Open(root.Logs())
	httpapi.TUVer = o.TU
	brain.Reset()
	s := &Server{lb: lobby.New(o.Root, o.Players, o.FillWait, o.Bots)}
	if o.Listen != "" {
		s.lb.PresenceFile = root.Presence()
	}
	if s.lb.Bots > 0 {
		logx.Log("lobby", "BOT MODE: %d bot player(s) will fill matches/lobbies (public match size %d)", s.lb.Bots, s.lb.MatchPlayers)
	}
	s.tr = tracker.Start(o.Root)
	handler := bots.NewHandler(o.Root, s.lb.Nickname, s.tr.Latest)
	if handler.Friends = o.Listen != ""; handler.Friends {
		s.Guests(0)
	}
	s.ck = keeper.StartClock(tracker.GameExe, handler.MatchSeconds)
	handler.Clock = s.ck.Round
	dir, err := signaling.Start(o.Root, o.Listen, o.Allow, 5070, s.lb.HostFor, handler)
	if err != nil {
		logx.Log("signaling", "DISABLED: cannot bind UDP port (%v)", err)
	} else {
		s.sig, s.lb.Sig = dir, dir
	}
	addrs := []string{"127.0.0.1"}
	if o.Listen != "" {
		addrs = append(addrs, o.Listen)
	}
	s.http = &httpapi.Server{Root: o.Root, Lobby: s.lb, Address: o.Listen, Allow: o.answers}
	if _, err := s.http.Listen(addrs, o.Ports); err != nil {
		logx.Log("main", "%v", err)
		s.Stop()
		return nil, err
	}
	return s, nil
}

// Room is the private lobby open right now, with its code.
func (s *Server) Room() lobby.Room { return s.lb.Room() }

// Guests says how many people from other PCs are in now. While the server is open to them it counts at
// least one, so a public match waits for friends before bots fill it.
func (s *Server) Guests(n int) {
	s.lb.SetGuests(max(n, 1))
	s.lb.SetInvited(n)
}

// Bots changes how many bots there are with the server running (lobby.SetBots).
func (s *Server) Bots(n int) { s.lb.SetBots(n) }

// Drop ends the connections of an address that may no longer be here.
func (s *Server) Drop(ip string) { s.http.Drop(ip) }

// Stop closes every port and connection. When it returns the ports are free.
func (s *Server) Stop() {
	s.once.Do(func() {
		s.http.Close()
		if s.sig != nil {
			s.sig.Close()
		}
		s.tr.Stop()
		s.ck.Stop()
		s.lb.Close()
		logx.Log("main", "server stopped")
		logx.Close()
	})
}
