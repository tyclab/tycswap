//go:build windows

package authfile

import "github.com/tyclab/tycswap/internal/wincred"

type systemLiveKeyring struct{}

func winTarget(service, account string) string { return service + ":" + account }

func (systemLiveKeyring) Get(service, account string) (string, bool, error) {
	blob, found, err := wincred.GetTarget(winTarget(service, account))
	if err != nil || !found {
		return "", found, err
	}
	return string(blob), true, nil
}

func (systemLiveKeyring) Set(service, account, value string) error {
	return wincred.SetTarget(winTarget(service, account), account, []byte(value))
}
