package profile

import (
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Maderaojen/tessera-janus/internal/config"
	"github.com/Maderaojen/tessera-janus/internal/platform"
	"github.com/Maderaojen/tessera-janus/internal/problem"
	"github.com/Maderaojen/tessera-janus/internal/provider"
	"github.com/Maderaojen/tessera-janus/internal/validation"
	"github.com/Maderaojen/tessera-janus/internal/version"
)

// ProtocolError carries a fixed machine-readable error code for `janus manage`.
type ProtocolError = problem.Error

type Service struct {
	Paths    config.Paths
	Registry *provider.Registry
}

func NewService() (*Service, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return nil, err
	}
	reg, err := provider.LoadRegistry(paths.JanusRoot, paths.ConfigDir)
	if err != nil {
		return nil, err
	}
	return &Service{Paths: paths, Registry: reg}, nil
}

type CreateInput struct {
	Provider        string
	Name            string
	Label           string
	Command         string
	ExplicitCommand bool
	ExplicitPath    string
	// Import wants ExplicitPath to be a folder that is there, with something in it.
	Import bool
}

type CreateResult struct {
	Row ManageProfile
}

type RemoveInput struct {
	Name  string
	Purge bool
}

type RemoveResult struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Command  string `json:"command"`
	Home     string `json:"home"`
	Purged   bool   `json:"purged"`
	Existed  bool   `json:"existed"`
	Managed  bool   `json:"managed"`
}

type ProviderCapability struct {
	ID        string `json:"id"`
	Installed bool   `json:"installed"`
}

type CapabilitiesOutput struct {
	ProtocolVersion int                  `json:"protocolVersion"`
	Version         string               `json:"version"`
	Capabilities    []string             `json:"capabilities"`
	Providers       []ProviderCapability `json:"providers"`
}

type ManageProfile struct {
	Name             string `json:"name"`
	Provider         string `json:"provider"`
	Home             string `json:"home"`
	Command          string `json:"command"`
	Label            string `json:"label"`
	Source           string `json:"source"`
	State            string `json:"state"`
	Installed        bool   `json:"installed"`
	CommandReady     bool   `json:"commandReady"`
	ConversationRoot string `json:"conversation_root"`
}

type ManageListOutput struct {
	ProtocolVersion int             `json:"protocolVersion"`
	Profiles        []ManageProfile `json:"profiles"`
}

type ListItem struct {
	Source           string `json:"source"`
	Name             string `json:"name"`
	Label            string `json:"label,omitempty"`
	Provider         string `json:"provider"`
	Command          string `json:"command"`
	Home             string `json:"home"`
	State            string `json:"state"`
	Env              string `json:"env"`
	ConversationRoot string `json:"conversation_root"`
}

type PathItem struct {
	Name             string `json:"name"`
	Provider         string `json:"provider"`
	Home             string `json:"home"`
	ConversationRoot string `json:"conversation_root"`
}

// Records is the profiles that can be read. A damaged line stops only itself;
// Warnings names it.
func (s *Service) Records() ([]config.Record, error) {
	records, err := s.Paths.LoadRecords()
	if errors.Is(err, config.ErrInvalidRegistry) {
		err = nil
	}
	return records, err
}

// Warnings names the files Janus does without because they are damaged.
func (s *Service) Warnings() []error {
	warnings := slices.Clone(s.Registry.Warnings)
	if _, err := s.Paths.LoadRecords(); err != nil {
		warnings = append(warnings, err)
	}
	if _, err := s.Paths.LoadLabels(); err != nil {
		warnings = append(warnings, err)
	}
	return warnings
}

func (s *Service) lockPath() string {
	return filepath.Join(s.Paths.ConfigDir, ".write.lock")
}

// commandKey is what a command is compared by. Not every system tells upper from
// lower case, and Windows runs work.exe and work.cmd as work.
func commandKey(command string) string {
	key := strings.ToLower(command)
	for _, ending := range []string{".exe", ".cmd", ".bat", ".com"} {
		key = strings.TrimSuffix(key, ending)
	}
	return key
}

