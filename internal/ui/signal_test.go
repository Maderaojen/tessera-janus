//go:build linux

package ui

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/Maderaojen/tessera-janus/internal/profile"
)

// TestPanelForSignals is the panel the test below starts, not a test itself.
func TestPanelForSignals(t *testing.T) {
	if os.Getenv("JANUS_TEST_PANEL") != "1" {
		t.Skip("started by TestSignalsLeaveTheTerminalAsItWas")
	}
	svc, err := profile.NewService()
	if err != nil {
		t.Fatal(err)
	}
	os.Exit(runTUI(svc))
}

func TestSignalsLeaveTheTerminalAsItWas(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		t.Run(sig.String(), func(t *testing.T) {
			setupUITestService(t)
			master, slave := openPTY(t)
			before := sttyOf(t, slave)

			cmd := exec.Command(os.Args[0], "-test.run=^TestPanelForSignals$")
			cmd.Env = append(os.Environ(), "JANUS_TEST_PANEL=1", "TERM=xterm")
			cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			output := make(chan string, 256)
			go func() {
				buf := make([]byte, 8192)
				for {
					n, err := master.Read(buf)
					if err != nil {
						return
					}
					output <- string(buf[:n])
				}
			}()
			seen := waitOutput(t, output, "", "JANUS")
			if sttyOf(t, slave) == before {
				t.Fatal("the panel did not take the terminal")
			}
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			_ = cmd.Wait()
			if got := sttyOf(t, slave); got != before {
				t.Errorf("terminal is %s, was %s", got, before)
			}
			waitOutput(t, output, seen, exitAltScreen)
		})
	}
}

func waitOutput(t *testing.T, output <-chan string, seen, want string) string {
	t.Helper()
	timeout := time.After(20 * time.Second)
	for !strings.Contains(seen, want) {
		select {
		case more := <-output:
			seen += more
		case <-timeout:
			t.Fatalf("no %q in %q", want, seen)
		}
	}
	return seen
}

func sttyOf(t *testing.T, tty *os.File) string {
	t.Helper()
	cmd := exec.Command("stty", "-g")
	cmd.Stdin = tty
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func openPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip("no pseudo terminals here")
	}
	t.Cleanup(func() { _ = master.Close() })
	var unlock, number int32
	for request, value := range map[uintptr]*int32{syscall.TIOCSPTLCK: &unlock, syscall.TIOCGPTN: &number} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), request, uintptr(unsafe.Pointer(value))); errno != 0 {
			t.Fatal(errno)
		}
	}
	slave, err = os.OpenFile("/dev/pts/"+strconv.Itoa(int(number)), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = slave.Close() })
	return master, slave
}
