package ui

import (
	"strings"

	"github.com/Maderaojen/tessera-janus/internal/problem"
	"github.com/Maderaojen/tessera-janus/internal/profile"
	"github.com/Maderaojen/tessera-janus/internal/provider"
	"github.com/Maderaojen/tessera-janus/internal/text"
)

type ViewMode int

const (
	ViewDashboard ViewMode = iota
	ViewDetail
	ViewAdd
	ViewRemove
	ViewDoctor
	ViewPaths
)

type ActionKind int

const (
	ActionNone ActionKind = iota
	ActionQuit
	ActionLaunchProfile
	ActionLaunchNative
	ActionInstall
)

type Action struct {
	Kind     ActionKind
	Name     string
	Provider string
}

type Toast struct {
	Message string
	IsError bool
}

type AddWizard struct {
	ConfirmInstall bool
	Step           int // 0=provider, 1=name, 2=command
	Providers      []profile.ProviderCapability
	ProviderIdx    int
	ProfileName    string
	CommandName    string
	ErrorMsg       string
}

type RemoveModal struct {
	Item     profile.ListItem
	CanPurge bool
	Purge    bool
	FocusYes bool
	ErrorMsg string
}

type AppState struct {
	Svc          *profile.Service
	Text         *text.Text
	Mode         ViewMode
	AllItems     []profile.ListItem
	Filtered     []profile.ListItem
	Cursor       int
	ScrollOffset int

	SearchActive bool
	SearchQuery  string

	Toast Toast

	Add    AddWizard
	Remove RemoveModal

	DoctorReport profile.DoctorReport
	DoctorScroll int

	PathsList   []profile.PathItem
	PathsScroll int
}

func NewAppState(svc *profile.Service) (*AppState, error) {
	s := &AppState{Svc: svc, Text: text.New(), Mode: ViewDashboard}
	if err := s.Reload(); err != nil {
		return nil, err
	}
	if len(svc.Warnings()) > 0 {
		s.setToast(s.Text.Get("panel-damaged"), true)
	}
	return s, nil
}

func (s *AppState) Reload() error {
	items, err := s.Svc.ListAll()
	if err != nil {
		return err
	}
	s.AllItems = items
	s.applyFilter()
	return nil
}

func (s *AppState) applyFilter() {
	q := strings.ToLower(strings.TrimSpace(s.SearchQuery))
	if q == "" {
		s.Filtered = append([]profile.ListItem(nil), s.AllItems...)
	} else {
		out := make([]profile.ListItem, 0, len(s.AllItems))
		for _, it := range s.AllItems {
			hay := strings.ToLower(it.Source + " " + it.Provider + " " + it.Name + " " + it.Command + " " + it.Home)
			if strings.Contains(hay, q) {
				out = append(out, it)
			}
		}
		s.Filtered = out
	}
	if s.Cursor >= len(s.Filtered) {
		s.Cursor = len(s.Filtered) - 1
	}
	if s.Cursor < 0 {
		s.Cursor = 0
	}
}

func (s *AppState) SelectedItem() (profile.ListItem, bool) {
	if len(s.Filtered) == 0 || s.Cursor < 0 || s.Cursor >= len(s.Filtered) {
		return profile.ListItem{}, false
	}
	return s.Filtered[s.Cursor], true
}

func (s *AppState) setToast(msg string, isErr bool) {
	s.Toast = Toast{Message: msg, IsError: isErr}
}

func (s *AppState) Update(ev KeyEvent) Action {
	if ev.Kind == KeyCtrlC {
		return Action{Kind: ActionQuit}
	}

	switch s.Mode {
	case ViewDashboard:
		return s.updateDashboard(ev)
	case ViewDetail:
		return s.updateDetail(ev)
	case ViewAdd:
		return s.updateAdd(ev)
	case ViewRemove:
		return s.updateRemove(ev)
	case ViewDoctor:
		return s.updateDoctor(ev)
	case ViewPaths:
		return s.updatePaths(ev)
	}
	return Action{Kind: ActionNone}
}