// commandTaken is the rule for new commands: not a name of Janus or of a
// provider, not the command of a profile, and not a program that is already there.
func (s *Service) commandTaken(command string, records []config.Record) bool {
	key := commandKey(command)
	if key == "janus" || key == "janus-cli" {
		return true
	}
	for _, id := range s.Registry.Names() {
		spec, _ := s.Registry.Get(id)
		if key == commandKey(id) || key == commandKey(filepath.Base(spec.Binary)) {
			return true
		}
	}
	for _, r := range records {
		if key == commandKey(r.Command) {
			return true
		}
	}
	// Also what cannot be run, such as a broken link.
	entries, _ := os.ReadDir(s.Paths.BinDir)
	for _, entry := range entries {
		if key == commandKey(entry.Name()) {
			return true
		}
	}
	for _, name := range []string{command, key} {
		if _, err := exec.LookPath(name); err == nil {
			return true
		}
	}
	return false
}

// freeCommand is command, or PROVIDER-command when that is taken.
func (s *Service) freeCommand(providerID, command string, records []config.Record) string {
	if s.commandTaken(command, records) {
		return providerID + "-" + command
	}
	return command
}

func (s *Service) DefaultCommand(providerID, name string) string {
	records, _ := s.Paths.LoadRecords()
	return s.freeCommand(providerID, strings.ReplaceAll(name, " ", "-"), records)
}

func (s *Service) resolveJanusExecutable() string {
	binName := "janus"
	if runtime.GOOS == "windows" {
		binName = "janus.exe"
	}
	stable := filepath.Join(s.Paths.BinDir, binName)
	if info, err := os.Stat(stable); err == nil && !info.IsDir() {
		return stable
	}
	if p, err := exec.LookPath("janus"); err == nil {
		return p
	}
	if self, err := os.Executable(); err == nil {
		return self
	}
	return stable
}

// linkSkills gives a new profile the skills in the skills folder of the settings.
// What the profile has under the same name stays.
func (s *Service) linkSkills(skillDir string) {
	shared := filepath.Join(s.Paths.ConfigDir, "skills")
	entries, _ := os.ReadDir(shared)
	for _, entry := range entries {
		target := filepath.Join(skillDir, entry.Name())
		if !pathExistsLstat(target) {
			_ = platform.LinkSkill(filepath.Join(shared, entry.Name()), target)
		}
	}
	// The one skill Janus linked before there was a folder for them.
	const early = "mnemosyne"
	if pathExistsLstat(filepath.Join(shared, early)) {
		return
	}
	source := os.Getenv("JANUS_MNEMOSYNE_SKILL_DIR")
	if source == "" {
		source = filepath.Join(s.Paths.RealHome, ".agents", "skills", early)
	}
	_ = platform.LinkSkill(source, filepath.Join(skillDir, early))
}

func expandUserPath(p, realHome string) string {
	if p == "~" {
		return realHome
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(realHome, p[2:])
	}
	return p
}

// ShellWords is a command a person can copy.
func ShellWords(words ...string) string {
	for i, word := range words {
		if strings.ContainsAny(word, " \t'\"\\$`&|;()<>*?[]#~!{}") {
			quote := `"`
			if runtime.GOOS != "windows" {
				quote, word = "'", strings.ReplaceAll(word, "'", `'\''`)
			} else if !strings.Contains(word, " ") {
				continue
			}
			words[i] = quote + word + quote
		}
	}
	return strings.Join(words, " ")
}

// importable refuses what would silently become a new, empty account.
func importable(path string) error {
	entries, err := os.ReadDir(path)
	if err != nil {
		return problem.New("import-unreadable", "path", path).Because(err)
	}
	if len(entries) == 0 {
		return problem.New("import-empty", "path", path)
	}
	return nil
}

