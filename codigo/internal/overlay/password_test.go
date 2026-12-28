package overlay

import "testing"

func TestPasswordToType(t *testing.T) {
	in := State{Game: true}
	room := State{Game: true, Room: "1406" + "X"}
	for _, c := range []struct {
		s    State
		clip string
		want string
	}{
		{in, "2607F", "2607F"},
		{in, "2607f\r\n", "2607F"},
		{in, "RE:NASCIDO: a sala está aberta! Senha: 2607F", "2607F"},
		{in, "pedido 1234Z, senha 2607F.", "2607F"},
		{in, "2607A", ""}, // the letter does not match
		{in, "12607F", ""},
		{in, "2607", ""},
		{in, "", ""},
		{room, "uma conversa qualquer", room.Room},
		{room, "2607F", "2607F"},
		{State{Game: true, Room: "2607F", InMatch: true}, "2607F", ""},
		{State{Room: "2607F"}, "2607F", ""},
	} {
		if got := toType(c.s, c.clip); got != c.want {
			t.Errorf("%q: %q, want %q", c.clip, got, c.want)
		}
	}
}
