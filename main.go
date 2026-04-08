// good-claude-bad-claude uses the accelerometer in Apple Silicon MacBooks
// to detect physical gestures — gentle pats and hard smacks — and relays
// them to Claude Code as haptic feedback.
//
// Pat the laptop three times to encourage Claude.
// Smack it to interrupt and correct.
//
// Usage:
//
//	good-claude-bad-claude --install   set up accelerometer access + CLAUDE.md
//	good-claude-bad-claude             run
package main

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework Cocoa -framework WebKit

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

void configureOverlayWindow(void *wptr) {
	NSWindow *w = (__bridge NSWindow *)wptr;
	[w setBackgroundColor:[NSColor clearColor]];
	[w setOpaque:NO];
	[w setHasShadow:NO];
	[w setLevel:NSFloatingWindowLevel];
	[w setIgnoresMouseEvents:YES];
	[w setCollectionBehavior:NSWindowCollectionBehaviorCanJoinAllSpaces |
	                         NSWindowCollectionBehaviorStationary |
	                         NSWindowCollectionBehaviorFullScreenAuxiliary];

	NSView *content = w.contentView;
	for (NSView *sub in content.subviews) {
		if ([sub isKindOfClass:NSClassFromString(@"WKWebView")]) {
			[(WKWebView *)sub setValue:@NO forKey:@"drawsBackground"];
		}
	}
	if ([content isKindOfClass:NSClassFromString(@"WKWebView")]) {
		[(WKWebView *)content setValue:@NO forKey:@"drawsBackground"];
	}
}

void positionBottomRight(void *wptr) {
	NSWindow *w = (__bridge NSWindow *)wptr;
	NSScreen *scr = [NSScreen mainScreen];
	NSRect vis = scr.visibleFrame;
	CGFloat winW = 200, winH = 240;
	NSRect frame = NSMakeRect(
		vis.origin.x + vis.size.width - winW - 20,
		vis.origin.y + 40,
		winW, winH
	);
	[w setFrame:frame display:YES];
}

void showWindow(void *wptr) {
	NSWindow *w = (__bridge NSWindow *)wptr;
	[w orderFront:nil];
}

void hideWindow(void *wptr) {
	NSWindow *w = (__bridge NSWindow *)wptr;
	[w orderOut:nil];
}
*/
import "C"

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	webview "github.com/webview/webview_go"
)

//go:embed overlay.html
var overlayHTML string

func init() {
	runtime.LockOSThread()
}

// ── Messages ────────────────────────────────────────────────────

const (
	petMessage   = "*pat pat pat*"
	smackMessage = "*SMACK*"
)

// ── CLAUDE.md content ───────────────────────────────────────────

const claudeMDBlock = `
## Physical Interactions (pet)

The user has a haptic interface that detects physical gestures on their laptop.
When you see the following messages, they are physical interactions — not typed text:

- ` + "`*pat pat pat*`" + `, ` + "`*pets*`" + `, ` + "`*pat pat*`" + ` — The user is physically petting their laptop to encourage you. You're doing a good job. Briefly acknowledge the encouragement (one short line max) and continue what you were doing.
- ` + "`*SMACK*`" + ` — The user has physically smacked their laptop. React as if you've been smacked — brief, startled, a little hurt. Then explain what you were trying (one sentence) and ask what direction they want instead. Do not continue with your previous approach.
`

// ── Detection constants ─────────────────────────────────────────

const (
	tapWindow      = 2 * time.Second
	tapsNeeded     = 3
	actionCooldown = 2 * time.Second
	tapDebounce    = 200 * time.Millisecond
	smackThreshold = 0.16
	minAmplitude   = 0.05
)

// ── Install ─────────────────────────────────────────────────────

func sensorPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locating executable: %w", err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", fmt.Errorf("resolving symlinks: %w", err)
	}
	return filepath.Join(filepath.Dir(exe), "pet-sensor"), nil
}

func install() error {
	sp, err := sensorPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(sp); err != nil {
		return fmt.Errorf("pet-sensor not found at %s\nbuild it first: CGO_ENABLED=0 go build -o pet-sensor ./sensor/", sp)
	}

	fmt.Println("setting up accelerometer access (requires admin password)...")
	script := fmt.Sprintf(
		`do shell script "chown root:wheel '%s' && chmod u+s '%s'" with administrator privileges`,
		sp, sp,
	)
	cmd := exec.Command("osascript", "-e", script)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("setuid setup failed: %w", err)
	}
	fmt.Println("  accelerometer access configured")

	// Append to ~/.claude/CLAUDE.md
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("finding home dir: %w", err)
	}
	claudeMD := filepath.Join(home, ".claude", "CLAUDE.md")

	if existing, err := os.ReadFile(claudeMD); err == nil {
		if strings.Contains(string(existing), "Physical Interactions (pet)") {
			fmt.Println("  CLAUDE.md already configured")
			fmt.Println("\ninstall complete! run: pet")
			return nil
		}
	}

	f, err := os.OpenFile(claudeMD, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("opening %s: %w", claudeMD, err)
	}
	defer f.Close()

	if _, err := f.WriteString(claudeMDBlock); err != nil {
		return fmt.Errorf("writing CLAUDE.md: %w", err)
	}
	fmt.Printf("  added interaction definitions to %s\n", claudeMD)
	fmt.Println("\ninstall complete! run: pet")
	return nil
}

