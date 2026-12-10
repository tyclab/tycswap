//go:build !windows

package procdetect

func listProcesses() ([]Proc, error) {
	out, err := runCommand("ps", "-axo", "pid=,ppid=,comm=")
	if err != nil {
		return nil, err
	}
	return parsePS(out), nil
}
