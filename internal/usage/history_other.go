//go:build !linux

package usage

// historySink is Linux-only: quota history is kept by the Linux server.
type historySink struct{}

func (s *Store) EnableHistory(string) {}

func (s *Store) RetireHistory(Identity) {}

func (s *Store) bind([]string, map[string]Identity) map[string]string { return nil }

func (s *Store) observe(map[string]FetchRecord, map[string]Identity, map[string]string, float64) {}
