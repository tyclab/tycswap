//go:build linux

package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

type backgroundApp interface {
	Exited() (bool, error)
}

var spawnBackgroundApp = spawnDetachedApp

var appRunning = appIsRunning

var (
	backgroundStartWait = 8 * time.Second
	backgroundPoll      = 100 * time.Millisecond
)

func startBackgroundApp(prog string, s ioStreams) int {
	name := brandName()
	if appRunning() {
		fmt.Fprintln(s.out, name+" is already running — its icon is in the tray.")
		return 0
	}
	exe := exePath()
	if exe == "" {
		errorTo(s.err, "Could not locate the "+name+" binary; start it with `"+prog+" app`.")
		return 1
	}
	logPath := appLogPath()
	child, err := spawnBackgroundApp(exe, logPath)
	if err != nil {
		errorTo(s.err, "Could not start "+name+" in the background: "+err.Error()+". Run `"+prog+" app` to see it in the foreground.")
		return 1
	}
	deadline := time.Now().Add(backgroundStartWait)
	for {
		if appRunning() {
			fmt.Fprintln(s.out, name+" is running in the background — its icon is in the tray.")
			fmt.Fprintln(s.out, "Log: "+logPath)
			return 0
		}
		if done, werr := child.Exited(); done {
			msg := name + " stopped right after starting"
			if werr != nil {
				msg += " (" + werr.Error() + ")"
			}
			errorTo(s.err, msg+".")
			if tail := logTail(logPath, 5); tail != "" {
				fmt.Fprintln(s.err, tail)
			}
			fmt.Fprintln(s.err, "Full log: "+logPath)
			return 1
		}
		if time.Now().After(deadline) {
			fmt.Fprintln(s.out, name+" is starting in the background; if no icon appears, see "+logPath+".")
			return 0
		}
		time.Sleep(backgroundPoll)
	}
}

func logTail(path string, n int) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	const window = 16 << 10
	if fi, err := f.Stat(); err == nil && fi.Size() > window {
		if _, err := f.Seek(fi.Size()-window, io.SeekStart); err != nil {
			return ""
		}
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		return ""
	}
	var lines []string
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

type processApp struct {
	done chan struct{}
	err  error
}

func watchProcess(p *os.Process) *processApp {
	a := &processApp{done: make(chan struct{})}
	go func() {
		st, err := p.Wait()
		switch {
		case err != nil:
			a.err = err
		case !st.Success():
			a.err = errors.New(st.String())
		}
		close(a.done)
	}()
	return a
}

func (a *processApp) Exited() (bool, error) {
	select {
	case <-a.done:
		return true, a.err
	default:
		return false, nil
	}
}
