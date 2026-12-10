//go:build windows

package procdetect

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// listProcesses reads a Toolhelp snapshot: tasklist shows no parent, and
// tycswap's own quota reads are told apart by theirs.
func listProcesses() ([]Proc, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = windows.CloseHandle(snap) }()
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var rows []Proc
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		rows = append(rows, Proc{PID: int(e.ProcessID), PPID: int(e.ParentProcessID), Command: windows.UTF16ToString(e.ExeFile[:])})
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return rows, nil
}
