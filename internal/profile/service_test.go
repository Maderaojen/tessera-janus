package profile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Maderaojen/tessera-janus/internal/config"
	"github.com/Maderaojen/tessera-janus/internal/platform"
)

func setupTestEnv(t *testing.T) (svc *Service, tmp string, fakeBin string) {
	t.Helper()
	tmp = t.TempDir()
	realHome := filepath.Join(tmp, "home")
	cfgDir := filepath.Join(tmp, "config")
	binDir := filepath.Join(tmp, "bin")
	dataDir := filepath.Join(tmp, "data")
	skillSrc := filepath.Join(tmp, "mnemosyne")
	if err := os.MkdirAll(realHome, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(skillSrc, 0o755); err != nil {
		t.Fatal(err)
	}

	fakeBin = filepath.Join(tmp, "fake-cli")
	if err := os.WriteFile(fakeBin, []byte("#!/usr/bin/env sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", realHome)
	t.Setenv("JANUS_CONFIG_DIR", cfgDir)
	t.Setenv("JANUS_BIN_DIR", binDir)
	t.Setenv("JANUS_DATA_DIR", dataDir)
	t.Setenv("JANUS_MNEMOSYNE_SKILL_DIR", skillSrc)
	t.Setenv("JANUS_CLAUDE_BIN", fakeBin)
	t.Setenv("JANUS_CODEX_BIN", fakeBin)
	t.Setenv("JANUS_AGY_BIN", fakeBin)
	t.Setenv("JANUS_COPILOT_BIN", fakeBin)

	var err error
	svc, err = NewService()
	if err != nil {
		t.Fatal(err)
	}
	return svc, tmp, fakeBin
}

func TestCreateManageListRemoveLifecycle(t *testing.T) {
	svc, tmp, _ := setupTestEnv(t)

	// 1. Capabilities check
	caps := svc.ManageCapabilities()
	if caps.ProtocolVersion != 1 || len(caps.Providers) < 4 {
		t.Fatalf("unexpected capabilities: %+v", caps)
	}

	// 2. Create agy profile (verifies pre-created conversation_root and agy skill path)
	res, err := svc.Create(CreateInput{
		Provider: "agy",
		Name:     "work",
		Label:    "Work Agy",
	})
	if err != nil {
		t.Fatalf("Create agy failed: %v", err)
	}
	if res.Row.Command != "work" || res.Row.Label != "Work Agy" {
		t.Fatalf("unexpected create row: %+v", res.Row)
	}
	if info, err := os.Stat(res.Row.ConversationRoot); err != nil || !info.IsDir() {
		t.Fatalf("expected pre-created conversation_root %q, err=%v", res.Row.ConversationRoot, err)
	}
	agySkill := filepath.Join(res.Row.Home, ".gemini", "config", "skills", "mnemosyne")
	if _, err := os.Lstat(agySkill); err != nil {
		t.Fatalf("expected agy mnemosyne skill at %q: %v", agySkill, err)
	}

	// 3. ManageList compatibility
	listOut, err := svc.ManageList()
	if err != nil {
		t.Fatal(err)
	}
	if len(listOut.Profiles) != 1 || !listOut.Profiles[0].CommandReady || !listOut.Profiles[0].Installed {
		t.Fatalf("unexpected manage list: %+v", listOut)
	}

	// 4. Default remove keeps profile directory and removes wrapper
	rem, err := svc.Remove(RemoveInput{Name: "work", Purge: false})
	if err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	if rem.Purged {
		t.Fatal("default remove must not purge data")
	}
	if _, err := os.Stat(res.Row.Home); err != nil {
		t.Fatalf("expected profile dir to be preserved: %v", err)
	}
	if _, err := os.Lstat(platform.WrapperPath(svc.Paths.BinDir, "work")); !os.IsNotExist(err) {
		t.Fatalf("expected wrapper to be removed")
	}

	// 5. Re-import existing dir, then refuse --purge on unmanaged external dir
	extDir := filepath.Join(tmp, "external-claude")
	if err := os.MkdirAll(extDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(CreateInput{
		Provider:        "claude",
		Name:            "ext",
		ExplicitPath:    extDir,
		Command:         "claude-ext",
		ExplicitCommand: true,
	}); err != nil {
		t.Fatalf("import failed: %v", err)
	}
	if _, err := svc.Remove(RemoveInput{Name: "ext", Purge: true}); err == nil {
		t.Fatal("expected purge on external imported dir to be refused")
	} else {
		var pe ProtocolError
		if !errors.As(err, &pe) || pe.Code != "unmanaged_path" {
			t.Fatalf("expected unmanaged_path error, got %v", err)
		}
	}
	if _, err := svc.Remove(RemoveInput{Name: "ext", Purge: false}); err != nil {
		t.Fatalf("non-purge remove on external dir failed: %v", err)
	}

	// 6. Managed --purge removes directory under ProfileRoot
	if _, err := svc.Create(CreateInput{Provider: "codex", Name: "temp-codex"}); err != nil {
		t.Fatal(err)
	}
	managedHome := filepath.Join(svc.Paths.ProfileRoot, "temp-codex")
	remPurge, err := svc.Remove(RemoveInput{Name: "temp-codex", Purge: true})
	if err != nil || !remPurge.Purged {
		t.Fatalf("managed purge failed: res=%+v err=%v", remPurge, err)
	}
	if _, err := os.Stat(managedHome); !os.IsNotExist(err) {
		t.Fatalf("expected managed dir %q to be deleted", managedHome)
	}
}

func TestSecurityHardening(t *testing.T) {
	svc, tmp, _ := setupTestEnv(t)

	// 1. Reject traversal & invalid names / TSV injection
	for _, bad := range []CreateInput{
		{Provider: "../evil", Name: "p1"},
		{Provider: "claude", Name: "../evil"},
		{Provider: "claude", Name: "p2", ExplicitPath: "/tmp/a\tb"},
		{Provider: "claude", Name: "p3", ExplicitPath: "/tmp/a\nb"},
		{Provider: "claude", Name: "p4", Label: "bad\nlabel"},
	} {
		if _, err := svc.Create(bad); err == nil {
			t.Errorf("expected Create(%+v) to fail", bad)
		}
	}

	// 2. Reject explicit reserved or conflicting command
	if _, err := svc.Create(CreateInput{
		Provider:        "claude",
		Name:            "conflict",
		Command:         "claude",
		ExplicitCommand: true,
	}); err == nil {
		t.Fatal("expected explicit reserved command to fail")
	} else {
		var pe ProtocolError
		if !errors.As(err, &pe) || pe.Code != "command_exists" {
			t.Fatalf("expected command_exists, got %v", err)
		}
	}

	// 3. Refuse to overwrite dangling symlink at target command path
	if err := os.MkdirAll(svc.Paths.BinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(tmp, "outside_target")
	dangling := platform.WrapperPath(svc.Paths.BinDir, "dangling")
	if err := os.Symlink(outside, dangling); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(CreateInput{
		Provider:        "claude",
		Name:            "dangling",
		Command:         "dangling",
		ExplicitCommand: true,
	}); err == nil {
		t.Fatal("expected dangling symlink target to be rejected")
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatal("dangling symlink target must not be created")
	}

	// 4. Permissions on config dir, profiles.tsv, and new profile dir (Unix)
	res, err := svc.Create(CreateInput{Provider: "claude", Name: "permcheck"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(svc.Paths.ConfigDir); err != nil || st.Mode().Perm() != 0o700 {
			t.Errorf("config dir perm = %v, want 0700", st.Mode().Perm())
		}
		if st, err := os.Stat(svc.Paths.ProfilesFile); err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("profiles.tsv perm = %v, want 0600", st.Mode().Perm())
		}
		if st, err := os.Stat(res.Row.Home); err != nil || st.Mode().Perm() != 0o700 {
			t.Errorf("profile home perm = %v, want 0700", st.Mode().Perm())
		}
	}

	// 5. Refuse to remove a non-Janus binary at wrapper path
	foreign := platform.WrapperPath(svc.Paths.BinDir, "foreigncmd")
	if err := os.WriteFile(foreign, []byte("#!/usr/bin/env sh\necho foreign\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := platform.RemoveWrapper(svc.Paths.BinDir, "foreigncmd"); err == nil {
		t.Fatal("expected RemoveWrapper to refuse non-Janus binary")
	}

	// 6. Verify JSON output never emits null arrays when empty
	svc2, _, _ := setupTestEnv(t)
	items, err := svc2.ListAll()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(items)
	if !strings.HasPrefix(string(b), "[") {
		t.Fatalf("expected JSON array, got %s", string(b))
	}
	paths, err := svc2.ListPaths()
	if err != nil {
		t.Fatal(err)
	}
	pb, _ := json.Marshal(paths)
	if string(pb) != "[]" {
		t.Fatalf("expected empty JSON array [], got %s", string(pb))
	}
}

func TestInstallSelfVersionedAndSafe(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "built-janus")
	if err := os.WriteFile(src, []byte("fake-binary-content"), 0o755); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(tmp, "data")
	binDir := filepath.Join(tmp, "bin")
	cfgDir := filepath.Join(tmp, "config")

	res, err := InstallSelf(InstallOptions{
		DataDir:   dataDir,
		BinDir:    binDir,
		ConfigDir: cfgDir,
		SourceExe: src,
	})
	if err != nil {
		t.Fatalf("InstallSelf failed: %v", err)
	}
	if _, err := os.Stat(res.JanusBin); err != nil {
		t.Fatalf("missing installed janus: %v", err)
	}
	if _, err := os.Stat(res.JanusCLIBin); err != nil {
		t.Fatalf("missing installed janus-cli: %v", err)
	}

	// Refuse overwriting foreign janus-cli on Unix
	if runtime.GOOS != "windows" {
		_ = os.Remove(res.JanusCLIBin)
		if err := os.WriteFile(res.JanusCLIBin, []byte("foreign"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := InstallSelf(InstallOptions{
			DataDir:   dataDir,
			BinDir:    binDir,
			ConfigDir: cfgDir,
			SourceExe: src,
		}); err == nil {
			t.Fatal("expected InstallSelf to refuse overwriting foreign janus-cli")
		}
	}
}

func login(t *testing.T, home string) string {
	t.Helper()
	file := filepath.Join(home, ".credentials.json")
	if err := os.WriteFile(file, []byte("login"), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func mustCreate(t *testing.T, svc *Service, in CreateInput) ManageProfile {
	t.Helper()
	res, err := svc.Create(in)
	if err != nil {
		t.Fatalf("create %s: %v", in.Name, err)
	}
	return res.Row
}

func TestAFolderBelongsToOneProfile(t *testing.T) {
	svc, tmp, _ := setupTestEnv(t)
	work := mustCreate(t, svc, CreateInput{Provider: "claude", Name: "work"})
	outside := filepath.Join(tmp, "outside")
	if err := os.MkdirAll(filepath.Join(outside, "deep"), 0o700); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, svc, CreateInput{Provider: "claude", Name: "outside", ExplicitPath: outside})
	link := filepath.Join(tmp, "link")
	paths := map[string]string{
		"same": work.Home, "inside": filepath.Join(work.Home, "sub"), "root": svc.Paths.ProfileRoot,
		"above": tmp, "in another import": filepath.Join(outside, "deep"),
	}
	if os.Symlink(work.Home, link) == nil {
		paths["link"] = link
	}
	for name, path := range paths {
		if _, err := svc.Create(CreateInput{Provider: "claude", Name: "alias", ExplicitPath: path}); err == nil {
			t.Errorf("%s: %s was taken a second time", name, path)
		}
	}
}

func TestPurgeNeverTakesAnotherLogin(t *testing.T) {
	svc, tmp, _ := setupTestEnv(t)
	work := mustCreate(t, svc, CreateInput{Provider: "claude", Name: "work"})
	kept := login(t, work.Home)
	// Records an earlier version could have made.
	records, err := svc.Paths.LoadRecords()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(svc.Paths.ProfileRoot, "link")
	_ = os.Symlink(work.Home, link)
	inside := filepath.Join(work.Home, "inner")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, home := range map[string]string{"alias": work.Home, "link": link, "inner": inside, "external": filepath.Join(tmp, "x")} {
		records = append(records, config.Record{Name: name, Provider: "claude", Command: name, Home: home})
	}
	if err := svc.Paths.SaveRecordsAtomic(records); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"alias", "link", "inner", "external", "work"} { // work holds inner's folder
		if _, err := svc.Remove(RemoveInput{Name: name, Purge: true}); err == nil {
			t.Errorf("%s was purged", name)
		}
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatal("the login of work is gone")
	}
	for _, name := range []string{"alias", "link", "inner"} {
		if _, err := svc.Remove(RemoveInput{Name: name}); err != nil {
			t.Errorf("only unregistering %s: %v", name, err)
		}
	}
	if res, err := svc.Remove(RemoveInput{Name: "work", Purge: true}); err != nil || !res.Purged {
		t.Errorf("work alone can be purged: %+v %v", res, err)
	}
}

func TestAPurgeThatFailsCanBeRepeated(t *testing.T) {
	svc, _, _ := setupTestEnv(t)
	work := mustCreate(t, svc, CreateInput{Provider: "claude", Name: "work"})
	real := removeTree
	t.Cleanup(func() { removeTree = real })
	removeTree = func(string) error { return errors.New("in use") }
	if _, err := svc.Remove(RemoveInput{Name: "work", Purge: true}); err == nil {
		t.Fatal("it says it was purged")
	}
	removeTree = real
	if res, err := svc.Remove(RemoveInput{Name: "work", Purge: true}); err != nil || !res.Purged {
		t.Errorf("the second time: %+v %v", res, err)
	}
	if _, err := os.Stat(work.Home); err == nil {
		t.Error("still there")
	}
}

func TestPurgeAlsoDeletesReadOnlyFolders(t *testing.T) {
	svc, _, _ := setupTestEnv(t)
	work := mustCreate(t, svc, CreateInput{Provider: "claude", Name: "work"})
	cache := filepath.Join(work.Home, "cache", "deep")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	login(t, cache)
	_ = os.Chmod(cache, 0o500)
	_ = os.Chmod(filepath.Dir(cache), 0o500)
	if res, err := svc.Remove(RemoveInput{Name: "work", Purge: true}); err != nil || !res.Purged {
		t.Errorf("%+v %v", res, err)
	}
	if _, err := os.Stat(work.Home); err == nil {
		t.Error("still there")
	}
}
