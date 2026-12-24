package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Maderaojen/tessera-janus/internal/problem"
)

// Record represents a single row in profiles.tsv.
type Record struct {
	Name     string
	Provider string
	Command  string
	Home     string
}

// Paths holds resolved configuration, binary, and installation directories.
type Paths struct {
	RealHome     string
	MaderaHome   string
	ConfigDir    string
	ProfilesFile string
	ProfileRoot  string
	LabelsFile   string
	BinDir       string
	DataDir      string
	JanusRoot    string
}

func ResolvePaths() (Paths, error) {
	realHome, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}

	maderaHome := os.Getenv("MADERA_HOME")
	if maderaHome == "" {
		xdg := os.Getenv("XDG_CONFIG_HOME")
		if xdg != "" {
			maderaHome = filepath.Join(xdg, "madera")
		} else if runtime.GOOS == "windows" {
			if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
				maderaHome = filepath.Join(cfgDir, "madera")
			} else {
				maderaHome = filepath.Join(realHome, ".config", "madera")
			}
		} else {
			maderaHome = filepath.Join(realHome, ".config", "madera")
		}
	}

	configDir := os.Getenv("JANUS_CONFIG_DIR")
	if configDir == "" {
		configDir = filepath.Join(maderaHome, "janus")
	}

	binDir := os.Getenv("JANUS_BIN_DIR")
	if binDir == "" {
		binDir = filepath.Join(realHome, ".local", "bin")
	}

	dataDir := os.Getenv("JANUS_DATA_DIR")
	if dataDir == "" {
		dataDir = filepath.Join(realHome, ".local", "share", "janus")
	}

	return Paths{
		RealHome:     realHome,
		MaderaHome:   maderaHome,
		ConfigDir:    configDir,
		ProfilesFile: filepath.Join(configDir, "profiles.tsv"),
		ProfileRoot:  filepath.Join(configDir, "profiles"),
		LabelsFile:   filepath.Join(configDir, "labels.json"),
		BinDir:       binDir,
		DataDir:      dataDir,
		JanusRoot:    os.Getenv("JANUS_ROOT"),
	}, nil
}

func (p Paths) EnsureDirs() error {
	for _, dir := range []string{p.ConfigDir, p.ProfileRoot} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		_ = os.Chmod(dir, 0o700)
	}
	return nil
}

var ErrInvalidRegistry = errors.New("invalid_registry")

// LoadRecords returns the profiles. With an ErrInvalidRegistry it still returns
// the lines that are right: good enough to start one, not to write the file again.
func (p Paths) LoadRecords() ([]Record, error) {
	data, err := os.ReadFile(p.ProfilesFile)
	if err != nil {
		if os.IsNotExist(err) {
			return []Record{}, nil
		}
		return nil, err
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	records := make([]Record, 0, len(lines))
	var damaged []int
	for i, line := range lines {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 4 || slices.Contains(fields, "") {
			damaged = append(damaged, i+1)
			continue
		}
		records = append(records, Record{
			Name:     fields[0],
			Provider: fields[1],
			Command:  fields[2],
			Home:     fields[3],
		})
	}
	if len(damaged) > 0 {
		lines := strings.Trim(strings.ReplaceAll(fmt.Sprint(damaged), " ", ", "), "[]")
		return records, problem.Coded("invalid_registry", "registry-damaged", "file", p.ProfilesFile, "lines", lines).Because(ErrInvalidRegistry)
	}
	return records, nil
}

func (p Paths) SaveRecordsAtomic(records []Record) error {
	if err := p.EnsureDirs(); err != nil {
		return err
	}
	var b strings.Builder
	for _, r := range records {
		for _, field := range []string{r.Name, r.Provider, r.Command, r.Home} {
			if strings.ContainsAny(field, "\t\n\r") {
				return fmt.Errorf("control character in profile record")
			}
		}
		b.WriteString(r.Name)
		b.WriteByte('\t')
		b.WriteString(r.Provider)
		b.WriteByte('\t')
		b.WriteString(r.Command)
		b.WriteByte('\t')
		b.WriteString(r.Home)
		b.WriteByte('\n')
	}
	return WriteFileAtomic(p.ProfilesFile, []byte(b.String()), 0o600)
}

func (p Paths) LoadLabels() (map[string]string, error) {
	data, err := os.ReadFile(p.LabelsFile)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	if strings.TrimSpace(string(data)) == "" {
		return map[string]string{}, nil
	}
	var labels map[string]string
	if err := json.Unmarshal(data, &labels); err != nil {
		return nil, problem.New("labels-damaged", "file", p.LabelsFile).Because(err)
	}
	if labels == nil {
		labels = map[string]string{}
	}
	return labels, nil
}

func (p Paths) SaveLabelsAtomic(labels map[string]string) error {
	if err := p.EnsureDirs(); err != nil {
		return err
	}
	if labels == nil {
		labels = map[string]string{}
	}
	data, err := json.Marshal(labels)
	if err != nil {
		return err
	}
	return WriteFileAtomic(p.LabelsFile, append(data, '\n'), 0o600)
}

func WriteFileAtomic(target string, content []byte, perm os.FileMode) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".janus-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}
