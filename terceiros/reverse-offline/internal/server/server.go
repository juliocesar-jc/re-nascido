// Package server runs the game server (HTTP API, signaling, bots, tracker) inside the calling program, and can
// stop it again. The panel and the "serve" command both use it.
package server

import (
	"net"
	"os"
	"sync"

	"reverse-offline/internal/bots"
	"reverse-offline/internal/brain"
	"reverse-offline/internal/httpapi"
	"reverse-offline/internal/lobby"
	"reverse-offline/internal/logx"
	"reverse-offline/internal/paths"
	"reverse-offline/internal/signaling"
	"reverse-offline/internal/tracker"
)

// Options says how the server runs.
type Options struct {
	Root     string
	Ports    []int
	Bots     int
	Players  int             // public match size
	FillWait int             // seconds before bots fill a match
	TU       string          // see httpapi.TUVer
	Listen   string          // this PC's address opened for friends; "" = this PC only
	Friends  map[string]bool // the only other addresses accepted
}

// Server is a running server.
type Server struct {
	http *httpapi.Server
	sig  *signaling.Directory
	tr   *tracker.Tracker
	lb   *lobby.Lobby
	once sync.Once
}

// Start opens the server; nothing is left running if it fails. One server at a time.
func Start(o Options) (*Server, error) {
	root := paths.Root(o.Root)
	os.MkdirAll(root.Logs(), 0o755)
	logx.Open(root.Logs())
	httpapi.TUVer = o.TU
	brain.Reset()
	allow := func(ip net.IP) bool { return o.Friends[ip.String()] }
	s := &Server{lb: lobby.New(o.Root, o.Players, o.FillWait, o.Bots)}
	if o.Listen != "" {
		s.lb.PresenceFile = root.Presence()
	}
	if s.lb.Bots > 0 {
		logx.Log("lobby", "BOT MODE: %d bot player(s) will fill matches/lobbies (public match size %d)", s.lb.Bots, s.lb.MatchPlayers)
	}
	s.tr = tracker.Start(o.Root)
	handler := bots.NewHandler(o.Root, s.lb.Nickname, s.tr.Latest)
	s.lb.Guests, handler.Friends = len(o.Friends), len(o.Friends) > 0
	dir, err := signaling.Start(o.Root, o.Listen, allow, 5070, s.lb.HostFor, handler)
	if err != nil {
		logx.Log("signaling", "DISABLED: cannot bind UDP port (%v)", err)
	} else {
		s.sig, s.lb.Sig = dir, dir
	}
	addrs := []string{"127.0.0.1"}
	if o.Listen != "" {
		addrs = append(addrs, o.Listen)
	}
	s.http = &httpapi.Server{Root: o.Root, Lobby: s.lb, Address: o.Listen, Allow: allow}
	if _, err := s.http.Listen(addrs, o.Ports); err != nil {
		logx.Log("main", "%v", err)
		s.Stop()
		return nil, err
	}
	return s, nil
}

// Room is the private lobby open right now, with its code.
func (s *Server) Room() lobby.Room { return s.lb.Room() }

// Stop closes every port and connection. When it returns the ports are free.
func (s *Server) Stop() {
	s.once.Do(func() {
		s.http.Close()
		if s.sig != nil {
			s.sig.Close()
		}
		s.tr.Stop()
		s.lb.Close()
		logx.Log("main", "server stopped")
		logx.Close()
	})
}
