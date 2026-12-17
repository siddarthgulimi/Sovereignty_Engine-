// Sovereignty Engine Suite: a single desktop application in which the
// Sovereignty Engine (cross-cloud transmission flagger, cloud storage auditor,
// Degree of Sovereignty scoring and flag-history analysis) is embedded behind
// per-app credentials, segregated workspaces and usage quotas.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/panaceavista/sovereignty-suite/internal/api"
	"github.com/panaceavista/sovereignty-suite/internal/store"
	"github.com/panaceavista/sovereignty-suite/internal/webui"
)

const version = "3.0.0"

// defaultDataDir is where state, logs and backups live:
//
//	Windows: %LOCALAPPDATA%\SovereigntyEngineSuite
//	macOS:   ~/Library/Application Support/SovereigntyEngineSuite
//	Linux:   ~/.config/SovereigntyEngineSuite
//
// SOVEREIGNTY_DATA overrides it; -portable keeps data next to the program.
func defaultDataDir(portable bool) string {
	if v := os.Getenv("SOVEREIGNTY_DATA"); v != "" {
		return v
	}
	if portable {
		if exe, err := os.Executable(); err == nil {
			return filepath.Join(filepath.Dir(exe), "data")
		}
		return "data"
	}
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "SovereigntyEngineSuite")
		}
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "SovereigntyEngineSuite")
	}
	return "sovereignty-data"
}

// migrateLegacy moves state written by earlier builds (%APPDATA%) to the new folder once.
func migrateLegacy(dir string) string {
	if runtime.GOOS != "windows" {
		return ""
	}
	old := os.Getenv("APPDATA")
	if old == "" {
		return ""
	}
	oldState := filepath.Join(old, "SovereigntyEngineSuite", "sovereignty-state.json")
	newState := filepath.Join(dir, "sovereignty-state.json")
	if _, err := os.Stat(newState); err == nil {
		return ""
	}
	b, err := os.ReadFile(oldState)
	if err != nil {
		return ""
	}
	if os.WriteFile(newState, b, 0o600) != nil {
		return ""
	}
	return oldState
}

// alreadyRunning reports whether another copy of the suite answers on the port.
func alreadyRunning(listen string, port int) bool {
	c := http.Client{Timeout: 800 * time.Millisecond}
	host := listen
	if host == "0.0.0.0" || host == "" {
		host = "127.0.0.1"
	}
	resp, err := c.Get(fmt.Sprintf("http://%s/api/v1/health", net.JoinHostPort(host, fmt.Sprint(port))))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var h struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	return json.NewDecoder(resp.Body).Decode(&h) == nil && h.Status == "ok" && h.Version != ""
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func openFolder(dir string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	_ = cmd.Start()
}

func main() {
	port := flag.Int("port", 8790, "port to listen on (a free port is chosen if busy)")
	listen := flag.String("listen", "127.0.0.1", "address to bind; keep 127.0.0.1 unless you need LAN access")
	data := flag.String("data", "", "data folder (default: %LOCALAPPDATA%\\SovereigntyEngineSuite)")
	portable := flag.Bool("portable", false, "keep data in a 'data' folder next to the program")
	noBrowser := flag.Bool("no-browser", false, "do not open the browser")
	reset := flag.Bool("reset-demo", false, "back up and delete saved state, then re-create the demo workspace")
	showVer := flag.Bool("version", false, "print version")
	openData := flag.Bool("open-data", false, "open the data folder in the file manager and exit")
	flag.Parse()
	if *showVer {
		fmt.Println("Sovereignty Engine Suite", version)
		return
	}
	dir := *data
	if dir == "" {
		dir = defaultDataDir(*portable)
	}
	if *openData {
		_ = os.MkdirAll(dir, 0o700)
		openFolder(dir)
		return
	}
	for _, sub := range []string{"", "logs", "backups"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			fatal(nil, "cannot create data folder %s: %v", dir, err)
		}
	}
	logf, _ := os.OpenFile(filepath.Join(dir, "logs", "sovereignty-engine.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	var out io.Writer = os.Stdout
	if logf != nil {
		defer logf.Close()
		out = io.MultiWriter(os.Stdout, logf)
		log.SetOutput(out)
	}
	say := func(a ...any) { fmt.Fprintln(out, a...) }

	// a second launch (Start menu clicked twice) just opens the running copy
	if !*reset && alreadyRunning(*listen, *port) {
		url := fmt.Sprintf("http://127.0.0.1:%d/", *port)
		say("  Sovereignty Engine Suite is already running at", url)
		if !*noBrowser {
			openBrowser(url)
		}
		time.Sleep(1500 * time.Millisecond)
		return
	}

	statePath := filepath.Join(dir, "sovereignty-state.json")
	if *reset {
		if b, err := os.ReadFile(statePath); err == nil {
			bk := filepath.Join(dir, "backups", "sovereignty-state-"+time.Now().Format("20060102-150405")+".json")
			_ = os.WriteFile(bk, b, 0o600)
			say("  Previous state backed up to", bk)
		}
		os.Remove(statePath)
	}
	migrated := migrateLegacy(dir)
	say("==================================================================")
	say("  SOVEREIGNTY ENGINE SUITE", version)
	say("  Embedded engine | ATAG | per-app workspaces | quotas | flag history")
	say("==================================================================")
	if migrated != "" {
		say("  Moved data from", migrated)
	}
	t0 := time.Now()
	st, seeded, err := store.Open(statePath)
	if err != nil {
		fatal(out, "cannot open state %s: %v", statePath, err)
	}
	if seeded {
		say("  First run: demo workspace created in", time.Since(t0).Round(time.Millisecond))
	}
	stop := make(chan struct{})
	go st.AutoSave(3*time.Second, stop)

	srv := &api.Server{S: st, Web: webui.FS(), Version: version, Started: time.Now()}
	ln, err := net.Listen("tcp", net.JoinHostPort(*listen, fmt.Sprint(*port)))
	if err != nil {
		ln, err = net.Listen("tcp", net.JoinHostPort(*listen, "0"))
		if err != nil {
			fatal(out, "cannot listen: %v", err)
		}
	}
	p := ln.Addr().(*net.TCPAddr).Port
	url := fmt.Sprintf("http://127.0.0.1:%d/", p)
	say("  Open      :", url)
	say("  Data      :", dir)
	say("  Demo login: admin / Sovereign@2026  (more on the sign-in page)")
	say("  Keep this window open while you use the app. Close it or press Ctrl+C to stop.")
	say()
	if !*noBrowser {
		go func() { time.Sleep(700 * time.Millisecond); openBrowser(url) }()
	}
	hs := &http.Server{Handler: srv.Routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := hs.Serve(ln); err != nil && err != http.ErrServerClosed {
			fatal(out, "server stopped: %v", err)
		}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	say("\n  Saving and shutting down…")
	close(stop)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	hs.Shutdown(ctx)
	if err := st.Save(); err != nil {
		log.Printf("save failed: %v", err)
	}
}

// fatal prints the error and, on Windows, keeps the console open so a user
// who double-clicked the program can read it.
func fatal(out io.Writer, format string, a ...any) {
	if out == nil {
		out = os.Stderr
	}
	fmt.Fprintf(out, "\n  ERROR: "+format+"\n", a...)
	if runtime.GOOS == "windows" {
		fmt.Fprintln(out, "  Press Enter to close this window.")
		fmt.Scanln()
	}
	os.Exit(1)
}
