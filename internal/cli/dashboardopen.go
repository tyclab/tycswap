package cli

import (
	"fmt"
	"io"
	"net/url"
	"os"
)

func openTrayDashboard(launch func() (string, error), out io.Writer, show string) error {
	u, err := launch()
	if err != nil {
		return err
	}
	if show != "" {
		u += "&show=" + url.QueryEscape(show)
	}
	if err := openBrowser(u); err != nil {
		outputPlace := appLogPath()
		if f, ok := out.(*os.File); ok && isTTY(f) {
			outputPlace = "the terminal running " + brandName() + " app"
		}
		fmt.Fprintln(out, "Dashboard: "+u)
		return fmt.Errorf("open the Dashboard address from %s in your browser (%v)", outputPlace, err)
	}
	return nil
}
