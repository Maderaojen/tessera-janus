package ui

type KeyKind int

const (
	KeyNone KeyKind = iota
	KeyRune
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyEnter
	KeyEsc
	KeyBackspace
	KeyTab
	KeyCtrlC
	KeyDelete
	KeyHome
	KeyEnd
)

type KeyEvent struct {
	Kind KeyKind
	Rune rune
}

type TermSize struct {
	Width  int
	Height int
}
