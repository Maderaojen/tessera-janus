//go:build windows

package ui

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	modKernel32Win          = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode      = modKernel32Win.NewProc("GetConsoleMode")
	procSetConsoleMode      = modKernel32Win.NewProc("SetConsoleMode")
	procGetConsoleScreenBuf = modKernel32Win.NewProc("GetConsoleScreenBufferInfo")
	procReadConsoleInputW   = modKernel32Win.NewProc("ReadConsoleInputW")
)

const (
	enableVirtualTerminalProcessing = 0x0004
	enableProcessedInput            = 0x0001
	enableLineInput                 = 0x0002
	enableEchoInput                 = 0x0004
	enableWindowInput               = 0x0008
	keyEventRecord                  = 0x0001
	windowBufferSizeEvent           = 0x0004
)

type coord struct {
	X int16
	Y int16
}

type smallRect struct {
	Left   int16
	Top    int16
	Right  int16
	Bottom int16
}

type consoleScreenBufferInfo struct {
	Size              coord
	CursorPosition    coord
	Attributes        uint16
	Window            smallRect
	MaximumWindowSize coord
}

type inputRecord struct {
	EventType uint16
	_         uint16
	Event     [16]byte
}

type keyEvent struct {
	KeyDown         int32
	RepeatCount     uint16
	VirtualKeyCode  uint16
	VirtualScanCode uint16
	UnicodeChar     uint16
	ControlKeyState uint32
}

type Terminal struct {
	inHandle  syscall.Handle
	outHandle syscall.Handle
	inMode    uint32
	outMode   uint32
	restored  bool
	resizeCh  chan os.Signal
	keysCh    chan KeyEvent
	errCh     chan error
	stopCh    chan struct{}
}

func OpenTerminal() (*Terminal, error) {
	inH := syscall.Handle(os.Stdin.Fd())
	outH := syscall.Handle(os.Stdout.Fd())

	var inMode, outMode uint32
	if r, _, err := procGetConsoleMode.Call(uintptr(inH), uintptr(unsafe.Pointer(&inMode))); r == 0 {
		return nil, err
	}
	if r, _, err := procGetConsoleMode.Call(uintptr(outH), uintptr(unsafe.Pointer(&outMode))); r == 0 {
		return nil, err
	}

	newInMode := (inMode &^ (enableLineInput | enableEchoInput | enableProcessedInput)) | enableWindowInput
	if r, _, err := procSetConsoleMode.Call(uintptr(inH), uintptr(newInMode)); r == 0 {
		return nil, err
	}
	newOutMode := outMode | enableVirtualTerminalProcessing
	_, _, _ = procSetConsoleMode.Call(uintptr(outH), uintptr(newOutMode))

	t := &Terminal{
		inHandle:  inH,
		outHandle: outH,
		inMode:    inMode,
		outMode:   outMode,
		resizeCh:  make(chan os.Signal, 4),
		keysCh:    make(chan KeyEvent, 32),
		errCh:     make(chan error, 1),
		stopCh:    make(chan struct{}),
	}
	go t.readLoop()
	return t, nil
}

func (t *Terminal) Size() TermSize {
	var info consoleScreenBufferInfo
	if r, _, _ := procGetConsoleScreenBuf.Call(uintptr(t.outHandle), uintptr(unsafe.Pointer(&info))); r == 0 {
		return TermSize{Width: 80, Height: 24}
	}
	w := int(info.Window.Right - info.Window.Left + 1)
	h := int(info.Window.Bottom - info.Window.Top + 1)
	if w <= 0 || h <= 0 {
		return TermSize{Width: 80, Height: 24}
	}
	return TermSize{Width: w, Height: h}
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
	if t.restored {
		return
	}
	t.restored = true
	close(t.stopCh)
	_, _, _ = procSetConsoleMode.Call(uintptr(t.inHandle), uintptr(t.inMode))
	_, _, _ = procSetConsoleMode.Call(uintptr(t.outHandle), uintptr(t.outMode))
}

func (t *Terminal) readLoop() {
	var rec inputRecord
	var readCount uint32
	for {
		select {
		case <-t.stopCh:
			return
		default:
		}
		r, _, err := procReadConsoleInputW.Call(
			uintptr(t.inHandle),
			uintptr(unsafe.Pointer(&rec)),
			1,
			uintptr(unsafe.Pointer(&readCount)),
		)
		if r == 0 || readCount == 0 {
			if err != nil {
				select {
				case t.errCh <- err:
				default:
				}
			}
			return
		}
		if rec.EventType == windowBufferSizeEvent {
			select {
			case t.resizeCh <- os.Interrupt:
			default:
			}
			continue
		}
		if rec.EventType != keyEventRecord {
			continue
		}
		ke := (*keyEvent)(unsafe.Pointer(&rec.Event[0]))
		if ke.KeyDown == 0 {
			continue
		}
		ev := translateWinKey(ke)
		if ev.Kind != KeyNone {
			select {
			case t.keysCh <- ev:
			case <-t.stopCh:
				return
			}
		}
	}
}

func translateWinKey(ke *keyEvent) KeyEvent {
	switch ke.VirtualKeyCode {
	case 0x26:
		return KeyEvent{Kind: KeyUp}
	case 0x28:
		return KeyEvent{Kind: KeyDown}
	case 0x25:
		return KeyEvent{Kind: KeyLeft}
	case 0x27:
		return KeyEvent{Kind: KeyRight}
	case 0x0D:
		return KeyEvent{Kind: KeyEnter}
	case 0x1B:
		return KeyEvent{Kind: KeyEsc}
	case 0x08:
		return KeyEvent{Kind: KeyBackspace}
	case 0x09:
		return KeyEvent{Kind: KeyTab}
	case 0x2E:
		return KeyEvent{Kind: KeyDelete}
	case 0x24:
		return KeyEvent{Kind: KeyHome}
	case 0x23:
		return KeyEvent{Kind: KeyEnd}
	}
	if ke.UnicodeChar == 0x03 {
		return KeyEvent{Kind: KeyCtrlC}
	}
	if ke.UnicodeChar >= 0x20 {
		return KeyEvent{Kind: KeyRune, Rune: rune(ke.UnicodeChar)}
	}
	return KeyEvent{Kind: KeyNone}
}
