package provider

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/Maderaojen/tessera-janus/internal/problem"
	"github.com/Maderaojen/tessera-janus/internal/validation"
	"github.com/Maderaojen/tessera-janus/providers"
)

// Spec defines a declarative AI CLI provider adapter.
type Spec struct {
	ID                       string `json:"-"`
	Binary                   string `json:"binary"`
	BinaryEnv                string `json:"binaryEnv"`
	IsolationMode            string `json:"isolationMode"` // "env" or "home"
	EnvVar                   string `json:"envVar"`
	NativeHomeSubdir         string `json:"nativeHome"`
	ConversationSubdir       string `json:"conversationSubdir"`
	NativeConversationSubdir string `json:"nativeConversationSubdir"`
	SkillSubdir              string `json:"skillSubdir"`
	PreserveHostXDG          bool   `json:"preserveHostXdg"`
	PreserveGitConfig        bool   `json:"preserveGitConfig"`
	// LoginEnv is the variables the tool takes a login from before the one in the profile.
	LoginEnv []string `json:"loginEnv"`
}

// Registry holds loaded provider specifications keyed by ID.
type Registry struct {
	items map[string]Spec
	// Warnings names the files that were skipped.
	Warnings []error
}

// LoadRegistry loads built-in providers and overlays external JSON definitions
// from $JANUS_ROOT/providers/*.json and $JANUS_CONFIG_DIR/providers/*.json.
// An external file that is wrong is skipped, see Warnings.
func LoadRegistry(janusRoot, configDir string) (*Registry, error) {
	reg := &Registry{items: make(map[string]Spec)}
	if err := reg.loadFromFS(providers.BuiltinFS, "."); err != nil {
		return nil, err
	}
	if janusRoot != "" {
		reg.loadFromDir(filepath.Join(janusRoot, "providers"))
	}
	if configDir != "" {
		reg.loadFromDir(filepath.Join(configDir, "providers"))
	}
	return reg, nil
}

func (r *Registry) loadFromFS(fsys fs.FS, dir string) error {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		if !validation.ValidProviderName(id) {
			continue
		}
		data, err := fs.ReadFile(fsys, filepath.ToSlash(filepath.Join(dir, entry.Name())))
		if err != nil {
			return err
		}
		spec, err := parseSpec(id, data)
		if err != nil {
			return err
		}
		r.items[id] = spec
	}
	return nil
}

func (r *Registry) loadFromDir(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			r.Warnings = append(r.Warnings, problem.New("tool-file-skipped", "file", dir).Because(err))
		}
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		if !validation.ValidProviderName(id) {
			continue
		}
		file := filepath.Join(dir, entry.Name())
		var spec Spec
		data, err := os.ReadFile(file)
		if err == nil {
			spec, err = parseSpec(id, data)
		}
		if err != nil {
			r.Warnings = append(r.Warnings, problem.New("tool-file-skipped", "file", file).Because(err))
			continue
		}
		r.items[id] = spec
	}
}

func parseSpec(id string, data []byte) (Spec, error) {
	var spec Spec
	if err := json.Unmarshal(data, &spec); err != nil {
		return Spec{}, err
	}
	spec.ID = id
	if spec.IsolationMode == "" {
		spec.IsolationMode = "env"
	}
	if spec.IsolationMode != "env" && spec.IsolationMode != "home" {
		return Spec{}, problem.New("tool-file-isolation", "value", spec.IsolationMode)
	}
	if spec.Binary == "" || spec.EnvVar == "" {
		return Spec{}, problem.New("tool-file-incomplete")
	}
	return spec, nil
}

func (r *Registry) Get(id string) (Spec, bool) {
	if !validation.ValidProviderName(id) {
		return Spec{}, false
	}
	spec, ok := r.items[id]
	return spec, ok
}

func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.items))
	for id := range r.items {
		names = append(names, id)
	}
	sort.Strings(names)
	return names
}

func (s Spec) ResolveBinary() string {
	if s.BinaryEnv != "" {
		if override := os.Getenv(s.BinaryEnv); override != "" {
			return override
		}
	}
	path, err := exec.LookPath(s.Binary)
	if err != nil {
		return ""
	}
	return path
}

