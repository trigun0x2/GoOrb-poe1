package desktop

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Opt-in only. Exercise a release build in the current Windows session, with
// temporary settings and no simulated user input.
func TestReleaseIdle(t *testing.T) {
	if os.Getenv("GOORB_UI_TEST") != "1" {
		t.Skip("requires interactive desktop and GoOrb.exe")
	}
	dir := t.TempDir()
	// The distributed binary must work without the repository, fonts or EE2.
	binary, err := os.ReadFile(filepath.Join("..", "..", "GoOrb.exe"))
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "GoOrb.exe")
	if err := os.WriteFile(exe, binary, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "APPDATA="+dir)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := windows.EnumWindows(windows.NewCallback(func(h, _ uintptr) uintptr {
			if pid(h) == uint32(cmd.Process.Pid) {
				postMessage.Call(h, 0x10, 0, 0)
			}
			return 1
		}), nil); err != nil {
			t.Error(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			if err := cmd.Process.Kill(); err != nil {
				t.Error(err)
			} else if err := <-done; err != nil {
				t.Log("stopped timed-out process:", err)
			}
			t.Error("shutdown timeout")
		}
	}()
	var log struct {
		Time  time.Time
		Msg   string
		Faces []string
	}
	var loaded bool
	for time.Since(start) < 3*time.Second {
		data, err := os.ReadFile(filepath.Join(dir, "GoOrb-PoE1", "goorb.log"))
		if err == nil {
			for line := range bytes.Lines(data) {
				if json.Unmarshal(line, &log) != nil {
					continue
				}
				if log.Msg == "price check fonts" {
					loaded = len(log.Faces) == 2 && log.Faces[0] == "Montserrat" && log.Faces[1] == "Montserrat SemiBold"
				}
				if log.Msg == "ready" {
					break
				}
			}
		}
		if log.Msg == "ready" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if log.Msg != "ready" {
		t.Fatal("no ready log", log)
	}
	if !loaded {
		t.Fatal("standalone build did not load embedded fonts")
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, uint32(cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := windows.CloseHandle(proc); err != nil {
			t.Error(err)
		}
	}()
	cpu := func() time.Duration {
		var c, e, k, u windows.Filetime
		if err := windows.GetProcessTimes(proc, &c, &e, &k, &u); err != nil {
			t.Fatal(err)
		}
		return time.Duration(uint64(k.LowDateTime)+uint64(u.LowDateTime)+(uint64(k.HighDateTime)+uint64(u.HighDateTime))<<32) * 100
	}
	time.Sleep(500 * time.Millisecond)
	t0, c0 := time.Now(), cpu()
	time.Sleep(20 * time.Second)
	used, elapsed := cpu()-c0, time.Since(t0)
	var memory struct {
		Size, Faults     uint32
		Peak, WorkingSet uintptr
		Rest             [6]uintptr
	}
	memory.Size = uint32(unsafe.Sizeof(memory))
	if ok, _, err := kernel.NewProc("K32GetProcessMemoryInfo").Call(uintptr(proc), uintptr(unsafe.Pointer(&memory)), uintptr(memory.Size)); ok == 0 {
		t.Fatal(err)
	}
	t.Logf("launch to ready %v, working set %.2f MiB, CPU %v / %v = %.3f%% of one core", log.Time.Sub(start), float64(memory.WorkingSet)/(1<<20), used, elapsed, 100*float64(used)/float64(elapsed))
	if used >= elapsed/1000 || memory.WorkingSet > 50<<20 || log.Time.Sub(start) >= 500*time.Millisecond {
		t.Error("idle or startup target exceeded")
	}
}
