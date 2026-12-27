package achievements

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == Argument { // this test program playing the part of the launcher's copy
		os.Exit(Helper(os.Args[2:], os.Stdout))
	}
	os.Exit(m.Run())
}

// RENASCIDO_STEAM_API=<folder> talks to the steam_api64.dll in it. It is meant for a folder with an emulator and a list
// of its own, never for the player's Steam: it gives and takes back achievements.
func TestSteam(t *testing.T) {
	dir := os.Getenv("RENASCIDO_STEAM_API")
	s := Steam{Exe: os.Args[0], Dir: t.TempDir()}
	if _, err := s.List(); err == nil {
		t.Error("answered without a library")
	}
	if dir == "" {
		t.Skip()
	}
	s.Dir = dir
	list, err := s.List()
	if err != nil || len(list) != Count {
		t.Fatal(list, err)
	}
	t.Log(list)
	list, err = s.Set(map[string]bool{"6": true, "3": true, "9": false})
	if err != nil || !list[5].Earned || !list[2].Earned || list[8].Earned || list[5].When == 0 {
		t.Fatal(list, err)
	}
	if list, err = s.List(); err != nil || !list[5].Earned {
		t.Fatal("it did not last", list, err)
	}
	if list, err = s.Set(map[string]bool{"6": false, "3": false}); err != nil || list[5].Earned {
		t.Fatal(list, err)
	}
}
