package launcher

import (
	"fmt"
	"net/http"
	"runtime"
	"sync"
	"time"

	"github.com/jchv/go-webview2"
)

var (
	mu sync.Mutex
	wv webview2.WebView
)

func waitServer(port int) {
	url := fmt.Sprintf("http://127.0.0.1:%d/api/status", port)
	c := http.Client{Timeout: 500 * time.Millisecond}
	for i := 0; i < 60; i++ {
		if r, err := c.Get(url); err == nil {
			r.Body.Close()
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func Run(port int, title string, width, height int, onClose func()) {
	runtime.LockOSThread()

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  title,
			Width:  uint(width),
			Height: uint(height),
			Center: true,
		},
	})
	if w == nil {
		if onClose != nil {
			onClose()
		}
		return
	}

	mu.Lock()
	wv = w
	mu.Unlock()

	w.SetSize(width, height, webview2.HintNone)

	waitServer(port)
	w.Navigate(fmt.Sprintf("http://127.0.0.1:%d/", port))
	w.Run()

	mu.Lock()
	wv = nil
	mu.Unlock()

	w.Destroy()
	if onClose != nil {
		onClose()
	}
}

func Focus() bool {
	mu.Lock()
	w := wv
	mu.Unlock()
	if w == nil {
		return false
	}
	return true
}

func Running() bool {
	mu.Lock()
	defer mu.Unlock()
	return wv != nil
}
