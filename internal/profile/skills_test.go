package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewProfilesGetTheSharedSkills(t *testing.T) {
	svc, _, _ := setupTestEnv(t)
	shared := filepath.Join(svc.Paths.ConfigDir, "skills")
	for _, name := range []string{"review", "notes"} {
		if err := os.MkdirAll(filepath.Join(shared, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	probe := filepath.Join(svc.Paths.ConfigDir, "probe")
	if os.Symlink(shared, probe) != nil {
		t.Skip("no links here")
	}
	work := mustCreate(t, svc, CreateInput{Provider: "claude", Name: "work"})
	agy := mustCreate(t, svc, CreateInput{Provider: "agy", Name: "google"})
	for _, dir := range []string{filepath.Join(work.Home, "skills"), filepath.Join(agy.Home, ".gemini", "config", "skills")} {
		for _, name := range []string{"review", "notes", "mnemosyne"} {
			if info, err := os.Stat(filepath.Join(dir, name)); err != nil || !info.IsDir() {
				t.Errorf("%s: %v", name, err)
			}
		}
	}

	// An imported folder keeps the skill it has.
	own := filepath.Join(svc.Paths.RealHome, "old", "skills", "review")
	if err := os.MkdirAll(own, 0o700); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, svc, CreateInput{Provider: "claude", Name: "old", ExplicitPath: filepath.Join(svc.Paths.RealHome, "old"), Import: true})
	if info, err := os.Lstat(own); err != nil || !info.IsDir() {
		t.Errorf("replaced: %v", err)
	}
}
