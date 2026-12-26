package panel

import (
	"encoding/json"
	"os"
	"slices"
	"sync"

	"reverse-offline/internal/door"
)

// maxFriends is how many people the list remembers. A room holds six, but not always the same six.
const maxFriends = 50

// Friend is someone the player let in once. ID is their key (see door.Key); "" = they come from the list of an older
// version, which only knew addresses, and get their key the next time they knock from that address.
type Friend struct {
	ID   string `json:"id,omitempty"`
	IP   string `json:"ip"` // where they were last
	Name string `json:"name"`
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
}

// open reads the list, or starts it with the one of an older version.
func (r *roster) open(file string, old []Friend) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.file = file
	if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &r.data) == nil {
		return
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
	if os.WriteFile(r.file+".tmp", b, 0o600) == nil {
		os.Rename(r.file+".tmp", r.file)
	}
}

func (r *roster) friends() []Friend {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.data.Friends)
}

// greet recognises who knocks, and notes the name and address they have now.
func (r *roster) greet(id, name, ip string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := slices.IndexFunc(r.data.Friends, func(f Friend) bool { return f.ID == id })
	if i < 0 {
		i = slices.IndexFunc(r.data.Friends, func(f Friend) bool { return f.ID == "" && f.IP == ip })
	}
	if i < 0 {
		return false
	}
	if now := (Friend{id, ip, name}); r.data.Friends[i] != now {
		r.put(i, now)
	}
	return true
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

// add lets someone in from now on. The oldest leaves when the list is full.
func (r *roster) add(f Friend) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if i := slices.IndexFunc(r.data.Friends, func(x Friend) bool { return x.ID == f.ID }); i >= 0 {
		r.put(i, f)
		return
	}
	if len(r.data.Friends) >= maxFriends {
		r.data.Friends = r.data.Friends[1:]
	}
	r.data.Friends = append(r.data.Friends, Friend{})
	r.put(len(r.data.Friends)-1, f)
}

// forget takes one person out and returns who it was.
func (r *roster) forget(id, name string) (Friend, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := slices.IndexFunc(r.data.Friends, func(f Friend) bool { return id != "" && f.ID == id || id == "" && f.ID == "" && f.Name == name })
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

// addHost notes a server that let this player in.
func (r *roster) addHost(id string) {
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
