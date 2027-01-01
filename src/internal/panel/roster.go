package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"renascido/internal/door"
	"renascido/internal/logx"
)

// maxFriends is how many people the list remembers. A room holds six, but not always the same six.
const maxFriends = 200

// What happens when someone on the list wants to come in.
const (
	accessFree  = ""      // they just do
	accessAsk   = "ask"   // the player is asked each time
	accessBlock = "block" // they do not, and nobody is asked
)

// seenEach is how often the file is written only to note when someone was last here.
const seenEach = 5 * time.Minute

// Friend is someone the player let in once, or whose server they were on. ID is their key (see door.Key); "" = they come from the list of an older
// version, which only knew addresses, and get their key the next time they knock from that address.
type Friend struct {
	ID   string `json:"id,omitempty"`
	IP   string `json:"ip"` // where they were last
	Name string `json:"name"`
	// Chosen by the player, only for this PC: how to call them, and whether they come in without asking.
	Nick   string `json:"nick,omitempty"`
	Access string `json:"access,omitempty"`
	Seen   int64  `json:"seen,omitempty"` // unix time they were last here, or this player there
}

// roster is who may come in, and the servers that let this player in. It has its own file and lock, because it changes
// while the settings are being edited.
type roster struct {
	mu   sync.Mutex
	file string
	data rosterData
}

type rosterData struct {
	Friends []Friend `json:"friends"`
	Hosts   []string `json:"hosts"` // keys
	Places  []Place  `json:"places,omitempty"`
	Muted   []string `json:"muted,omitempty"` // keys of who this player does not want to read
}

// open reads the list, or starts it with the one of an older version. A broken file is put aside, as file + ".broken", and
// one that cannot be read is left alone: then what changes is good until the program closes.
func (r *roster) open(file string, old []Friend) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.file = file
	var b []byte
	err := patiently(func() (err error) { b, err = os.ReadFile(file); return err })
	if err == nil {
		if err = json.Unmarshal(b, &r.data); err == nil {
			return
		}
		r.data = rosterData{}
		aside := file + ".broken"
		for n := 2; ; n++ {
			if _, no := os.Lstat(aside); errors.Is(no, fs.ErrNotExist) || n > 99 {
				break
			}
			aside = fmt.Sprintf("%s.broken-%d", file, n)
		}
		logx.Log("friends", "the list of friends is broken, and was put aside: %v", err)
		err = patiently(func() error { return os.Rename(file, aside) })
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		logx.Log("friends", "the list of friends could not be read: %v", err)
		r.file = ""
	}
	for _, f := range old {
		r.data.Friends = append(r.data.Friends, Friend{IP: f.IP, Name: door.CleanName(f.Name)})
	}
	r.save()
}

func (r *roster) save() {
	if r.file == "" {
		return
	}
	b, _ := json.MarshalIndent(r.data, "", " ")
	tmp := r.file + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = f.Write(b)
		// on the disk before it takes the place of the other: a PC that turns off in the middle keeps the list it had
		if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
			err = patiently(func() error { return os.Rename(tmp, r.file) })
		}
	}
	if err != nil {
		logx.Log("friends", "the list of friends was not saved: %v", err)
	}
}

// patiently tries again for a moment: another program, like an antivirus, may have the file open.
func patiently(f func() error) (err error) {
	for range 20 {
		if err = f(); err == nil || errors.Is(err, fs.ErrNotExist) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}

func (r *roster) friends() []Friend {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.data.Friends)
}

// at finds a person by key or, for the entries of an older version, by name; -1 = not on the list.
func (r *roster) at(id, name string) int {
	return slices.IndexFunc(r.data.Friends, func(f Friend) bool { return id != "" && f.ID == id || id == "" && f.ID == "" && f.Name == name })
}

// shown is the name the player gave someone, or their own.
func (r *roster) shown(id, name string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if i := r.at(id, name); i >= 0 && r.data.Friends[i].Nick != "" {
		return r.data.Friends[i].Nick
	}
	return name
}

