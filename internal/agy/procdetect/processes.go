// Package procdetect finds running agy CLI sessions from the process table.
package procdetect

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/logging"
)

// Proc is one process: its PID, its parent's PID and its executable (a path or bare name).
type Proc struct {
	PID     int
	PPID    int
	Command string
}

var agyExecutables = map[string]bool{"agy": true, "antigravity-cli": true}

const listTimeout = 5 * time.Second

var Log *logging.Logger

var ListProcesses = listProcesses

var runCommand = func(argv ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).Output()
	return string(out), err
}

// parsePS reads `ps -ww -axo pid=,ppid=,comm=`; comm is the rest of the line, a
// macOS path may hold spaces.
func parsePS(out string) []Proc {
	var rows []Proc
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		pid, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		ppid, comm, _ := strings.Cut(strings.TrimSpace(rest), " ")
		p, err1 := strconv.Atoi(pid)
		pp, err2 := strconv.Atoi(ppid)
		if err1 != nil || err2 != nil || strings.TrimSpace(comm) == "" {
			continue
		}
		rows = append(rows, Proc{PID: p, PPID: pp, Command: strings.TrimSpace(comm)})
	}
	return rows
}

// foldCase: Windows and macOS find AGY.EXE or Tycswap under any case.
var foldCase = runtime.GOOS == "windows" || runtime.GOOS == "darwin"

func executableName(command string) string {
	name := strings.ReplaceAll(command, `\`, "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	if len(name) >= 4 && strings.EqualFold(name[len(name)-4:], ".exe") {
		name = name[:len(name)-4]
	}
	if foldCase {
		name = strings.ToLower(name)
	}
	return name
}

func isAgy(command string) bool { return agyExecutables[executableName(command)] }

// selfName is this program's executable name: a tycswap may run under its
// release asset's name (tycswap_<tag>_<os>_<arch>) or a name of its own.
var selfName = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return executableName(exe)
}()

// linuxCommLen is the length Linux cuts a process name to in ps's comm column.
const linuxCommLen = 15

func isTycswap(command string) bool {
	name := executableName(command)
	if strings.HasPrefix(name, "tycswap") {
		return true
	}
	return selfName != "" && (name == selfName || len(selfName) > linuxCommLen && name == selfName[:linuxCommLen])
}

// RunningAgyPIDs lists the agy sessions. An agy started by tycswap (a quota
// read) or by another agy (its background updater) holds no login it writes
// back, so it is no session.
func RunningAgyPIDs() (pids []int) {
	pids = []int{}
	defer func() {
		if r := recover(); r != nil {
			debugf("agy process detection failed: panic: %v", r)
			pids = []int{}
		}
	}()
	rows, err := ListProcesses()
	if err != nil {
		debugf("agy process detection failed: %T", err)
		return []int{}
	}
	parents := make(map[int]string, len(rows))
	for _, p := range rows {
		parents[p.PID] = p.Command
	}
	for _, p := range rows {
		if !isAgy(p.Command) || p.PPID == os.Getpid() {
			continue
		}
		if parent, ok := parents[p.PPID]; ok && (isAgy(parent) || isTycswap(parent)) {
			continue
		}
		pids = append(pids, p.PID)
	}
	return pids
}

func debugf(format string, a ...any) {
	if Log != nil {
		Log.Debugf(format, a...)
	}
}
