package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Maderaojen/tessera-janus/internal/profile"
	"github.com/Maderaojen/tessera-janus/internal/text"
)

func setupUITestService(t *testing.T) *profile.Service {
	t.Helper()
	tmp := t.TempDir()
	realHome := filepath.Join(tmp, "home")
	cfgDir := filepath.Join(tmp, "config")
	binDir := filepath.Join(tmp, "bin")
	fakeBin := filepath.Join(tmp, "fake-cli")
	_ = os.MkdirAll(realHome, 0o700)
	_ = os.WriteFile(fakeBin, []byte("#!/usr/bin/env sh\necho ok\n"), 0o755)

	t.Setenv("HOME", realHome)
	t.Setenv("JANUS_LANG", "en")
	t.Setenv("JANUS_CONFIG_DIR", cfgDir)
	t.Setenv("JANUS_BIN_DIR", binDir)
	t.Setenv("JANUS_CLAUDE_BIN", fakeBin)
	t.Setenv("JANUS_CODEX_BIN", fakeBin)
	t.Setenv("JANUS_AGY_BIN", fakeBin)
	t.Setenv("JANUS_COPILOT_BIN", fakeBin)

	svc, err := profile.NewService()
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestDisplayWidthTruncateAndPad(t *testing.T) {
	if got := DisplayWidth("\x1b[38;5;117m◆ JANUS\x1b[0m"); got != 7 {
		t.Errorf("DisplayWidth with ANSI = %d, want 7", got)
	}
	if got := DisplayWidth("中文ab"); got != 6 {
		t.Errorf("DisplayWidth CJK = %d, want 6", got)
	}
	if got := Truncate("中文測試字串", 5); DisplayWidth(got) > 5 || !strings.HasSuffix(got, "…") {
		t.Errorf("Truncate CJK = %q (w=%d)", got, DisplayWidth(got))
	}
	if got := PadRight("\x1b[32m●\x1b[0m a", 6); DisplayWidth(got) != 6 {
		t.Errorf("PadRight ANSI width = %d, want 6", DisplayWidth(got))
	}
}

func TestInteractiveStateFlowsAndRenderBounds(t *testing.T) {
	svc := setupUITestService(t)
	state, err := NewAppState(svc)
	if err != nil {
		t.Fatal(err)
	}

	// Open Add wizard (press 'a'), pick provider 0 ('agy' is sorted first), enter name "work", accept default command
	state.Update(KeyEvent{Kind: KeyRune, Rune: 'a'})
	if state.Mode != ViewAdd || state.Add.Step != 0 {
		t.Fatalf("expected ViewAdd step 0, got mode=%d step=%d", state.Mode, state.Add.Step)
	}
	state.Update(KeyEvent{Kind: KeyEnter})
	if state.Add.Step != 1 {
		t.Fatalf("expected step 1, got %d (err=%s)", state.Add.Step, state.Add.ErrorMsg)
	}
	for _, r := range "work" {
		state.Update(KeyEvent{Kind: KeyRune, Rune: r})
	}
	state.Update(KeyEvent{Kind: KeyEnter})
	if state.Add.Step != 2 || state.Add.CommandName != "work" {
		t.Fatalf("expected step 2 cmd=work, got step=%d cmd=%q", state.Add.Step, state.Add.CommandName)
	}
	state.Update(KeyEvent{Kind: KeyEnter})
	if state.Mode != ViewDashboard {
		t.Fatalf("expected return to dashboard after create, got mode=%d err=%s", state.Mode, state.Add.ErrorMsg)
	}
	sel, ok := state.SelectedItem()
	if !ok || sel.Name != "work" || sel.Source != "janus" {
		t.Fatalf("expected newly created 'work' selected, got %+v", sel)
	}

	// Search filter '/'
	state.Update(KeyEvent{Kind: KeyRune, Rune: '/'})
	for _, r := range "work" {
		state.Update(KeyEvent{Kind: KeyRune, Rune: r})
	}
	if len(state.Filtered) != 1 || state.Filtered[0].Name != "work" {
		t.Fatalf("unexpected search filter result: %+v", state.Filtered)
	}
	state.Update(KeyEvent{Kind: KeyEsc})
	if len(state.Filtered) <= 1 {
		t.Fatalf("expected search clear on Esc")
	}

	// Detail modal 'i' and launch 'Enter'
	state.Update(KeyEvent{Kind: KeyRune, Rune: 'i'})
	if state.Mode != ViewDetail {
		t.Fatalf("expected ViewDetail")
	}
	act := state.Update(KeyEvent{Kind: KeyEnter})
	if act.Kind != ActionLaunchProfile || act.Name != "work" {
		t.Fatalf("expected launch action for work, got %+v", act)
	}

	// Doctor & Paths views
	state.Update(KeyEvent{Kind: KeyRune, Rune: 'c'})
	if state.Mode != ViewDoctor {
		t.Fatalf("expected ViewDoctor")
	}
	state.Update(KeyEvent{Kind: KeyEsc})
	state.Update(KeyEvent{Kind: KeyRune, Rune: 'p'})
	if state.Mode != ViewPaths {
		t.Fatalf("expected ViewPaths")
	}
	state.Update(KeyEvent{Kind: KeyEsc})

	// Render across multiple terminal sizes without overflowing width or line count
	for _, sz := range []TermSize{{60, 18}, {60, 19}, {80, 24}, {80, 25}, {120, 34}, {120, 35}} {
		state.Text = text.Of(text.Languages[sz.Height%2])
		for _, mode := range []ViewMode{ViewDashboard, ViewDetail, ViewAdd, ViewRemove, ViewDoctor, ViewPaths} {
			state.Mode = mode
			if mode == ViewRemove {
				state.Remove = RemoveModal{Item: sel, CanPurge: true}
			}
			frame := Render(state, sz.Width, sz.Height)
			body := strings.TrimPrefix(frame, "\x1b[H")
			rows := strings.Split(body, "\r\n")
			if len(rows) != sz.Height {
				t.Errorf("mode=%d size=%+v: got %d rows, want %d", mode, sz, len(rows), sz.Height)
			}
			for idx, r := range rows {
				clean := strings.TrimSuffix(r, "\x1b[K")
				if w := DisplayWidth(clean); w > sz.Width {
					t.Errorf("mode=%d size=%+v row %d overflowed: width=%d > %d (%q)", mode, sz, idx, w, sz.Width, StripANSI(clean))
				}
			}
		}
	}

	// Remove via UI modal (keep data)
	state.Mode = ViewDashboard
	state.Cursor = 0
	state.Update(KeyEvent{Kind: KeyRune, Rune: 'd'})
	if state.Mode != ViewRemove {
		t.Fatalf("expected ViewRemove")
	}
	state.Update(KeyEvent{Kind: KeyRune, Rune: 'y'})
	if state.Mode != ViewDashboard {
		t.Fatalf("expected return to dashboard after remove, err=%s", state.Remove.ErrorMsg)
	}
	if _, err := os.Stat(sel.Home); err != nil {
		t.Fatalf("expected default UI remove to preserve data dir: %v", err)
	}
}

func TestMissingProviderConfirmation(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("no automatic installer")
	}
	svc := setupUITestService(t)
	target := os.Getenv("JANUS_CLAUDE_BIN")
	t.Setenv("JANUS_CLAUDE_BIN", target+"-absent")
	s, err := NewAppState(svc)
	if err != nil {
		t.Fatal(err)
	}
	s.openAddWizard()
	found := false
	for i, p := range s.Add.Providers {
		if p.ID == "claude" {
			s.Add.ProviderIdx = i
			found = true
		}
	}
	if !found {
		t.Fatal("missing claude")
	}
	enter := KeyEvent{Kind: KeyEnter}
	if s.Update(enter).Kind != ActionNone || !s.Add.ConfirmInstall {
		t.Fatal("must confirm")
	}
	if !strings.Contains(Render(s, 90, 28), "claude.ai/install.sh") {
		t.Fatal("missing URL")
	}
	if s.Update(enter).Kind != ActionNone || s.Add.ConfirmInstall {
		t.Fatal("default must cancel")
	}
	s.Update(enter)
	a := s.Update(KeyEvent{Kind: KeyRune, Rune: 'y'})
	if a.Kind != ActionInstall || a.Provider != "claude" {
		t.Fatal(a)
	}
	s.installationDone("claude", os.ErrPermission)
	if s.Add.ErrorMsg == "" || s.Add.Step != 0 {
		t.Fatal("failure must allow retry")
	}
	t.Setenv("JANUS_CLAUDE_BIN", target)
	s.installationDone("claude", nil)
	if s.Add.Step != 1 || s.Add.Providers[s.Add.ProviderIdx].ID != "claude" {
		t.Fatal("did not resume")
	}
}

