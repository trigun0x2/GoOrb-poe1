package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"golang.org/x/sys/windows"
)

func (a *application) openDiagnostics() {
	if a.offerClient == nil || a.diagnostics != nil || a.demo {
		return
	}
	done := make(chan error, 1)
	a.diagnostics = done
	ctx, h, client, lang := a.marketContext, a.hwnd, a.offerClient, a.language()
	base, league := a.cfg.ListingsURL, a.leagues.Name()
	go func() {
		done <- runDiagnostics(ctx, client, base, league, lang)
		postMessage.Call(h, wmDiagnosticsClosed, 0, 0)
	}()
}

// Closing an attached Windows console terminates its process. Give the console
// its own copy of the executable and keep the live client in the tray process.
func runDiagnostics(ctx context.Context, client *market.Client, base, league string, lang item.Language) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, exe, "-ping-trade")
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	ready, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// Wait for the console before spending a search. Only one ready signal
	// is accepted, even if the console stays open for a long time.
	var signal [1]byte
	if n, _ := ready.Read(signal[:]); n != 1 || signal[0] != '.' {
		return cmd.Wait()
	}
	pingCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	exited := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		cancel()
		exited <- err
	}()
	pages := json.NewEncoder(input)
	if pages.Encode(lang.Text("  Ping Trade · Checking POST /search…", "  Ping Trade · Проверяем POST /search…")) == nil {
		sample, pingErr := client.PingTrade(pingCtx, base, league)
		_ = pages.Encode(diagnosticsPage(base, sample, pingErr, lang))
	}
	err = <-exited
	if exit := new(exec.ExitError); errors.As(err, &exit) && uint32(exit.ExitCode()) == 0xc000013a {
		return nil // Console closed using the window's X or Ctrl+C.
	}
	return err
}

// TradeConsole signals readiness once and displays the report until closed.
func TradeConsole() error {
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		return errors.New("open Ping Trade from the tray")
	}
	if ok, _, err := kernel.NewProc("AllocConsole").Call(); ok == 0 {
		return fmt.Errorf("AllocConsole: %w", err)
	}
	kernel.NewProc("SetConsoleTitleW").Call(uintptr(unsafe.Pointer(wide("GoOrb  /  Ping Trade"))))
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err := windows.SetConsoleMode(windows.Handle(in.Fd()), windows.ENABLE_PROCESSED_INPUT); err != nil {
		_ = in.Close()
		return fmt.Errorf("console input: %w", err)
	}
	vt := windows.SetConsoleMode(windows.Handle(out.Fd()), windows.ENABLE_PROCESSED_OUTPUT|windows.ENABLE_WRAP_AT_EOL_OUTPUT|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
	closed := make(chan struct{})
	go func() {
		// CloseHandle waits for ReadConsole. Only the reader can close this
		// handle without blocking the main goroutine on parent disconnect.
		defer func() { _ = in.Close() }()
		defer close(closed)
		var key uint16
		var n uint32
		for windows.ReadConsole(windows.Handle(in.Fd()), &key, 1, &n, nil) == nil && n == 1 {
			if key == 27 || key == '0' {
				return
			}
		}
	}()
	decoder := json.NewDecoder(os.Stdin)
	colors := strings.NewReplacer(
		"│ OK  ", "│ \x1b[92mOK\x1b[0m  ",
		"│ WARN", "│ \x1b[93mWARN\x1b[0m",
		"│ SLOW", "│ \x1b[91mSLOW\x1b[0m",
		"│ FAIL", "│ \x1b[91mFAIL\x1b[0m",
	)
	if _, err := os.Stdout.Write([]byte{'.'}); err != nil {
		return err
	}
	pages := make(chan string)
	go func() {
		defer close(pages)
		var page string
		for decoder.Decode(&page) == nil {
			pages <- page
		}
	}()
	for {
		select {
		case <-closed:
			return nil
		case page, ok := <-pages:
			if !ok {
				return nil
			}
			if vt {
				page = "\x1b[2J\x1b[H" + colors.Replace(page)
			}
			if _, err := out.WriteString(page); err != nil {
				return err
			}
		}
	}
}
