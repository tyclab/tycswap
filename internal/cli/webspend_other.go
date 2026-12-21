//go:build !linux

package cli

import (
	agyswitcher "github.com/tyclab/tycswap/internal/agy/switcher"
	codexswitcher "github.com/tyclab/tycswap/internal/codex/switcher"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/web"
)

// spendDeps is empty off Linux: the Spend & Pace view is the Linux server's.
func spendDeps(*core.Switcher, *codexswitcher.Switcher, *agyswitcher.Switcher, func(string)) web.SpendDeps {
	return web.SpendDeps{}
}