func TestThePanelNamesDamagedFiles(t *testing.T) {
	svc := setupUITestService(t)
	if err := svc.Paths.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(svc.Paths.ProfilesFile, []byte("half a line\nwork\tclaude\twork\t/tmp/work\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := NewAppState(svc)
	if err != nil {
		t.Fatal(err)
	}
	if item, ok := state.SelectedItem(); !ok || item.Name != "work" || !state.Toast.IsError {
		t.Errorf("%+v %+v", item, state.Toast)
	}
	state.Update(KeyEvent{Kind: KeyRune, Rune: 'c'})
	var shown strings.Builder
	for _, row := range strings.Split(StripANSI(Render(state, 60, 24)), "\r\n") {
		if w := DisplayWidth(row); w > 60 {
			t.Errorf("%d columns: %q", w, row)
		}
		shown.WriteString(strings.Trim(row, "│ "))
	}
	if !strings.Contains(strings.ReplaceAll(shown.String(), " ", ""), "profiles.tsv:line1") {
		t.Errorf("not named: %s", shown.String())
	}
}

func TestANameCannotDriveTheTerminal(t *testing.T) {
	svc := setupUITestService(t)
	state, err := NewAppState(svc)
	if err != nil {
		t.Fatal(err)
	}
	state.AllItems = []profile.ListItem{{Source: "janus", Name: "a\x1b[2Jb\x1b]0;t\u009b", Provider: "claude", Command: "c\u202ed\r\n", Home: "/tmp/\x07"}}
	state.applyFilter()
	for _, mode := range []ViewMode{ViewDashboard, ViewDetail, ViewRemove} {
		state.Mode = mode
		state.Remove.Item = state.AllItems[0]
		frame := strings.TrimPrefix(Render(state, 90, 24), "\x1b[H")
		if rows := strings.Split(frame, "\r\n"); len(rows) != 24 {
			t.Errorf("mode %d: %d rows", mode, len(rows))
		}
		if strings.ContainsAny(frame, "\a\u009b\u202e") || strings.Contains(frame, "\x1b[2J") || strings.Contains(frame, "\x1b]") {
			t.Errorf("mode %d: %q", mode, frame)
		}
	}
}

func TestThePanelOffersNoPurgeThatIsRefused(t *testing.T) {
	svc := setupUITestService(t)
	work, err := svc.Create(profile.CreateInput{Provider: "claude", Name: "work"})
	if err != nil {
		t.Fatal(err)
	}
	records, err := svc.Records()
	if err != nil {
		t.Fatal(err)
	}
	alias := records[0]
	alias.Name, alias.Command = "alias", "alias"
	if err := svc.Paths.SaveRecordsAtomic(append(records, alias)); err != nil {
		t.Fatal(err)
	}
	state, err := NewAppState(svc)
	if err != nil {
		t.Fatal(err)
	}
	state.Update(KeyEvent{Kind: KeyRune, Rune: 'd'})
	state.Update(KeyEvent{Kind: KeyRune, Rune: ' '})
	if state.Mode != ViewRemove || state.Remove.Purge || strings.Contains(Render(state, 90, 24), state.Text.Get("remove-purge")) {
		t.Errorf("offered for %s, which shares %s", state.Remove.Item.Name, work.Row.Home)
	}
}
