// Package update knows this program's version and gets newer ones from the project's releases on GitHub. Only final
// versions are ever offered, never one published for testing. Nothing about the player is sent: it is the same request a
// browser makes to open the page.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Version is of this program. The release it goes in is called "v" + Version, and has the program as Asset. Release
// builds may override it with -ldflags -X so the tag and the binary can never disagree.
var Version = "1.0.1" // x-release-please-version

// Built is when this file was built, as yyyyMMddHHmm in UTC; "" in a build made by hand. Two files of one version
// can differ (a test file and the final one of the same release): the later one is the one to keep.
var Built = ""

// NewerBuild tells whether this file was built after the installed one of the same version, whose mark is
// installed ("" when it was installed before files had one).
func NewerBuild(installed string) bool { return Built != "" && Built > installed }

const (
	Asset   = "RE-NASCIDO.exe"
	page    = "https://api.github.com/repos/juliocesar-jc/re-nascido/releases?per_page=100" // the most GitHub gives, so test versions don't push the last final one out
	maxSize = 200 << 20
)

// Shown is a version as people read it: "1.0.0 RC2".
func Shown(v string) string {
	n, rc, is := strings.Cut(strings.TrimPrefix(v, "v"), "-rc")
	if is {
		n += " RC" + rc
	}
	return n
}

// final is the only shape of tag that players are offered.
var final = regexp.MustCompile(`^v\d{1,6}\.\d{1,6}\.\d{1,6}$`)

// form also reads release candidates: the program that is running, or the installed one, may be one.
var form = regexp.MustCompile(`^v?(\d{1,6})\.(\d{1,6})\.(\d{1,6})(?:-rc(\d{0,6}))?$`)

// parse gives the numbers of a version, with a release candidate below the final one. ok = it is a version of ours.
func parse(v string) (n [4]int, ok bool) {
	m := form.FindStringSubmatch(v)
	if m == nil {
		return n, false
	}
	for i := range 3 {
		n[i], _ = strconv.Atoi(m[i+1])
	}
	n[3] = 1 << 30
	if strings.Contains(v, "-rc") {
		if n[3], _ = strconv.Atoi(m[4]); n[3] == 0 {
			n[3] = 1 // the first one is just "-rc"
		}
	}
	return n, true
}

// Newer tells whether a is after b. What is not a version is before all of them.
func Newer(a, b string) bool {
	x, okX := parse(a)
	y, okY := parse(b)
	if !okX || !okY {
		return okX && !okY
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// ErrNotPublic: GitHub answered, but nobody outside the project can see its page yet.
var ErrNotPublic = errors.New("the page of the project is not public")

// Release is a newer final version that can be downloaded.
type Release struct {
	Version string
	url     string
	sum     string // SHA-256, as GitHub worked it out when the file was sent
	size    int64
}

var client = http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 5 || !trusted(r.URL) {
		return errors.New("the download went somewhere else")
	}
	return nil
}}

// trusted: only GitHub, only encrypted.
func trusted(u *url.URL) bool {
	h := u.Hostname()
	return u.Scheme == "https" && (h == "github.com" || h == "api.github.com" || strings.HasSuffix(h, ".githubusercontent.com"))
}

func get(ctx context.Context, address, accept string) (*http.Response, error) {
	u, err := url.Parse(address)
	if err != nil || !trusted(u) {
		return nil, errors.New("not an address of the project")
	}
	q, _ := http.NewRequestWithContext(ctx, "GET", address, nil)
	q.Header.Set("Accept", accept)
	q.Header.Set("User-Agent", "RE-NASCIDO")
	r, err := client.Do(q)
	if err != nil {
		return nil, err
	}
	if r.StatusCode != http.StatusOK {
		r.Body.Close()
		if r.StatusCode == http.StatusNotFound {
			return nil, ErrNotPublic
		}
		return nil, fmt.Errorf("GitHub answered %d", r.StatusCode)
	}
	return r, nil
}

// Latest looks for a final version after current. nil without an error = this is the newest.
func Latest(ctx context.Context, current string) (*Release, error) {
	ctx, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	r, err := get(ctx, page, "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	return choose(b, current)
}

func choose(list []byte, current string) (*Release, error) {
	var all []struct {
		Tag        string `json:"tag_name"`
		Draft      bool
		Prerelease bool
		Assets     []struct {
			Name   string
			Size   int64
			Digest string
			URL    string `json:"browser_download_url"`
		}
	}
	if err := json.Unmarshal(list, &all); err != nil {
		return nil, err
	}
	var best *Release
	for _, r := range all {
		// The mark on GitHub and the tag are checked apart: a slip in one of them must not reach players.
		if r.Draft || r.Prerelease || !final.MatchString(r.Tag) || !Newer(r.Tag, current) || best != nil && !Newer(r.Tag, best.Version) {
			continue
		}
		for _, a := range r.Assets {
			sum, ok := strings.CutPrefix(a.Digest, "sha256:")
			if a.Name == Asset && ok && len(sum) == 64 && a.Size > 0 && a.Size <= maxSize {
				best = &Release{strings.TrimPrefix(r.Tag, "v"), a.URL, sum, a.Size}
			}
		}
	}
	return best, nil
}

// Download saves the program in file, which only exists afterwards if every byte is the one that was published.
func (r *Release) Download(ctx context.Context, file string) error {
	ctx, done := context.WithTimeout(ctx, 20*time.Minute)
	defer done()
	resp, err := get(ctx, r.url, "application/octet-stream")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return r.keep(resp.Body, file)
}

func (r *Release) keep(from io.Reader, file string) error {
	f, err := os.Create(file + ".parte")
	if err != nil {
		return err
	}
	defer os.Remove(file + ".parte")
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(from, r.size+1))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if n != r.size || !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), r.sum) {
		return errors.New("o arquivo baixado não é igual ao publicado")
	}
	return os.Rename(file+".parte", file)
}
