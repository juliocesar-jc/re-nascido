package server

import (
	"net"
	"testing"
)

func TestAnswersFriendsAndThisPC(t *testing.T) {
	o := Options{Listen: "26.1.2.3", Allow: func(ip net.IP) bool { return ip.String() == "26.4.5.6" }}
	for ip, want := range map[string]bool{"26.4.5.6": true, "26.1.2.3": true, "26.7.8.9": false} {
		if got := o.answers(net.ParseIP(ip)); got != want {
			t.Errorf("answers(%s) = %v, want %v", ip, got, want)
		}
	}
	if (Options{}).answers(net.ParseIP("26.1.2.3")) {
		t.Error("closed server answered a remote address")
	}
}