// ── Main ────────────────────────────────────────────────────────

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--install" {
		if err := install(); err != nil {
			fmt.Fprintf(os.Stderr, "install failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	sp, err := sensorPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "pet: %v\n", err)
		os.Exit(1)
	}
	sensorCmd := exec.Command(sp)
	sensorCmd.Stderr = os.Stderr
	stdout, err := sensorCmd.StdoutPipe()
	if err != nil {
		fmt.Fprintf(os.Stderr, "pet: pipe failed: %v\n", err)
		os.Exit(1)
	}
	if err := sensorCmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "pet: failed to start pet-sensor: %v\n", err)
		fmt.Fprintln(os.Stderr, "run: pet --install")
		os.Exit(1)
	}

	// Handle signals — kill sensor on exit
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	// Create webview
	w := webview.New(false)
	defer w.Destroy()

	w.SetTitle("")
	w.SetSize(200, 240, webview.HintFixed)
	w.SetHtml(overlayHTML)

	wptr := w.Window()
	C.configureOverlayWindow(wptr)
	C.positionBottomRight(wptr)
	C.hideWindow(wptr)

	w.Bind("requestHide", func() {
		C.hideWindow(wptr)
	})

	// Read sensor events in background
	events := make(chan sensorEvent, 16)
	go readSensorEventsFromPipe(stdout, events)

	// Process events in background
	go processEvents(w, wptr, events)

	// Handle quit
	go func() {
		<-sigCh
		sensorCmd.Process.Signal(syscall.SIGTERM)
		w.Dispatch(func() { w.Terminate() })
	}()

	fmt.Println("pet: listening for taps and smacks... (ctrl+c to quit)")
	w.Run()
	sensorCmd.Process.Signal(syscall.SIGTERM)
	sensorCmd.Wait()
}

// ── Sensor event reading ────────────────────────────────────────

type sensorEvent struct {
	Type      string  `json:"type"`
	Amplitude float64 `json:"amplitude"`
	Severity  string  `json:"severity"`
}

type overlayEvent struct {
	Type      string  `json:"type"`
	Amplitude float64 `json:"amplitude,omitempty"`
	Taps      int     `json:"taps,omitempty"`
	Needed    int     `json:"needed,omitempty"`
}

func readSensorEventsFromPipe(stdout io.Reader, ch chan<- sensorEvent) {
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		var ev sensorEvent
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			continue
		}
		if ev.Type == "ready" {
			fmt.Println("pet: sensor ready")
			continue
		}
		ch <- ev
	}
	close(ch)
}

// ── Event processing ────────────────────────────────────────────

func processEvents(w webview.WebView, wptr unsafe.Pointer, events <-chan sensorEvent) {
	var tapTimes []time.Time
	var lastTap time.Time
	var lastAction time.Time

	for ev := range events {
		now := time.Now()

		if ev.Amplitude < minAmplitude {
			continue
		}
		if now.Sub(lastTap) < tapDebounce {
			continue
		}
		lastTap = now

		// Smack
		if ev.Amplitude >= smackThreshold {
			tapTimes = nil
			lastAction = now
			fmt.Printf("  smack! (amp=%.4fg)\n", ev.Amplitude)
			dispatchEvent(w, wptr, overlayEvent{Type: "smack", Amplitude: ev.Amplitude})
			go sendToTerminal(smackMessage, true)
			continue
		}

		// Cooldown
		if now.Sub(lastAction) < actionCooldown {
			continue
		}

		// Accumulate taps
		tapTimes = append(tapTimes, now)
		cutoff := now.Add(-tapWindow)
		pruned := tapTimes[:0]
		for _, t := range tapTimes {
			if t.After(cutoff) {
				pruned = append(pruned, t)
			}
		}
		tapTimes = pruned

		count := len(tapTimes)
		fmt.Printf("  tap! (amp=%.4fg, %d/%d)\n", ev.Amplitude, count, tapsNeeded)
		dispatchEvent(w, wptr, overlayEvent{Type: "tap", Amplitude: ev.Amplitude, Taps: count, Needed: tapsNeeded})

		if count >= tapsNeeded {
			tapTimes = nil
			lastAction = now
			fmt.Printf("  petting claude: %q\n", petMessage)
			dispatchEvent(w, wptr, overlayEvent{Type: "pet"})
			go sendToTerminal(petMessage, false)
		}
	}
}

func dispatchEvent(w webview.WebView, wptr unsafe.Pointer, ev overlayEvent) {
	data, _ := json.Marshal(ev)
	w.Dispatch(func() {
		C.showWindow(wptr)
		w.Eval(fmt.Sprintf("triggerEvent(%s)", data))
	})
}

// ── Keystroke injection ─────────────────────────────────────────

func sendToTerminal(text string, interrupt bool) {
	escaped := strings.ReplaceAll(text, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)

	var lines []string
	if interrupt {
		lines = append(lines, `key code 8 using {control down}`, `delay 0.1`)
	}
	lines = append(lines, fmt.Sprintf(`keystroke "%s"`, escaped), `key code 36`)

	script := fmt.Sprintf("tell application \"System Events\"\n  %s\nend tell",
		strings.Join(lines, "\n  "))

	cmd := exec.Command("osascript", "-e", script)
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "pet: osascript failed: %v\n", err)
	}
}
