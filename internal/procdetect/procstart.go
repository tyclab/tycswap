//go:build linux

package procdetect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// procRoot is where /proc is mounted and machineIDPath the machine id
// Claude Code puts in a record's pidDomain; tests point them at fakes.
var procRoot, machineIDPath = "/proc", "/etc/machine-id"

// RecordAlive reports whether the process a Claude Code session record names
// still runs here. A record whose pidDomain names another machine or PID
// namespace does not: its PID counts there, and here names an unrelated process
// or thread. Otherwise the PID must still have the recorded start time, field
// 22 of /proc/<pid>/stat (SES-6). Without procStart, or where /proc or this
// process's own domain cannot be read, IsPIDAlive decides.
func RecordAlive(pid int, procStart any, pidDomain string) bool {
	if pid <= 1 {
		return false
	}
	local := pidDomain == ""
	if !local {
		own, known := ownDomain()
		if known && pidDomain != own {
			return false
		}
		local = known
	}
	if want := procStartText(procStart); want != "" && local {
		if got, ok := ProcStartTime(pid); ok {
			return got == want
		}
	}
	return IsPIDAlive(pid)
}

// A foreign record or an unreadable process stamp cannot establish ownership.
// Unlike RecordAlive, this path never falls back to kill(pid, 0).
func localRecordStart(pid int, record map[string]any) (string, bool) {
	if value, present := record["pidDomain"]; present {
		domain, valid := value.(string)
		if !valid || !sameNamespace(domain) {
			return "", false
		}
	}
	start, ok := ProcStartTime(pid)
	if !ok || pid <= 1 {
		return "", false
	}
	value, present := record["procStart"]
	return start, !present || procStartText(value) == start
}

// ProcStartTime is field 22 of <procRoot>/<pid>/stat. The command name, field
// 2, may hold spaces and parentheses, so fields count from its last ")".
func ProcStartTime(pid int) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "stat"))
	if err != nil {
		return "", false
	}
	s := string(raw)
	end := strings.LastIndexByte(s, ')')
	if end < 0 {
		return "", false
	}
	fields := strings.Fields(s[end+1:])
	if len(fields) < 20 || !digits(fields[19]) {
		return "", false
	}
	return fields[19], true
}

// sameNamespace reports whether a record's pidDomain is this process's. A
// record without one is taken as local.
func sameNamespace(pidDomain string) bool {
	own, known := ownDomain()
	return pidDomain == "" || known && pidDomain == own
}

// ownDomain is this process's pidDomain as Claude Code writes it,
// "linux:<machine-id>:pid:[N]": the namespace inode alone repeats across
// machines.
func ownDomain() (string, bool) {
	ns, err := os.Readlink(filepath.Join(procRoot, "self", "ns", "pid"))
	if err != nil {
		return "", false
	}
	id, err := os.ReadFile(machineIDPath)
	machine := strings.TrimSpace(string(id))
	if err != nil || machine == "" {
		return "", false
	}
	return "linux:" + machine + ":" + ns, true
}

func procStartText(v any) string {
	var s string
	switch t := v.(type) {
	case string:
		s = t
	case json.Number:
		s = t.String()
	case float64:
		s = strconv.FormatFloat(t, 'f', -1, 64)
	}
	if !digits(s) {
		return ""
	}
	return s
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