func (s *Service) Create(in CreateInput) (CreateResult, error) {
	name := strings.TrimSpace(in.Name)
	command := strings.TrimSpace(in.Command)
	if !in.ExplicitCommand && command == "" {
		command = strings.ReplaceAll(name, " ", "-")
	}
	label := strings.TrimSpace(in.Label)
	if label == "" {
		label = name
	}

	if !validation.ValidProfileName(name) {
		return CreateResult{}, problem.Coded("invalid_name", "profile-name-invalid")
	}
	if !validation.ValidCommandName(command) {
		return CreateResult{}, problem.Coded("invalid_name", "command-name-invalid", "command", command)
	}
	if !validation.ValidLabel(label) {
		return CreateResult{}, problem.Coded("invalid_label", "label-invalid")
	}
	spec, ok := s.Registry.Get(in.Provider)
	if !ok {
		return CreateResult{}, problem.Coded("unsupported_provider", "tool-unknown", "tool", in.Provider, "tools", strings.Join(s.Registry.Names(), ", "))
	}
	if _, ready := spec.BinaryReady(); !ready {
		return CreateResult{}, problem.Coded("cli_missing", "tool-missing", "tool", in.Provider)
	}
	if in.ExplicitPath != "" && !validation.ValidPath(in.ExplicitPath) {
		return CreateResult{}, problem.Coded("invalid_name", "path-invalid")
	}
	if in.Import {
		if err := importable(expandUserPath(in.ExplicitPath, s.Paths.RealHome)); err != nil {
			return CreateResult{}, err
		}
	}

	if err := s.Paths.EnsureDirs(); err != nil {
		return CreateResult{}, err
	}
	if err := os.MkdirAll(s.Paths.BinDir, 0o755); err != nil {
		return CreateResult{}, err
	}

	var out CreateResult
	err := platform.WithFileLock(s.lockPath(), func() error {
		records, err := s.Paths.LoadRecords()
		if err != nil {
			return err
		}
		for _, r := range records {
			if r.Name == name {
				return problem.Coded("profile_exists", "profile-exists", "profile", name)
			}
		}

		if !in.ExplicitCommand {
			command = s.freeCommand(spec.ID, command, records)
			if !validation.ValidCommandName(command) {
				return problem.Coded("invalid_name", "command-name-invalid", "command", command)
			}
		}
		if s.commandTaken(command, records) {
			return problem.Coded("command_exists", "command-taken", "command", command)
		}

		var home string
		if in.ExplicitPath != "" {
			expanded := expandUserPath(in.ExplicitPath, s.Paths.RealHome)
			abs, err := filepath.Abs(expanded)
			if err != nil {
				return err
			}
			home = filepath.Clean(abs)
			if !validation.ValidPath(home) {
				return problem.Coded("invalid_name", "path-invalid")
			}
			// A folder in two profiles would be one login under two names.
			if holds(home, s.Paths.ProfileRoot) {
				return problem.Coded("profile_exists", "folder-holds-profiles", "path", home)
			}
			if other := sharing(records, name, home); other != "" {
				return problem.Coded("profile_exists", "folder-shared", "path", home, "profile", other)
			}
		} else {
			home = filepath.Join(s.Paths.ProfileRoot, name)
			if pathExistsLstat(home) {
				return problem.Coded("profile_exists", "folder-left", "path", home, "command", ShellWords("janus", "import", spec.ID, name, home))
			}
		}

		existedHome := false
		if info, err := os.Stat(home); err == nil && info.IsDir() {
			existedHome = true
		}

		oldLabels, err := s.Paths.LoadLabels()
		if err != nil {
			return err
		}

		createdHome := !existedHome
		wroteWrapper := false
		rollback := func() {
			if wroteWrapper {
				_ = platform.RemoveWrapper(s.Paths.BinDir, command)
			}
			if createdHome {
				_ = os.RemoveAll(home)
			}
			_ = s.Paths.SaveLabelsAtomic(oldLabels)
		}

		if err := os.MkdirAll(home, 0o700); err != nil {
			return err
		}
		if createdHome {
			_ = os.Chmod(home, 0o700)
		}

		convRoot, err := spec.ConversationRoot(home, false)
		if err != nil {
			rollback()
			return problem.Coded("invalid_provider_path", "tool-path-invalid", "tool", spec.ID)
		}
		if convRoot != home {
			if err := os.MkdirAll(convRoot, 0o700); err != nil {
				rollback()
				return err
			}
		}

		s.linkSkills(spec.SkillDir(home))

		janusExe := s.resolveJanusExecutable()
		if err := platform.WriteWrapper(s.Paths.BinDir, command, janusExe, name); err != nil {
			rollback()
			return err
		}
		wroteWrapper = true

		newLabels := make(map[string]string, len(oldLabels)+1)
		for k, v := range oldLabels {
			newLabels[k] = v
		}
		newLabels[name] = label
		if err := s.Paths.SaveLabelsAtomic(newLabels); err != nil {
			rollback()
			return err
		}

		updated := append(records, config.Record{
			Name:     name,
			Provider: spec.ID,
			Command:  command,
			Home:     home,
		})
		if err := s.Paths.SaveRecordsAtomic(updated); err != nil {
			rollback()
			return err
		}

		out = CreateResult{
			Row: ManageProfile{
				Name:             name,
				Provider:         spec.ID,
				Home:             home,
				Command:          command,
				Label:            label,
				Source:           "janus",
				State:            "ready",
				Installed:        true,
				CommandReady:     platform.WrapperReady(s.Paths.BinDir, command),
				ConversationRoot: convRoot,
			},
		}
		return nil
	})
	return out, err
}