func (s *AppState) updateDashboard(ev KeyEvent) Action {
	if s.SearchActive {
		switch ev.Kind {
		case KeyEsc:
			s.SearchActive = false
			s.SearchQuery = ""
			s.applyFilter()
			return Action{Kind: ActionNone}
		case KeyEnter:
			s.SearchActive = false
			return Action{Kind: ActionNone}
		case KeyBackspace:
			if len(s.SearchQuery) > 0 {
				runes := []rune(s.SearchQuery)
				s.SearchQuery = string(runes[:len(runes)-1])
				s.applyFilter()
			}
			return Action{Kind: ActionNone}
		case KeyRune:
			s.SearchQuery += string(ev.Rune)
			s.applyFilter()
			return Action{Kind: ActionNone}
		}
	}

	switch ev.Kind {
	case KeyUp:
		if len(s.Filtered) > 0 {
			s.Cursor = (s.Cursor - 1 + len(s.Filtered)) % len(s.Filtered)
		}
	case KeyDown:
		if len(s.Filtered) > 0 {
			s.Cursor = (s.Cursor + 1) % len(s.Filtered)
		}
	case KeyHome:
		s.Cursor = 0
	case KeyEnd:
		if len(s.Filtered) > 0 {
			s.Cursor = len(s.Filtered) - 1
		}
	case KeyEsc:
		if s.SearchQuery != "" {
			s.SearchQuery = ""
			s.applyFilter()
			return Action{Kind: ActionNone}
		}
		return Action{Kind: ActionQuit}
	case KeyEnter:
		if item, ok := s.SelectedItem(); ok {
			if item.Source == "native" {
				return Action{Kind: ActionLaunchNative, Provider: item.Provider}
			}
			return Action{Kind: ActionLaunchProfile, Name: item.Name, Provider: item.Provider}
		}
	case KeyRune:
		switch ev.Rune {
		case 'q', 'Q':
			return Action{Kind: ActionQuit}
		case 'k':
			if len(s.Filtered) > 0 {
				s.Cursor = (s.Cursor - 1 + len(s.Filtered)) % len(s.Filtered)
			}
		case 'j':
			if len(s.Filtered) > 0 {
				s.Cursor = (s.Cursor + 1) % len(s.Filtered)
			}
		case '/':
			s.SearchActive = true
			s.Toast = Toast{}
		case 'r', 'R':
			if err := s.Reload(); err != nil {
				s.setToast(s.Text.Error(err), true)
			} else {
				s.setToast(s.Text.Get("panel-reloaded"), false)
			}
		case 'i', 'I':
			if _, ok := s.SelectedItem(); ok {
				s.Mode = ViewDetail
			}
		case 'a', 'A':
			s.openAddWizard()
		case 'd', 'D':
			s.openRemoveModal()
		case 'c', 'C':
			rep, err := s.Svc.Doctor()
			if err != nil {
				s.setToast(s.Text.Error(err), true)
			} else {
				s.DoctorReport = rep
				s.DoctorScroll = 0
				s.Mode = ViewDoctor
			}
		case 'p', 'P':
			paths, err := s.Svc.ListPaths()
			if err != nil {
				s.setToast(s.Text.Error(err), true)
			} else {
				s.PathsList = paths
				s.PathsScroll = 0
				s.Mode = ViewPaths
			}
		}
	}
	return Action{Kind: ActionNone}
}

func (s *AppState) updateDetail(ev KeyEvent) Action {
	switch ev.Kind {
	case KeyEsc:
		s.Mode = ViewDashboard
	case KeyEnter:
		if item, ok := s.SelectedItem(); ok {
			s.Mode = ViewDashboard
			if item.Source == "native" {
				return Action{Kind: ActionLaunchNative, Provider: item.Provider}
			}
			return Action{Kind: ActionLaunchProfile, Name: item.Name, Provider: item.Provider}
		}
	case KeyRune:
		switch ev.Rune {
		case 'q', 'Q', 'i', 'I':
			s.Mode = ViewDashboard
		case 'd', 'D':
			s.openRemoveModal()
		}
	}
	return Action{Kind: ActionNone}
}

func (s *AppState) openAddWizard() {
	caps := s.Svc.ManageCapabilities()
	s.Add = AddWizard{
		Step:      0,
		Providers: caps.Providers,
	}
	s.Mode = ViewAdd
}

