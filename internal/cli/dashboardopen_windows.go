//go:build windows

package cli

func publishRemoteConnection(string, string) (func(), error) {
	return func() {}, nil
}