func (s *Service) Remove(in RemoveInput) (RemoveResult, error) {
	name := strings.TrimSpace(in.Name)
	if !validation.ValidProfileName(name) {
		return RemoveResult{}, problem.Coded("invalid_name", "profile-name-invalid")
	}
	if err := s.Paths.EnsureDirs(); err != nil {
		return RemoveResult{}, err
	}

	var out RemoveResult
	err := platform.WithFileLock(s.lockPath(), func() error {
		records, err := s.Paths.LoadRecords()
		if err != nil {
			return err
		}

		idx := -1
		for i, r := range records {
			if r.Name == name {
				idx = i
				break
			}
		}
		if idx < 0 {
			return problem.Coded("profile_not_found", "profile-unknown", "profile", name)
		}
		rec := records[idx]

		// Before anything is deleted: a person's own script stops the removal.
		if err := platform.CheckWrapper(s.Paths.BinDir, rec.Command); err != nil {
			return err
		}

		managed := isManagedHome(s.Paths.ProfileRoot, rec.Home)
		existed := pathExistsLstat(rec.Home)
		purged := false
		if in.Purge {
			if err := s.purgeRefused(records, rec); err != nil {
				return err
			}
			// The files go first: when that fails the profile is still listed, and
			// purging it can be repeated.
			if existed {
				if err := removeTree(rec.Home); err != nil {
					return problem.New("purge-failed", "path", rec.Home).Because(err)
				}
				purged = true
			}
		}

		if err := platform.RemoveWrapper(s.Paths.BinDir, rec.Command); err != nil {
			return err
		}

		remaining := make([]config.Record, 0, len(records)-1)
		remaining = append(remaining, records[:idx]...)
		remaining = append(remaining, records[idx+1:]...)
		if err := s.Paths.SaveRecordsAtomic(remaining); err != nil {
			return err
		}

		labels, err := s.Paths.LoadLabels()
		if err == nil {
			if _, ok := labels[rec.Name]; ok {
				delete(labels, rec.Name)
				_ = s.Paths.SaveLabelsAtomic(labels)
			}
		}

		out = RemoveResult{
			Name:     rec.Name,
			Provider: rec.Provider,
			Command:  rec.Command,
			Home:     rec.Home,
			Purged:   purged,
			Existed:  existed,
			Managed:  managed,
		}
		return nil
	})
	return out, err
}

// CanPurge reports whether the folder of a profile may be deleted with it.
func (s *Service) CanPurge(name string) bool {
	records, err := s.Records()
	if err != nil {
		return false
	}
	i := slices.IndexFunc(records, func(r config.Record) bool { return r.Name == name })
	return i >= 0 && s.purgeRefused(records, records[i]) == nil
}