func (s *AppState) updateAdd(ev KeyEvent) Action {
	if s.Add.ConfirmInstall {
		s.Add.ConfirmInstall = false
		if ev.Kind == KeyRune && (ev.Rune == 'y' || ev.Rune == 'Y') {
			return Action{Kind: ActionInstall, Provider: s.Add.Providers[s.Add.ProviderIdx].ID}
		}
		return Action{}
	}
	if ev.Kind == KeyEsc {
		s.Mode = ViewDashboard
		return Action{Kind: ActionNone}
	}
	if len(s.Add.Providers) == 0 {
		if ev.Kind == KeyEnter || (ev.Kind == KeyRune && (ev.Rune == 'q' || ev.Rune == 'Q')) {
			s.Mode = ViewDashboard
		}
		return Action{Kind: ActionNone}
	}

	switch s.Add.Step {
	case 0: // Provider selection
		switch ev.Kind {
		case KeyUp:
			s.Add.ProviderIdx = (s.Add.ProviderIdx - 1 + len(s.Add.Providers)) % len(s.Add.Providers)
			s.Add.ErrorMsg = ""
		case KeyDown:
			s.Add.ProviderIdx = (s.Add.ProviderIdx + 1) % len(s.Add.Providers)
			s.Add.ErrorMsg = ""
		case KeyEnter, KeyTab:
			prov := s.Add.Providers[s.Add.ProviderIdx]
			if !prov.Installed {
				s.Add.ConfirmInstall = provider.InstallURL(prov.ID) != ""
				if !s.Add.ConfirmInstall {
					s.Add.ErrorMsg = s.Text.Error(problem.New("tool-by-hand", "tool", prov.ID))
				}
				return Action{Kind: ActionNone}
			}
			s.Add.ErrorMsg = ""
			s.Add.Step = 1
		case KeyRune:
			switch ev.Rune {
			case 'k':
				s.Add.ProviderIdx = (s.Add.ProviderIdx - 1 + len(s.Add.Providers)) % len(s.Add.Providers)
			case 'j':
				s.Add.ProviderIdx = (s.Add.ProviderIdx + 1) % len(s.Add.Providers)
			case 'q', 'Q':
				s.Mode = ViewDashboard
			}
		}
	case 1: // Profile name input
		switch ev.Kind {
		case KeyLeft:
			s.Add.Step = 0
			s.Add.ErrorMsg = ""
		case KeyBackspace:
			if len(s.Add.ProfileName) > 0 {
				r := []rune(s.Add.ProfileName)
				s.Add.ProfileName = string(r[:len(r)-1])
				s.Add.ErrorMsg = ""
			}
		case KeyEnter, KeyTab:
			name := strings.TrimSpace(s.Add.ProfileName)
			if name == "" {
				s.Add.ErrorMsg = s.Text.Error(problem.New("profile-name-invalid"))
				return Action{Kind: ActionNone}
			}
			s.Add.ProfileName = name
			prov := s.Add.Providers[s.Add.ProviderIdx].ID
			s.Add.CommandName = s.Svc.DefaultCommand(prov, name)
			s.Add.ErrorMsg = ""
			s.Add.Step = 2
		case KeyRune:
			s.Add.ProfileName += string(ev.Rune)
			s.Add.ErrorMsg = ""
		}
	case 2: // Command name input & submit
		switch ev.Kind {
		case KeyLeft:
			s.Add.Step = 1
			s.Add.ErrorMsg = ""
		case KeyBackspace:
			if len(s.Add.CommandName) > 0 {
				r := []rune(s.Add.CommandName)
				s.Add.CommandName = string(r[:len(r)-1])
				s.Add.ErrorMsg = ""
			}
		case KeyEnter:
			prov := s.Add.Providers[s.Add.ProviderIdx].ID
			cmd := strings.TrimSpace(s.Add.CommandName)
			explicit := cmd != ""
			if !explicit {
				cmd = s.Svc.DefaultCommand(prov, s.Add.ProfileName)
			}
			res, err := s.Svc.Create(profile.CreateInput{
				Provider:        prov,
				Name:            s.Add.ProfileName,
				Command:         cmd,
				ExplicitCommand: explicit,
			})
			if err != nil {
				s.Add.ErrorMsg = s.Text.Error(err)
				return Action{Kind: ActionNone}
			}
			_ = s.Reload()
			for idx, it := range s.Filtered {
				if it.Source == "janus" && it.Name == res.Row.Name {
					s.Cursor = idx
					break
				}
			}
			s.Mode = ViewDashboard
			s.setToast(s.Text.Get("added", "profile", res.Row.Name, "tool", res.Row.Provider), false)
		case KeyRune:
			s.Add.CommandName += string(ev.Rune)
			s.Add.ErrorMsg = ""
		}
	}
	return Action{Kind: ActionNone}
}

