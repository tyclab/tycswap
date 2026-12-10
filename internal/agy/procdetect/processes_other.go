//go:build !windows

package procdetect

func listProcesses() ([]Proc, error) {
	// -ww: no column width cuts a long path short.
	out, err := runCommand("ps", "-ww", "-axo", "pid=,ppid=,comm=")
	if err != nil {
		return nil, err
	}
	return parsePS(out), nil
}