func (s Spec) BinaryReady() (string, bool) {
	bin := s.ResolveBinary()
	if bin == "" {
		return "", false
	}
	info, err := os.Stat(bin)
	if err != nil || info.IsDir() {
		return "", false
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return "", false
	}
	return bin, true
}

func (s Spec) NativeHome(realHome string) string {
	if s.NativeHomeSubdir == "" {
		return realHome
	}
	return filepath.Join(realHome, filepath.FromSlash(s.NativeHomeSubdir))
}

func (s Spec) ConversationRoot(home string, isNative bool) (string, error) {
	sub := s.ConversationSubdir
	if isNative {
		sub = s.NativeConversationSubdir
	}
	cleanHome := filepath.Clean(home)
	if sub == "" {
		return cleanHome, nil
	}
	target := filepath.Clean(filepath.Join(cleanHome, filepath.FromSlash(sub)))
	rel, err := filepath.Rel(cleanHome, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid_provider_path")
	}
	return target, nil
}

func (s Spec) SkillDir(home string) string {
	sub := s.SkillSubdir
	if sub == "" {
		sub = "skills"
	}
	return filepath.Join(filepath.Clean(home), filepath.FromSlash(sub))
}

// IsolationVars is the variables BuildLaunchEnv sets to the folder of a profile.
func (s Spec) IsolationVars() []string {
	if s.IsolationMode == "home" {
		return []string{"HOME", "USERPROFILE"}
	}
	return []string{s.EnvVar}
}

// BuildLaunchEnv returns a copy of baseEnv with provider isolation applied.
func (s Spec) BuildLaunchEnv(baseEnv []string, realHome, profileHome string) []string {
	envMap := make(map[string]string, len(baseEnv)+8)
	keyCase := make(map[string]string, len(baseEnv)+8)
	for _, entry := range baseEnv {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		norm := k
		if runtime.GOOS == "windows" {
			norm = strings.ToUpper(k)
		}
		keyCase[norm] = k
		envMap[norm] = v
	}

	setEnv := func(k, v string) {
		norm := k
		if runtime.GOOS == "windows" {
			norm = strings.ToUpper(k)
		}
		if _, exists := keyCase[norm]; !exists {
			keyCase[norm] = k
		}
		envMap[norm] = v
	}
	getEnv := func(k string) string {
		norm := k
		if runtime.GOOS == "windows" {
			norm = strings.ToUpper(k)
		}
		return envMap[norm]
	}

	if s.IsolationMode == "home" {
		if s.PreserveHostXDG && realHome != "" {
			if getEnv("XDG_CONFIG_HOME") == "" {
				setEnv("XDG_CONFIG_HOME", filepath.Join(realHome, ".config"))
			}
			if getEnv("XDG_CACHE_HOME") == "" {
				setEnv("XDG_CACHE_HOME", filepath.Join(realHome, ".cache"))
			}
			if getEnv("XDG_DATA_HOME") == "" {
				setEnv("XDG_DATA_HOME", filepath.Join(realHome, ".local", "share"))
			}
			if getEnv("XDG_STATE_HOME") == "" {
				setEnv("XDG_STATE_HOME", filepath.Join(realHome, ".local", "state"))
			}
		}
		if s.PreserveGitConfig && realHome != "" && getEnv("GIT_CONFIG_GLOBAL") == "" {
			gitCfg := filepath.Join(realHome, ".gitconfig")
			if info, err := os.Stat(gitCfg); err == nil && !info.IsDir() {
				setEnv("GIT_CONFIG_GLOBAL", gitCfg)
			}
		}
		setEnv("HOME", profileHome)
		if runtime.GOOS == "windows" {
			setEnv("USERPROFILE", profileHome)
		}
	} else {
		setEnv(s.EnvVar, profileHome)
	}

	out := make([]string, 0, len(envMap))
	keys := make([]string, 0, len(envMap))
	for norm := range envMap {
		keys = append(keys, norm)
	}
	sort.Strings(keys)
	for _, norm := range keys {
		out = append(out, keyCase[norm]+"="+envMap[norm])
	}
	return out
}
