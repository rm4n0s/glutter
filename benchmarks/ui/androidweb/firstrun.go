package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/glutter/internal/androidtest"
)

// node is an element of the screen, from uiautomator's dump: its text (or description), whether it is a switch and whether it
// is on, and the center of its bounds.
type node struct {
	text    string
	checked bool
	toggle  bool
	x, y    int
}

var (
	nodeRE   = regexp.MustCompile(`<node [^>]*>`)
	attrRE   = regexp.MustCompile(`([a-z-]+)="([^"]*)"`)
	boundsRE = regexp.MustCompile(`\[(\d+),(\d+)\]\[(\d+),(\d+)\]`)
)

// screen dumps the elements of the screen.
func screen(shell func(...string) string) []node {
	var xml string
	for range 4 { // uiautomator gives nothing while the screen animates: again, after a moment
		if xml = shell("uiautomator dump /sdcard/ui.xml >/dev/null && cat /sdcard/ui.xml"); strings.Contains(xml, "<node ") {
			break
		}
		time.Sleep(time.Second)
	}
	return parseNodes(xml)
}

// parseNodes reads the elements of a screen from uiautomator's dump.
func parseNodes(xml string) []node {
	var out []node
	for _, n := range nodeRE.FindAllString(xml, -1) {
		a := map[string]string{}
		for _, m := range attrRE.FindAllStringSubmatch(n, -1) {
			a[m[1]] = m[2]
		}
		b := boundsRE.FindStringSubmatch(a["bounds"])
		if b == nil {
			continue
		}
		x0, _ := strconv.Atoi(b[1])
		y0, _ := strconv.Atoi(b[2])
		x1, _ := strconv.Atoi(b[3])
		y1, _ := strconv.Atoi(b[4])
		text := a["text"]
		if text == "" {
			text = a["content-desc"]
		}
		out = append(out, node{text: text, checked: a["checked"] == "true", toggle: a["checkable"] == "true",
			x: (x0 + x1) / 2, y: (y0 + y1) / 2})
	}
	return out
}

// firstRun takes a browser through the screens of its first start, which come back at each start of the emulator (its data is
// wiped). Firefox: its data choices (Manage settings) are switched off before Continue, which accepts its Terms of Use (the
// owner's choice of 2026-12-07); every later offer is declined. Chrome: its flags file skips most of it; an offer is declined.
// With SHOTS set, each screen is saved, as a PNG and as the list of its elements.
func firstRun(ctx context.Context, emu *androidtest.Emulator, shell func(...string) string, b browser) {
	_ = shell("am", "force-stop", b.pkg)
	_ = shell("am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", "about:blank", "-n", b.pkg+"/"+b.activity)
	time.Sleep(5 * time.Second)
	decline := []string{"Not now", "No thanks", "Skip", "Maybe later", "Not Now", "NO THANKS", "Got it", "Close", "Cancel"}
	managed, chosen := false, false // the data choices opened, and closed with their switches off
	for step := range 20 {
		nodes := screen(shell)
		if dir := os.Getenv("SHOTS"); dir != "" {
			if png, err := emu.ADB.Screencap(ctx); err == nil {
				_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s-first-%02d.png", b.name, step)), png, 0o644)
			}
			var sb strings.Builder
			for _, n := range nodes {
				fmt.Fprintf(&sb, "%q toggle=%v checked=%v at %d,%d\n", n.text, n.toggle, n.checked, n.x, n.y)
			}
			_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s-first-%02d.txt", b.name, step)), []byte(sb.String()), 0o644)
		}
		find := func(text string) (node, bool) {
			for _, n := range nodes {
				if n.text == text || strings.HasSuffix(n.text, " "+text) {
					return n, true
				}
			}
			return node{}, false
		}
		tap := func(n node, why string) {
			fmt.Fprintf(os.Stderr, "%s first run: %s (%q)\n", b.name, why, n.text)
			_ = shell("input", "tap", strconv.Itoa(n.x), strconv.Itoa(n.y))
			time.Sleep(2 * time.Second)
		}
		if b.name == "firefox" && !managed {
			for _, n := range nodes {
				if strings.Contains(n.text, "Manage settings") {
					// The link is a part of a paragraph, the end of its second line: its place in Firefox 161 on the
					// emulator's 1080x2400 screen, from the center of the paragraph.
					n.x, n.y = n.x+296, n.y-33
					tap(n, "open the data choices")
					managed = true
					break
				}
			}
			if managed {
				continue
			}
		}
		if managed && !chosen {
			if n, ok := firstOn(nodes); ok {
				tap(n, "switch off")
				continue
			}
		}
		acted := false
		for _, text := range append(decline, "Done", "Continue") {
			if (text == "Continue" || text == "Done") && b.name == "firefox" && !managed {
				break // never accept before the data choices are off
			}
			if n, ok := find(text); ok {
				if text == "Done" {
					chosen = true
				}
				tap(n, "answer")
				acted = true
				break
			}
		}
		if acted {
			continue
		}
		if n, ok := find("Navigate up"); ok && managed {
			tap(n, "back")
			continue
		}
		fmt.Fprintf(os.Stderr, "%s first run: done after %d screens\n", b.name, step)
		return
	}
}

// firstOn returns the first switch that is on.
func firstOn(nodes []node) (node, bool) {
	for _, n := range nodes {
		if n.toggle && n.checked {
			return n, true
		}
	}
	return node{}, false
}
