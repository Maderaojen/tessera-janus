//go:build !windows

package ui

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

type Terminal struct {
	ttyFile   *os.File
	savedMode string
	mu        sync.Mutex
	restored  bool
	resizeCh  chan os.Signal
	keysCh    chan KeyEvent
	errCh     chan error
	stopCh    chan struct{}
	doneCh    chan struct{}
}

func OpenTerminal() (*Terminal, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}

	saveCmd := exec.Command("stty", "-g")
	saveCmd.Stdin = tty
	out, err := saveCmd.Output()
	if err != nil {
		_ = tty.Close()
		return nil, err
	}
	saved := string(bytes.TrimSpace(out))

	// Use min 0 time 1 (100ms read timeout) so readLoop wakes up cleanly on stopCh
	// without leaving a blocked read(/dev/tty) racing against child processes.
	rawCmd := exec.Command("stty", "raw", "-echo", "min", "0", "time", "1")
	rawCmd.Stdin = tty
	if err := rawCmd.Run(); err != nil {
		_ = tty.Close()
		return nil, err
	}

	t := &Terminal{
		ttyFile:   tty,
		savedMode: saved,
		resizeCh:  make(chan os.Signal, 4),
		keysCh:    make(chan KeyEvent, 32),
		errCh:     make(chan error, 1),
		stopCh:    make(chan struct{}),
		doneCh:    make(chan struct{}),
	}
	signal.Notify(t.resizeCh, syscall.SIGWINCH)
	go t.readLoop()
	return t, nil
}

func (t *Terminal) Size() TermSize {
	sz, _ := getTermSize(t.ttyFile.Fd())
	return sz
}

func (t *Terminal) ResizeCh() <-chan os.Signal {
	return t.resizeCh
}

func (t *Terminal) KeysCh() <-chan KeyEvent {
	return t.keysCh
}

func (t *Terminal) ErrCh() <-chan error {
	return t.errCh
}

func (t *Terminal) Restore() {
	t.mu.Lock()
	if t.restored {
		t.mu.Unlock()
		return
	}
	t.restored = true
	close(t.stopCh)
	t.mu.Unlock()

	<-t.doneCh
	signal.Stop(t.resizeCh)

	if t.savedMode != "" {
		cmd := exec.Command("stty", t.savedMode)
		cmd.Stdin = t.ttyFile
		if err := cmd.Run(); err != nil {
			sane := exec.Command("stty", "sane")
			sane.Stdin = t.ttyFile
			_ = sane.Run()
		}
	}
	_ = t.ttyFile.Close()
}

func (t *Terminal) readNextByte() (byte, bool) {
	var buf [1]byte
	for {
		select {
		case <-t.stopCh:
			return 0, false
		default:
		}
		n, err := t.ttyFile.Read(buf[:])
		if n > 0 {
			return buf[0], true
		}
		if err != nil {
			if errors.Is(err, syscall.EINTR) || errors.Is(err, io.EOF) {
				// On stty min 0 time 1, timeout returns 0 bytes (EOF in Go's os.File.Read).
				continue
			}
			if !errors.Is(err, os.ErrClosed) {
				select {
				case t.errCh <- err:
				default:
				}
			}
			return 0, false
		}
	}
}

func (t *Terminal) readByteTimeout(d time.Duration) (byte, bool) {
	deadline := time.Now().Add(d)
	var buf [1]byte
	for time.Now().Before(deadline) {
		select {
		case <-t.stopCh:
			return 0, false
		default:
		}
		n, err := t.ttyFile.Read(buf[:])
		if n > 0 {
			return buf[0], true
		}
		if err != nil && !errors.Is(err, syscall.EINTR) && !errors.Is(err, io.EOF) {
			return 0, false
		}
	}
	return 0, false
}

func (t *Terminal) readLoop() {
	defer close(t.doneCh)
	for {
		b, ok := t.readNextByte()
		if !ok {
			return
		}
		ev := t.decodeByte(b)
		if ev.Kind != KeyNone {
			select {
			case t.keysCh <- ev:
			case <-t.stopCh:
				return
			}
		}
	}
}

func (t *Terminal) decodeByte(b byte) KeyEvent {
	switch b {
	case 0x03: // Ctrl-C
		return KeyEvent{Kind: KeyCtrlC}
	case 0x0d, 0x0a:
		return KeyEvent{Kind: KeyEnter}
	case 0x09:
		return KeyEvent{Kind: KeyTab}
	case 0x7f, 0x08:
		return KeyEvent{Kind: KeyBackspace}
	case 0x1b:
		return t.decodeEscape()
	}
	if b < 0x20 {
		return KeyEvent{Kind: KeyNone}
	}
	if b < 0x80 {
		return KeyEvent{Kind: KeyRune, Rune: rune(b)}
	}
	buf := []byte{b}
	for !utf8.FullRune(buf) && len(buf) < 4 {
		nb, ok := t.readByteTimeout(120 * time.Millisecond)
		if !ok {
			return KeyEvent{Kind: KeyNone}
		}
		buf = append(buf, nb)
	}
	r, _ := utf8.DecodeRune(buf)
	if r == utf8.RuneError {
		return KeyEvent{Kind: KeyNone}
	}
	return KeyEvent{Kind: KeyRune, Rune: r}
}

func (t *Terminal) decodeEscape() KeyEvent {
	next, ok := t.readByteTimeout(120 * time.Millisecond)
	if !ok {
		return KeyEvent{Kind: KeyEsc}
	}
	if next != '[' && next != 'O' {
		return KeyEvent{Kind: KeyEsc}
	}

	var seq [8]byte
	seqLen := 0
	for seqLen < len(seq) {
		c, ok := t.readByteTimeout(120 * time.Millisecond)
		if !ok {
			return KeyEvent{Kind: KeyEsc}
		}
		seq[seqLen] = c
		seqLen++
		if c >= '@' && c <= '~' {
			break
		}
	}

	switch string(seq[:seqLen]) {
	case "A":
		return KeyEvent{Kind: KeyUp}
	case "B":
		return KeyEvent{Kind: KeyDown}
	case "C":
		return KeyEvent{Kind: KeyRight}
	case "D":
		return KeyEvent{Kind: KeyLeft}
	case "H":
		return KeyEvent{Kind: KeyHome}
	case "F":
		return KeyEvent{Kind: KeyEnd}
	case "3~":
		return KeyEvent{Kind: KeyDelete}
	case "1~", "7~":
		return KeyEvent{Kind: KeyHome}
	case "4~", "8~":
		return KeyEvent{Kind: KeyEnd}
	}
	return KeyEvent{Kind: KeyNone}
}
