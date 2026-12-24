package ui

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Maderaojen/tessera-janus/internal/platform"
	"github.com/Maderaojen/tessera-janus/internal/profile"
	"github.com/Maderaojen/tessera-janus/internal/provider"
	"github.com/Maderaojen/tessera-janus/internal/text"
	"github.com/Maderaojen/tessera-janus/internal/validation"
)

const (
	enterAltScreen = "\x1b[?1049h\x1b[?25l\x1b[2J"
	exitAltScreen  = "\x1b[?25h\x1b[?1049l"
)

type Section struct {
	Source string
	Rows   []string
}

// FormatSections formats native and janus profiles for plain non-TTY output.
func FormatSections(items []profile.ListItem) []Section {
	width := 8
	for _, it := range items {
		if len(it.Provider) > width {
			width = len(it.Provider)
		}
	}
	grouped := map[string][]string{"native": {}, "janus": {}}
	for _, it := range items {
		row := fmt.Sprintf("%-*s  %-20s  %s", width, it.Provider, it.Name, it.Home)
		grouped[it.Source] = append(grouped[it.Source], row)
	}
	return []Section{
		{Source: "native", Rows: grouped["native"]},
		{Source: "janus", Rows: grouped["janus"]},
	}
}

func RunDashboard(svc *profile.Service) int {
	if !platform.IsTerminal(os.Stdin) || !platform.IsTerminal(os.Stdout) || os.Getenv("TERM") == "dumb" {
		return runPlain(svc)
	}
	return runTUI(svc)
}

func runPlain(svc *profile.Service) int {
	t := text.New()
	items, err := svc.ListAll()
	if err != nil {
		fmt.Fprintln(os.Stderr, validation.Printable(t.Error(err)))
		return 1
	}
	fmt.Println("Janus")
	for _, sec := range FormatSections(items) {
		title := t.Get("section-profiles")
		if sec.Source == "native" {
			title = t.Get("section-usual")
		}
		fmt.Println(title)
		for _, r := range sec.Rows {
			fmt.Printf("  %s\n", validation.Printable(r))
		}
	}
	return 0
}

func runTUI(svc *profile.Service) int {
	state, err := NewAppState(svc)
	if err != nil {
		fmt.Fprintln(os.Stderr, validation.Printable(text.New().Error(err)))
		return 1
	}

	// Before the terminal is changed, so that nothing ends Janus without the way back.
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer signal.Stop(sigCh)

	tty, err := OpenTerminal()
	if err != nil {
		return runPlain(svc)
	}

	inAltScreen := false
	enter := func() {
		if !inAltScreen {
			fmt.Fprint(os.Stdout, enterAltScreen)
			inAltScreen = true
		}
	}
	leave := func() {
		if inAltScreen {
			fmt.Fprint(os.Stdout, exitAltScreen)
			inAltScreen = false
		}
	}

	enter()
	defer func() {
		leave()
		tty.Restore()
	}()

	draw := func() {
		sz := tty.Size()
		frame := Render(state, sz.Width, sz.Height)
		fmt.Fprint(os.Stdout, frame)
	}

	draw()

	for {
		select {
		case <-sigCh:
			return 0
		case <-tty.ResizeCh():
			draw()
		case <-tty.ErrCh():
			return 1
		case ev := <-tty.KeysCh():
			act := state.Update(ev)
			switch act.Kind {
			case ActionInstall:
				leave()
				tty.Restore()
				installErr := provider.Install(act.Provider)
				next, openErr := OpenTerminal()
				if openErr != nil {
					fmt.Fprintln(os.Stderr, openErr)
					return 1
				}
				tty = next
				state.installationDone(act.Provider, installErr)
				enter()
				draw()
			case ActionQuit:
				return 0
			case ActionLaunchProfile, ActionLaunchNative:
				leave()
				tty.Restore()
				signal.Stop(sigCh)

				launchErr := execTarget(svc, act)
				if launchErr != nil {
					var exitErr interface{ ExitCode() int }
					if errors.As(launchErr, &exitErr) {
						return exitErr.ExitCode()
					}
					fmt.Fprintln(os.Stderr, validation.Printable(state.Text.Error(launchErr)))
					return 1
				}
				return 0
			default:
				draw()
			}
		}
	}
}

func execTarget(svc *profile.Service, act Action) error {
	if act.Kind == ActionLaunchNative {
		return svc.RunNative(act.Provider)
	}
	return svc.Run(act.Name, nil)
}