func (s *Service) purgeRefused(records []config.Record, rec config.Record) error {
	if !isOwnHome(s.Paths.ProfileRoot, rec) {
		return problem.Coded("unmanaged_path", "purge-not-ours", "path", rec.Home)
	}
	if other := sharing(records, rec.Name, rec.Home); other != "" {
		return problem.Coded("unmanaged_path", "purge-shared", "path", rec.Home, "profile", other)
	}
	return nil
}

// removeTree deletes a folder, also when tools left read-only folders in it, as
// Go's module cache does. Links are removed, not followed.
var removeTree = func(dir string) error {
	if os.RemoveAll(dir) == nil {
		return nil
	}
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, _ error) error {
		if d != nil && d.IsDir() {
			_ = os.Chmod(path, 0o700)
		}
		return nil
	})
	return os.RemoveAll(dir)
}

// isOwnHome reports whether the folder of rec is the one Janus makes for a
// profile of that name, and really a folder. Anything else was imported.
func isOwnHome(profileRoot string, rec config.Record) bool {
	if filepath.Base(rec.Home) != rec.Name || resolved(filepath.Dir(rec.Home)) != resolved(profileRoot) {
		return false
	}
	info, err := os.Lstat(rec.Home)
	return errors.Is(err, os.ErrNotExist) || err == nil && info.IsDir()
}

// sharing is the first profile other than name whose folder is home, is in it or
// has it inside, or "".
func sharing(records []config.Record, name, home string) string {
	for _, r := range records {
		if r.Name != name && (holds(home, r.Home) || holds(r.Home, home)) {
			return r.Name
		}
	}
	return ""
}

// holds reports whether inner is outer or below it. Folders are compared as the
// disk knows them, so links and other spellings of a name make no difference.
func holds(outer, inner string) bool {
	outerInfo, err := os.Stat(outer)
	for path := resolved(inner); ; path = filepath.Dir(path) {
		if path == resolved(outer) {
			return true
		}
		if info, e := os.Stat(path); err == nil && e == nil && os.SameFile(outerInfo, info) {
			return true
		}
		if filepath.Dir(path) == path {
			return false
		}
	}
}

func sameFolder(a, b string) bool {
	return holds(a, b) && holds(b, a)
}

// resolved follows the links in the part of path that exists.
func resolved(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	if parent := filepath.Dir(path); parent != path {
		return filepath.Join(resolved(parent), filepath.Base(path))
	}
	return path
}

