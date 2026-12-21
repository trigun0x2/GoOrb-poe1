//go:build windows

package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"

	"github.com/ward-sentry/GoOrb/internal/desktop"
)

//go:embed LICENSE
var license string

func main() {
	var opts desktop.Options
	console := flag.Bool("ping-trade", false, "Display trade diagnostics from the running tray process")
	licenses := flag.Bool("licenses", false, "Show GoOrb and third-party licenses and exit")
	flag.BoolVar(&opts.Demo, "demo", false, "Open a sample without reading the clipboard")
	flag.BoolVar(&opts.Updated, "updated", false, "Signal readiness after installing an update")
	flag.BoolVar(&opts.TradeTest, "trade-test", false, "Use the default PoE 2 listing source for this session")
	flag.Parse()
	if *licenses {
		desktop.ShowLicenses(license)
		return
	}
	if *console {
		if err := desktop.TradeConsole(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := desktop.Run(opts); err != nil {
		os.Exit(1)
	}
}
