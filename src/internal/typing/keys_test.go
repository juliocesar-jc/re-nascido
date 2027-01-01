package typing

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func write(k *Keys, s string) {
	for _, c := range utf16.Encode([]rune(s)) {
		k.Letter(c)
	}
}

func TestLetters(t *testing.T) {
	var k Keys
	k.Open(nil)
	write(&k, "olá, coração ñ € 😀")
	if k.Text() != "olá, coração ñ € 😀" {
		t.Fatal(k.Text())
	}
	k.Letter(8) // Backspace and Enter also come as letters: they are not text
	k.Letter(13)
	k.Letter(27)
	if k.Down(vkBack, false, false) != Changed || k.Text() != "olá, coração ñ € " {
		t.Fatal("an emoji goes whole:", k.Text())
	}
	k.Letter(0xDE00) // half an emoji alone
	if k.Text() != "olá, coração ñ € " {
		t.Fatal(k.Text())
	}
}

func TestEdit(t *testing.T) {
	var k Keys
	k.Open(nil)
	write(&k, "bora pro RPD")
	k.Down(vkBack, true, false)
	if k.Text() != "bora pro " {
		t.Fatal(k.Text())
	}
	k.Down(vkLeft, true, false)
	write(&k, "já ")
	if k.Text() != "bora já pro " || k.Before() != "bora já " {
		t.Fatal(k.Text(), k.Before())
	}
	k.Down(vkHome, false, false)
	k.Down(vkDelete, false, false)
	k.Down(vkEnd, false, false)
	if k.Text() != "ora já pro " || k.Before() != k.Text() {
		t.Fatal(k.Text())
	}
	k.Down(vkHome, false, false)
	k.Down(vkDelete, true, false)
	if k.Text() != "já pro " {
		t.Fatal(k.Text())
	}
	if k.Down(vkLeft, false, false) != Nothing || k.Down(vkBack, false, false) != Nothing {
		t.Fatal("nothing to the left")
	}
}

func TestJoinedLetters(t *testing.T) {
	var b Keys
	b.Open(nil)
	b.Insert("xe\u0301👨\u200D👩") // e + accent, two people joined
	b.Down(vkBack, false, false)
	if b.Text() != "xe\u0301" {
		t.Fatalf("%q", b.Text())
	}
	b.Down(vkBack, false, false)
	if b.Text() != "x" {
		t.Fatalf("%q", b.Text())
	}
}

func TestInsertCleans(t *testing.T) {
	var b Box
	b.Insert("a\r\nb\tc\x00\x1b\u202Ed\u200Be\ufeff\xff  f")
	if b.Text() != "a b cde  f" {
		t.Fatalf("%q", b.Text())
	}
	b.Clear()
	b.Insert(strings.Repeat("ã", 500))
	if b.Len() != 120 {
		t.Fatal(b.Len())
	}
	b.Insert("x")
	if b.Len() != 120 || strings.Contains(b.Text(), "x") {
		t.Fatal("it was full")
	}
	c := Box{Limit: 5}
	c.Insert("abc")
	c.at = 1
	c.Insert("12345")
	if c.Text() != "a12bc" || c.Before() != "a12" {
		t.Fatal(c.Text())
	}
	c.Clear()
	c.Insert(" \n ")
	if c.Message() != "" {
		t.Fatal("only spaces is nothing to send")
	}
}

// The player walks with W held and opens the box: that W is the game's, even if Windows repeats it.
func TestKeysHeldBefore(t *testing.T) {
	var k Keys
	k.Open([]uint32{'W', 0x76})
	if !k.Ignored('W') || k.Down('W', false, false) != Nothing || k.Ignored('A') {
		t.Fatal("W is still the game's")
	}
	k.Up('W')
	if k.Ignored('W') {
		t.Fatal("pressed again, it is a letter")
	}
}

func TestClose(t *testing.T) {
	var k Keys
	k.Open(nil)
	if k.Down(vkEnter, false, false) != Cancel {
		t.Fatal("an empty box sends nothing")
	}
	k.Open(nil)
	write(&k, "oi")
	if k.Down(vkEnter, false, false) != Send || k.Message() != "oi" {
		t.Fatal()
	}
	k.Letter('x')
	if !k.Ignored('X') || k.Down(vkEnter, false, false) != Nothing || k.Text() != "oi" {
		t.Fatal("the box is closed")
	}
	if k.Up('X') != Nothing || k.Up(vkEnter) != Back || k.Up(vkEnter) != Nothing {
		t.Fatal("the keyboard goes back once, when the key is up")
	}
	k.Open(nil)
	if k.Down(vkEsc, false, false) != Cancel || k.Up(vkEsc) != Back {
		t.Fatal()
	}
}

func TestToggle(t *testing.T) {
	k := Keys{Toggle: 0x76}
	k.Open([]uint32{0x76})
	if k.Down(0x76, false, false) != Cancel || k.Up(0x76) != Back {
		t.Fatal("the same key closes it")
	}
	k = Keys{}
	k.Open(nil)
	if k.Down(0, false, false) != Nothing || k.Down(0x76, false, false) != Nothing {
		t.Fatal()
	}
}

func TestPasteKeys(t *testing.T) {
	var k Keys
	k.Open(nil)
	if k.Down(vkV, true, false) != Paste || k.Down(vkInsert, false, true) != Paste || k.Down(vkV, false, false) != Nothing {
		t.Fatal()
	}
}

func TestShortcut(t *testing.T) {
	s := Shortcut{Watch: map[uint32]bool{0x76: true}}
	if f, sw := s.Key(0x76, true, false); f || sw {
		t.Fatal("another program is in front: the key is its own")
	}
	if f, sw := s.Key('W', true, true); f || sw {
		t.Fatal("not a key of ours")
	}
	if f, sw := s.Key(0x76, true, true); !f || !sw {
		t.Fatal()
	}
	if f, sw := s.Key(0x76, true, false); f || !sw {
		t.Fatal("it repeats, and the box is in front now")
	}
	s.Watch = nil // the vote ended with the key down
	if _, sw := s.Key(0x76, false, true); !sw {
		t.Fatal("who did not see it go down must not see it go up")
	}
	if f, sw := s.Key(0x76, true, true); f || sw {
		t.Fatal("no longer watched")
	}
}

// Enter opens the box and sends, and a letter that opens it can be written in it.
func TestOpenerIsWritten(t *testing.T) {
	k := Keys{Opener: vkEnter}
	k.Open([]uint32{vkEnter})
	k.Letter('o')
	if a := k.Down(vkEnter, false, false); a != Send {
		t.Error("Enter does not send what it opened:", a)
	}
	if k.Up(vkEnter) != Back {
		t.Error("the game does not get the keyboard back")
	}
	k = Keys{Opener: 'T'}
	k.Open([]uint32{'T', 'W'})
	if k.Ignored('T') || !k.Ignored('W') || k.Down('T', false, false) != Nothing {
		t.Error("the letter that opens is not one to write")
	}
}