func isManagedHome(profileRoot, home string) bool {
	rootAbs, err := filepath.Abs(profileRoot)
	if err != nil {
		return false
	}
	if realRoot, err := filepath.EvalSymlinks(rootAbs); err == nil {
		rootAbs = realRoot
	}
	homeAbs, err := filepath.Abs(home)
	if err != nil {
		return false
	}
	if realHome, err := filepath.EvalSymlinks(homeAbs); err == nil {
		homeAbs = realHome
	}
	rel, err := filepath.Rel(rootAbs, homeAbs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

func pathExistsLstat(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func (s *Service) ManageCapabilities() CapabilitiesOutput {
	names := s.Registry.Names()
	provs := make([]ProviderCapability, 0, len(names))
	for _, id := range names {
		spec, _ := s.Registry.Get(id)
		_, ready := spec.BinaryReady()
		provs = append(provs, ProviderCapability{ID: id, Installed: ready})
	}
	return CapabilitiesOutput{
		ProtocolVersion: version.ManageProtocolVersion,
		Version:         version.Version,
		Capabilities:    []string{"create", "list", "remove"},
		Providers:       provs,
	}
}

func (s *Service) ManageList() (ManageListOutput, error) {
	records, err := s.Paths.LoadRecords()
	if err != nil {
		return ManageListOutput{}, err
	}
	labels, err := s.Paths.LoadLabels()
	if err != nil {
		labels = map[string]string{}
	}
	rows := make([]ManageProfile, 0, len(records))
	for _, rec := range records {
		spec, ok := s.Registry.Get(rec.Provider)
		state := "missing"
		if info, err := os.Stat(rec.Home); err == nil && info.IsDir() {
			state = "ready"
		}
		label := labels[rec.Name]
		if label == "" {
			label = rec.Name
		}
		installed := false
		convRoot := rec.Home
		if ok {
			_, installed = spec.BinaryReady()
			if c, err := spec.ConversationRoot(rec.Home, false); err == nil {
				convRoot = c
			}
		}
		rows = append(rows, ManageProfile{
			Name:             rec.Name,
			Provider:         rec.Provider,
			Home:             rec.Home,
			Command:          rec.Command,
			Label:            label,
			Source:           "janus",
			State:            state,
			Installed:        installed,
			CommandReady:     platform.WrapperReady(s.Paths.BinDir, rec.Command),
			ConversationRoot: convRoot,
		})
	}
	return ManageListOutput{
		ProtocolVersion: version.ManageProtocolVersion,
		Profiles:        rows,
	}, nil
}

func (s *Service) ListAll() ([]ListItem, error) {
	records, err := s.Records()
	if err != nil {
		return nil, err
	}
	labels, err := s.Paths.LoadLabels()
	if err != nil {
		labels = map[string]string{}
	}
	items := make([]ListItem, 0, len(records)+len(s.Registry.Names()))
	for _, rec := range records {
		spec, ok := s.Registry.Get(rec.Provider)
		state := "missing"
		if info, err := os.Stat(rec.Home); err == nil && info.IsDir() {
			state = "ready"
		}
		convRoot := rec.Home
		envName := ""
		if ok {
			envName = spec.EnvVar
			if c, err := spec.ConversationRoot(rec.Home, false); err == nil {
				convRoot = c
			}
		}
		label := labels[rec.Name]
		if label == "" {
			label = rec.Name
		}
		items = append(items, ListItem{
			Source:           "janus",
			Name:             rec.Name,
			Label:            label,
			Provider:         rec.Provider,
			Command:          rec.Command,
			Home:             rec.Home,
			State:            state,
			Env:              envName,
			ConversationRoot: convRoot,
		})
	}
	for _, id := range s.Registry.Names() {
		spec, _ := s.Registry.Get(id)
		nativeHome := spec.NativeHome(s.Paths.RealHome)
		convRoot, err := spec.ConversationRoot(nativeHome, true)
		if err != nil {
			convRoot = nativeHome
		}
		items = append(items, ListItem{
			Source:           "native",
			Name:             "default",
			Provider:         id,
			Command:          id,
			Home:             nativeHome,
			State:            "external",
			Env:              spec.EnvVar,
			ConversationRoot: convRoot,
		})
	}
	return items, nil
}

func (s *Service) ListPaths() ([]PathItem, error) {
	records, err := s.Records()
	if err != nil {
		return nil, err
	}
	items := make([]PathItem, 0, len(records))
	for _, rec := range records {
		convRoot := rec.Home
		if spec, ok := s.Registry.Get(rec.Provider); ok {
			if c, err := spec.ConversationRoot(rec.Home, false); err == nil {
				convRoot = c
			}
		}
		items = append(items, PathItem{
			Name:             rec.Name,
			Provider:         rec.Provider,
			Home:             rec.Home,
			ConversationRoot: convRoot,
		})
	}
	return items, nil
}

func (s *Service) Run(profileName string, args []string) error {
	records, err := s.Records()
	if err != nil {
		return err
	}
	var found *config.Record
	for i := range records {
		if records[i].Name == profileName {
			found = &records[i]
			break
		}
	}
	if found == nil {
		return problem.New("profile-unknown", "profile", profileName)
	}
	spec, ok := s.Registry.Get(found.Provider)
	if !ok {
		return problem.New("tool-unknown", "tool", found.Provider, "tools", strings.Join(s.Registry.Names(), ", "))
	}
	binary, ready := spec.BinaryReady()
	if !ready {
		return problem.New("tool-missing", "tool", found.Provider)
	}
	// The tool would make the folder again and start without a login.
	if info, err := os.Stat(found.Home); err != nil || !info.IsDir() {
		return problem.New("folder-gone", "profile", found.Name, "path", found.Home)
	}
	env := spec.BuildLaunchEnv(os.Environ(), s.Paths.RealHome, found.Home)
	return platform.ExecCommand(binary, args, env)
}

// RunNative starts the usual account of a provider.
func (s *Service) RunNative(providerID string) error {
	spec, ok := s.Registry.Get(providerID)
	if !ok {
		return problem.New("tool-unknown", "tool", providerID, "tools", strings.Join(s.Registry.Names(), ", "))
	}
	binary, ready := spec.BinaryReady()
	if !ready {
		return problem.New("tool-missing", "tool", providerID)
	}
	return platform.ExecCommand(binary, nil, s.nativeEnv(os.Environ()))
}

// nativeEnv is env without what an account of Janus set in it, for a shell
// started from one. What points anywhere else is the person's own choice.
func (s *Service) nativeEnv(env []string) []string {
	var vars []string
	for _, id := range s.Registry.Names() {
		spec, _ := s.Registry.Get(id)
		vars = append(vars, spec.IsolationVars()...)
	}
	records, _ := s.Records()
	out := make([]string, 0, len(env))
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		if runtime.GOOS == "windows" {
			name = strings.ToUpper(name)
		}
		ofProfile := value != "" && slices.Contains(vars, name) &&
			slices.ContainsFunc(records, func(r config.Record) bool { return sameFolder(r.Home, value) })
		if !ofProfile {
			out = append(out, entry)
			continue
		}
		if name == "HOME" || name == "USERPROFILE" {
			// The system knows the home folder without these variables.
			if account, err := user.Current(); err == nil {
				out = append(out, name+"="+account.HomeDir)
			}
		}
	}
	return out
}

type DoctorReport struct {
	Warnings  []error
	Providers []DoctorProvider
	Profiles  []DoctorProfile
}

type DoctorProvider struct {
	ID     string
	Binary string
	// LoginVars is the names of the variables that are set and replace the login
	// of every profile of this provider.
	LoginVars []string
}

type DoctorProfile struct {
	Name    string
	Command string
	Issues  []error
}

func (s *Service) Doctor() (DoctorReport, error) {
	report := DoctorReport{
		Warnings:  s.Warnings(),
		Providers: make([]DoctorProvider, 0, len(s.Registry.Names())),
		Profiles:  []DoctorProfile{},
	}
	for _, id := range s.Registry.Names() {
		spec, _ := s.Registry.Get(id)
		bin, ready := spec.BinaryReady()
		if !ready {
			bin = ""
		}
		report.Providers = append(report.Providers, DoctorProvider{ID: id, Binary: bin})
	}
	records, err := s.Records()
	if err != nil {
		return report, err
	}
	for i, p := range report.Providers {
		if !slices.ContainsFunc(records, func(r config.Record) bool { return r.Provider == p.ID }) {
			continue
		}
		spec, _ := s.Registry.Get(p.ID)
		for _, name := range spec.LoginEnv {
			if os.Getenv(name) != "" {
				report.Providers[i].LoginVars = append(report.Providers[i].LoginVars, name)
			}
		}
	}
	for _, rec := range records {
		var issues []error
		if info, err := os.Stat(rec.Home); err != nil || !info.IsDir() {
			issues = append(issues, problem.New("doctor-folder", "path", rec.Home))
		}
		if !platform.WrapperReady(s.Paths.BinDir, rec.Command) {
			issues = append(issues, problem.New("doctor-command", "path", platform.WrapperPath(s.Paths.BinDir, rec.Command)))
		}
		report.Profiles = append(report.Profiles, DoctorProfile{
			Name:    rec.Name,
			Command: rec.Command,
			Issues:  issues,
		})
	}
	return report, nil
}
