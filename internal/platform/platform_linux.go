//go:build linux

package platform

import (
	"os"
	"strings"
)

var (
	containerDockerEnvPath = "/.dockerenv"
	containerCgroupPath    = "/proc/1/cgroup"
	containerMountinfoPath = "/proc/self/mountinfo"
)

var (
	cgroupSubstrings    = []string{"docker", "lxc", "containerd", "kubepods"}
	mountinfoSubstrings = []string{"docker", "overlay"}
)

// RunningInContainer probes CONTAINER/container env, /.dockerenv,
// /proc/1/cgroup and /proc/self/mountinfo.
func RunningInContainer() bool {
	if os.Getenv("CONTAINER") != "" || os.Getenv("container") != "" {
		return true
	}
	if fileExists(containerDockerEnvPath) {
		return true
	}
	if fileContainsAny(containerCgroupPath, cgroupSubstrings) {
		return true
	}
	if fileContainsAny(containerMountinfoPath, mountinfoSubstrings) {
		return true
	}
	return false
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func fileContainsAny(path string, subs []string) bool {
	if !fileExists(path) {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	content := string(data)
	for _, s := range subs {
		if strings.Contains(content, s) {
			return true
		}
	}
	return false
}