func (s *AppState) openRemoveModal() {
	item, ok := s.SelectedItem()
	if !ok {
		return
	}
	if item.Source != "janus" {
		s.setToast(s.Text.Get("panel-usual-stays"), true)
		return
	}
	s.Remove = RemoveModal{
		Item:     item,
		CanPurge: s.Svc.CanPurge(item.Name),
		Purge:    false,
		FocusYes: false,
	}
	s.Mode = ViewRemove
}

func (s *AppState) updateRemove(ev KeyEvent) Action {
	switch ev.Kind {
	case KeyEsc:
		s.Mode = ViewDashboard
	case KeyUp, KeyDown, KeyTab:
		if s.Remove.CanPurge {
			s.Remove.Purge = !s.Remove.Purge
		}
	case KeyLeft, KeyRight:
		s.Remove.FocusYes = !s.Remove.FocusYes
	case KeyEnter:
		if !s.Remove.FocusYes {
			s.Mode = ViewDashboard
			return Action{Kind: ActionNone}
		}
		res, err := s.Svc.Remove(profile.RemoveInput{
			Name:  s.Remove.Item.Name,
			Purge: s.Remove.Purge,
		})
		if err != nil {
			s.Remove.ErrorMsg = s.Text.Error(err)
			return Action{Kind: ActionNone}
		}
		_ = s.Reload()
		s.Mode = ViewDashboard
		if res.Purged {
			s.setToast(s.Text.Get("panel-purged", "profile", res.Name), false)
		} else {
			s.setToast(s.Text.Get("panel-removed", "profile", res.Name), false)
		}
	case KeyRune:
		switch ev.Rune {
		case 'q', 'Q', 'n', 'N':
			s.Mode = ViewDashboard
		case ' ':
			if s.Remove.CanPurge {
				s.Remove.Purge = !s.Remove.Purge
			}
		case 'y', 'Y':
			s.Remove.FocusYes = true
			return s.updateRemove(KeyEvent{Kind: KeyEnter})
		}
	}
	return Action{Kind: ActionNone}
}

func (s *AppState) updateDoctor(ev KeyEvent) Action {
	switch ev.Kind {
	case KeyEsc, KeyEnter:
		s.Mode = ViewDashboard
	case KeyUp:
		if s.DoctorScroll > 0 {
			s.DoctorScroll--
		}
	case KeyDown:
		s.DoctorScroll++
	case KeyRune:
		switch ev.Rune {
		case 'q', 'Q':
			s.Mode = ViewDashboard
		case 'k':
			if s.DoctorScroll > 0 {
				s.DoctorScroll--
			}
		case 'j':
			s.DoctorScroll++
		}
	}
	return Action{Kind: ActionNone}
}

func (s *AppState) updatePaths(ev KeyEvent) Action {
	switch ev.Kind {
	case KeyEsc, KeyEnter:
		s.Mode = ViewDashboard
	case KeyUp:
		if s.PathsScroll > 0 {
			s.PathsScroll--
		}
	case KeyDown:
		s.PathsScroll++
	case KeyRune:
		switch ev.Rune {
		case 'q', 'Q':
			s.Mode = ViewDashboard
		case 'k':
			if s.PathsScroll > 0 {
				s.PathsScroll--
			}
		case 'j':
			s.PathsScroll++
		}
	}
	return Action{Kind: ActionNone}
}

func (s *AppState) installationDone(id string, err error) {
	s.openAddWizard()
	for i, p := range s.Add.Providers {
		if p.ID != id {
			continue
		}
		s.Add.ProviderIdx = i
		if err != nil {
			s.Add.ErrorMsg = s.Text.Error(err)
		} else if !p.Installed {
			s.Add.ErrorMsg = s.Text.Error(problem.New("tool-not-on-path", "tool", id))
		} else {
			s.Add.Step = 1
		}
		return
	}
	s.Add.ErrorMsg = s.Text.Error(problem.New("tool-missing", "tool", id))
}
