// Package logx is the shared logger: timestamped lines to stdout and logs/requests.log.
package logx

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	mu   sync.Mutex
	file io.Writer
	left int64     // bytes this run may still write
	out  io.Writer = os.Stdout
)

const (
	keepLog = 20 << 20  // a log bigger than this is put aside on the next start
	maxLog  = 200 << 20 // most one run may write
)

// SetOutput sends the lines that would go to stdout to w instead.
func SetOutput(w io.Writer) {
	mu.Lock()
	out = w
	mu.Unlock()
}

// Open starts appending to <dir>/requests.log.
func Open(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	name := filepath.Join(dir, "requests.log")
	if st, err := os.Stat(name); err == nil && st.Size() > keepLog {
		os.Rename(name, name+".1") // keep one old log
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	mu.Lock()
	if c, ok := file.(io.Closer); ok {
		c.Close()
	}
	file, left = f, maxLog
	mu.Unlock()
	return nil
}

// Log writes one (possibly multi-line) entry: "[time] [who] line", continuation lines indented.
func Log(who, format string, args ...any) {
	msg := strings.TrimRight(fmt.Sprintf(format, args...), "\n")
	ts := time.Now().Format("2006-01-02T15:04:05.000")
	lines := strings.Split(msg, "\n")
	var b strings.Builder
	for i, l := range lines {
		if i == 0 {
			fmt.Fprintf(&b, "[%s] [%s] %s\n", ts, who, l)
		} else {
			fmt.Fprintf(&b, "    %s\n", l)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if file != nil {
		if left -= int64(b.Len()); left < 0 {
			return // a player must not be able to fill the disk
		}
		io.WriteString(file, b.String())
	}
	io.WriteString(out, b.String())
}

// Close stops logging to the file (tests: Windows cannot delete an open file).
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if c, ok := file.(io.Closer); ok {
		c.Close()
	}
	file = nil
}