// greet recognises who knocks, and notes the name and address they have now. It returns how they come in; known =
// false when they are not on the list.
func (r *roster) greet(id, name, ip string) (access string, known bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := slices.IndexFunc(r.data.Friends, func(f Friend) bool { return f.ID == id })
	if i < 0 {
		i = slices.IndexFunc(r.data.Friends, func(f Friend) bool { return f.ID == "" && f.IP == ip })
	}
	if i < 0 {
		return "", false
	}
	was := r.data.Friends[i]
	if was.Access == accessBlock {
		return accessBlock, true // a blocked person changes nothing, not even their name or address
	}
	now := was
	now.ID, now.IP, now.Name = id, ip, name
	if t := time.Now().Unix(); t-was.Seen > int64(seenEach/time.Second) {
		now.Seen = t
	}
	if was != now {
		r.put(i, now)
	}
	return was.Access, true
}

// put changes one entry. An address belongs to one person at a time.
func (r *roster) put(i int, f Friend) {
	for k := range r.data.Friends {
		if r.data.Friends[k].IP == f.IP {
			r.data.Friends[k].IP = ""
		}
	}
	r.data.Friends[i] = f
	r.save()
}

// add puts someone on the list, or notes where they are now. How they come in is not changed for who is already there.
// When the list is full, the one seen the longest ago leaves; who is blocked stays.
func (r *roster) add(f Friend) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f.Seen = time.Now().Unix()
	if i := r.at(f.ID, f.Name); i >= 0 {
		was := r.data.Friends[i]
		f.Nick, f.Access = was.Nick, was.Access
		if f.IP == "" { // they came by a direct link
			f.IP = was.IP
		}
		r.put(i, f)
		return
	}
	if len(r.data.Friends) >= maxFriends {
		oldest := -1
		for i, x := range r.data.Friends {
			if x.Access != accessBlock && (oldest < 0 || x.Seen < r.data.Friends[oldest].Seen) {
				oldest = i
			}
		}
		r.data.Friends = slices.Delete(r.data.Friends, max(oldest, 0), max(oldest, 0)+1)
	}
	r.data.Friends = append(r.data.Friends, Friend{})
	r.put(len(r.data.Friends)-1, f)
}

// change sets what the player chose for one person. nil = as it is.
func (r *roster) change(id, name string, nick, access *string) (Friend, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.at(id, name)
	if i < 0 {
		return Friend{}, false
	}
	f := &r.data.Friends[i]
	if nick != nil {
		if f.Nick = door.CleanName(*nick); strings.TrimSpace(*nick) == "" || f.Nick == f.Name {
			f.Nick = ""
		}
	}
	if access != nil {
		f.Access = *access
	}
	r.save()
	return *f, true
}

// forget takes one person out and returns who it was.
func (r *roster) forget(id, name string) (Friend, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.at(id, name)
	if i < 0 {
		return Friend{}, false
	}
	f := r.data.Friends[i]
	r.data.Friends = slices.Delete(r.data.Friends, i, i+1)
	r.save()
	return f, true
}

func (r *roster) knowsHost(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Contains(r.data.Hosts, id)
}

// addHost notes a server that let this player in, and puts who hosts it on the list. They still have to ask before
// coming here.
func (r *roster) addHost(f Friend) {
	r.mu.Lock()
	new := r.at(f.ID, "") < 0
	r.mu.Unlock()
	r.add(f)
	ask, id := accessAsk, f.ID
	if new {
		r.change(id, "", nil, &ask)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if slices.Contains(r.data.Hosts, id) {
		return
	}
	if len(r.data.Hosts) >= maxFriends {
		r.data.Hosts = r.data.Hosts[1:]
	}
	r.data.Hosts = append(r.data.Hosts, id)
	r.save()
}
