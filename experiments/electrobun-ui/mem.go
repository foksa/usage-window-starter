package main

import (
	"bufio"
	"bytes"
	"os/exec"
	"strconv"
	"strings"
)

// Helper processes are XPC services launchd starts for the app, so they are not
// its children: WebKit's (WebContent, Networking, GPU) for the webview, Metal's
// shader compiler for Dawn. They are told apart from other apps' by being new:
// those running before the first open are the baseline and never counted. Another
// app starting a WebKit process during a run would be counted wrongly.
var helperNames = []string{"com.apple.WebKit.", "MTLCompilerService"}

type proc struct {
	pid    int
	rssKiB int64
	comm   string
}

func processes() []proc {
	out, err := exec.Command("ps", "-axo", "pid=,rss=,comm=").Output()
	if err != nil {
		return nil
	}
	var ps []proc
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 {
			continue
		}
		pid, _ := strconv.Atoi(f[0])
		kib, _ := strconv.ParseInt(f[1], 10, 64)
		ps = append(ps, proc{pid, kib, strings.Join(f[2:], " ")})
	}
	return ps
}

func isHelper(comm string) bool {
	for _, n := range helperNames {
		if strings.Contains(comm, n) {
			return true
		}
	}
	return false
}

func foreignHelpers() map[int]bool {
	m := map[int]bool{}
	for _, p := range processes() {
		if isHelper(p.comm) {
			m[p.pid] = true
		}
	}
	return m
}

// helperMemory sums the resident size of helpers not in the baseline.
func helperMemory(baseline map[int]bool) (kib int64, n int, names []string) {
	for _, p := range processes() {
		if isHelper(p.comm) && !baseline[p.pid] {
			kib += p.rssKiB
			n++
			names = append(names, p.comm[strings.LastIndex(p.comm, "/")+1:])
		}
	}
	return
}

func rss(pid int) int64 {
	for _, p := range processes() {
		if p.pid == pid {
			return p.rssKiB
		}
	}
	return 0
}
