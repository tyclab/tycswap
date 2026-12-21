//go:build linux

package procdetect

import (
	"errors"
	"os"
	"reflect"
	"testing"
)

func TestRunningAgyPIDs(t *testing.T) {
	orig, origSelf := ListProcesses, selfName
	defer func() { ListProcesses, selfName = orig, origSelf }()
	selfName = "renamed-tycswap-build"

	ListProcesses = func() ([]Proc, error) {
		return []Proc{
			{PID: 1, PPID: 0, Command: "zsh"},
			{PID: 2, PPID: 0, Command: "/usr/local/bin/tycswap"},
			{PID: 101, PPID: 1, Command: "/home/user/.local/bin/agy"},
			{PID: 102, PPID: 1, Command: `C:\Users\user\AppData\Local\Programs\agy\agy.EXE`},
			{PID: 103, PPID: 1, Command: "/usr/local/bin/antigravity-cli"},
			{PID: 104, PPID: 1, Command: "/tmp/agy-workspace/bash"},
			{PID: 105, PPID: 1, Command: "codex"},
			{PID: 106, PPID: 2, Command: "agy"},
			{PID: 107, PPID: 101, Command: "agy"},
			{PID: 108, PPID: 1, Command: "/Users/John Doe/.local/bin/agy"},
			{PID: 109, PPID: 9999, Command: "agy"},
			{PID: 3, PPID: 0, Command: "tycswap_v0.31.0"},
			{PID: 4, PPID: 0, Command: `C:\Users\user\Downloads\tycswap_v0.31.0_windows_amd64.exe`},
			{PID: 5, PPID: 0, Command: "renamed-tycswap"},
			{PID: 110, PPID: 3, Command: "agy"},
			{PID: 111, PPID: 4, Command: "agy.exe"},
			{PID: 112, PPID: 5, Command: "agy"},
		}, nil
	}
	// 106 is tycswap's quota read, 107 agy's background updater; 109's parent has
	// exited; 110 to 112 are quota reads of a tycswap under its release asset's
	// name (Linux comm cut to 15 characters, Windows) and under this program's own
	// name cut to 15 characters.
	if got, want := RunningAgyPIDs(), []int{101, 102, 103, 108, 109}; !reflect.DeepEqual(got, want) {
		t.Fatalf("RunningAgyPIDs() = %v, want %v", got, want)
	}

	ListProcesses = func() ([]Proc, error) { return nil, errors.New("ps failed") }
	if got := RunningAgyPIDs(); len(got) != 0 {
		t.Fatalf("expected empty slice on error, got %v", got)
	}
}

// Windows runs AGY.EXE as agy and TYCSWAP.EXE as tycswap; Linux tells the cases apart.
func TestRunningAgyPIDsFoldsCaseWhereTheFileSystemDoes(t *testing.T) {
	orig, origSelf, origFold := ListProcesses, selfName, foldCase
	defer func() { ListProcesses, selfName, foldCase = orig, origSelf, origFold }()
	selfName = "renamed-build"
	ListProcesses = func() ([]Proc, error) {
		return []Proc{
			{PID: 6, PPID: 0, Command: `C:\Tools\TYCSWAP.EXE`},
			{PID: 120, PPID: 1, Command: `C:\Tools\AGY.EXE`},
			{PID: 121, PPID: 6, Command: "Agy.exe"},
		}, nil
	}
	for fold, want := range map[bool][]int{true: {120}, false: {}} {
		foldCase = fold
		if got := RunningAgyPIDs(); !reflect.DeepEqual(got, want) {
			t.Fatalf("foldCase %v: RunningAgyPIDs() = %v, want %v", fold, got, want)
		}
	}
}

// tycswap's own quota read is no session, also when ps names this process
// otherwise (a symlink's name, a test binary).
func TestRunningAgyPIDsSkipsThisProcessChild(t *testing.T) {
	orig, origSelf := ListProcesses, selfName
	defer func() { ListProcesses, selfName = orig, origSelf }()
	selfName = "renamed-build"
	ListProcesses = func() ([]Proc, error) {
		return []Proc{{PID: os.Getpid(), PPID: 1, Command: "swap-link"}, {PID: 130, PPID: os.Getpid(), Command: "agy"}}, nil
	}
	if got := RunningAgyPIDs(); len(got) != 0 {
		t.Fatalf("RunningAgyPIDs() = %v counts this process's own quota read", got)
	}
}

// The real process listing finds this process with its parent, on every platform CI runs.
func TestListProcessesFindsThisProcess(t *testing.T) {
	rows, err := listProcesses()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range rows {
		if p.PID == os.Getpid() {
			t.Logf("found pid %d, parent %d, %q among %d processes", p.PID, p.PPID, p.Command, len(rows))
			if p.PPID != os.Getppid() || p.Command == "" {
				t.Fatalf("this process = %+v, want parent %d", p, os.Getppid())
			}
			return
		}
	}
	t.Fatalf("pid %d not among %d processes", os.Getpid(), len(rows))
}

func TestParsePS(t *testing.T) {
	got := parsePS("  201     1 /Users/John Doe/.local/bin/agy\n 202 201 agy\r\n\n garbage\n 203 1 tycswap\n")
	want := []Proc{{201, 1, "/Users/John Doe/.local/bin/agy"}, {202, 201, "agy"}, {203, 1, "tycswap"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parsePS = %+v", got)
	}
}
