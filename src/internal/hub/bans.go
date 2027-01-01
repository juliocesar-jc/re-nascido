package hub

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

const (
	maxBans    = 2000
	maxBanFile = 4 << 20
)

// Ban keeps one key out. Who makes a new key comes back as somebody unknown: it is a door, not a wall.
type Ban struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason,omitempty"` // the person reads it
	By     string `json:"by,omitempty"`
	At     int64  `json:"at"`
	Until  int64  `json:"until,omitempty"` // unix time, 0 = forever
}

func (b Ban) over(now time.Time) bool { return b.Until != 0 && now.Unix() >= b.Until }

// Bans is the list of bans and its file.
type Bans struct {
	mu   sync.Mutex
	file string
	list []Ban
}

// OpenBans reads the list. "" = it is not kept anywhere. A broken file is put aside, as file + ".broken": the list can
// always be used, even with an error.
func OpenBans(file string) (*Bans, error) {
	b := &Bans{file: file}
	if file == "" {
		return b, nil
	}
	st, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return b, nil
	}
	var text []byte
	if err == nil {
		if st.Size() > maxBanFile {
			err = errors.New("the list of bans is too big")
		} else if text, err = os.ReadFile(file); err == nil {
			err = json.Unmarshal(text, &b.list)
		}
	}
	if err != nil {
		b.list = nil
		return b, errors.Join(err, swap(file, file+".broken"))
	}
	b.list = slices.DeleteFunc(b.list, func(x Ban) bool { return !validID(x.ID) })
	b.list = b.list[max(0, len(b.list)-maxBans):]
	for i := range b.list {
		x := &b.list[i]
		x.Name, x.Reason, x.By = CleanName(x.Name), Clean(x.Reason, MaxReason), Clean(x.By, MaxName)
	}
	return b, nil
}

func (b *Bans) find(id string, now time.Time) (Ban, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, x := range b.list {
		if x.ID == id && !x.over(now) {
			return x, true
		}
	}
	return Ban{}, false
}

// all is the list, the last one first.
func (b *Bans) all(now time.Time) []Ban {
	b.mu.Lock()
	defer b.mu.Unlock()
	r := slices.DeleteFunc(slices.Clone(b.list), func(x Ban) bool { return x.over(now) })
	slices.Reverse(r)
	return r
}

// add also changes the ban somebody already has.
func (b *Bans) add(x Ban, now time.Time) (saved bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.list = slices.DeleteFunc(b.list, func(y Ban) bool { return y.ID == x.ID || y.over(now) })
	if len(b.list) >= maxBans {
		b.list = slices.Delete(b.list, 0, 1)
	}
	b.list = append(b.list, x)
	return b.save()
}

func (b *Bans) remove(id string) (found, saved bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(b.list)
	b.list = slices.DeleteFunc(b.list, func(x Ban) bool { return x.ID == id })
	return len(b.list) < n, b.save()
}

// save replaces the file in one step: a PC that turns off in the middle keeps the list it had.
func (b *Bans) save() bool {
	if b.file == "" {
		return true
	}
	text, _ := json.MarshalIndent(b.list, "", " ")
	os.MkdirAll(filepath.Dir(b.file), 0o755)
	f, err := os.CreateTemp(filepath.Dir(b.file), "."+filepath.Base(b.file)+".new-*")
	if err != nil {
		return false
	}
	_, err = f.Write(text)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = swap(f.Name(), b.file)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err == nil
}

// swap renames; Windows refuses it while another program has the file open for a moment.
func swap(from, to string) (err error) {
	for range 10 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(3 * time.Millisecond)
	}
	return err
}
