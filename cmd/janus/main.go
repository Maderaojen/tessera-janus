package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Maderaojen/tessera-janus/internal/platform"
	"github.com/Maderaojen/tessera-janus/internal/problem"
	"github.com/Maderaojen/tessera-janus/internal/profile"
	"github.com/Maderaojen/tessera-janus/internal/provider"
	"github.com/Maderaojen/tessera-janus/internal/text"
	"github.com/Maderaojen/tessera-janus/internal/ui"
	"github.com/Maderaojen/tessera-janus/internal/validation"
	"github.com/Maderaojen/tessera-janus/internal/version"
)

func main() {
	os.Exit(runMain(os.Args))
}

type app struct {
	text *text.Text
	svc  *profile.Service
}

// line shows s without what a terminal would act on: names and paths can hold it.
func line(w io.Writer, s string) {
	fmt.Fprintln(w, validation.Printable(s))
}

func (a *app) say(key string, pairs ...string) {
	line(os.Stdout, a.text.Get(key, pairs...))
}

// ask leaves the cursor behind the question.
func (a *app) ask(key string, pairs ...string) {
	fmt.Print(validation.Printable(a.text.Get(key, pairs...)))
}

func (a *app) fail(err error) int {
	line(os.Stderr, a.text.Error(err))
	return 1
}

// misused is for a command line that cannot be understood.
func (a *app) misused(command string, err error) int {
	a.fail(err)
	line(os.Stderr, a.text.Get("see-help", "command", strings.TrimSpace("janus "+command)+" --help"))
	return 1
}

func isHelp(arg string) bool { return arg == "-h" || arg == "--help" }

func runMain(args []string) int {
	a := &app{text: text.New()}
	base := strings.ToLower(filepath.Base(args[0]))
	if base == "janus-cli" || base == "janus-cli.exe" {
		if slices.ContainsFunc(args[1:], isHelp) {
			fmt.Print(a.help("janus-cli"))
			return 0
		}
		args = []string{args[0], "ui"}
	}

	if len(args) < 2 {
		fmt.Fprint(os.Stderr, a.help(""))
		return 1
	}
	command, rest := args[1], args[2:]
	switch command {
	case "--version", "-v", "-V", "version":
		fmt.Println(version.Version)
		return 0
	case "-h", "--help", "help":
		if len(rest) > 0 && usages[rest[0]] != nil {
			fmt.Print(a.help(rest[0]))
		} else {
			fmt.Print(a.help(""))
		}
		return 0
	}
	if usages[command] == nil {
		return a.misused("", problem.New("command-unknown", "command", command))
	}
	if len(rest) > 0 && isHelp(rest[0]) {
		fmt.Print(a.help(command))
		return 0
	}

	var err error
	a.svc, err = profile.NewService()
	if err != nil {
		a.fail(err)
		if command == "manage" {
			return handleManageErr(err)
		}
		return 1
	}
	// To standard error: standard output is read by programs.
	for _, warning := range a.svc.Warnings() {
		line(os.Stderr, "janus: "+a.text.Error(warning))
	}

	switch command {
	case "ui":
		return ui.RunDashboard(a.svc)
	case "manage":
		return runManage(a.svc, rest)
	case "add":
		return a.runAdd(rest)
	case "import":
		return a.runImport(rest)
	case "remove":
		return a.runRemove(rest)
	case "list":
		return a.runList(rest)
	case "paths":
		return a.runPaths(rest)
	case "run":
		return a.runExec(rest)
	case "doctor":
		return a.runDoctor(rest)
	case "install":
		return a.runInstall(rest)
	default:
		return a.runUninstall(rest)
	}
}

func writeJSONError(code string) int {
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
		"error": map[string]string{"code": code},
	})
	return 1
}

func writeJSON(value any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(value)
}

func handleManageErr(err error) int {
	var pe profile.ProtocolError
	if errors.As(err, &pe) && pe.Code != "" {
		return writeJSONError(pe.Code)
	}
	return writeJSONError("operation_failed")
}

func runManage(svc *profile.Service, args []string) int {
	if len(args) == 0 {
		return writeJSONError("operation_failed")
	}
	answer := func(value any, err error) int {
		if err != nil {
			return handleManageErr(err)
		}
		if err := writeJSON(value); err != nil {
			return writeJSONError("operation_failed")
		}
		return 0
	}
	switch args[0] {
	case "capabilities":
		return answer(svc.ManageCapabilities(), nil)
	case "list":
		out, err := svc.ManageList()
		return answer(out, err)
	case "create":
		fs := flag.NewFlagSet("create", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		prov := fs.String("provider", "", "")
		name := fs.String("name", "", "")
		cmd := fs.String("command", "", "")
		label := fs.String("label", "", "")
		pathFlag := fs.String("path", "", "")
		if err := fs.Parse(args[1:]); err != nil || *prov == "" || *name == "" {
			return writeJSONError("invalid_name")
		}
		res, err := svc.Create(profile.CreateInput{
			Provider:        *prov,
			Name:            *name,
			Label:           *label,
			Command:         *cmd,
			ExplicitCommand: *cmd != "",
			ExplicitPath:    *pathFlag,
		})
		return answer(res.Row, err)
	case "remove":
		fs := flag.NewFlagSet("remove", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		name := fs.String("name", "", "")
		purge := fs.Bool("purge", false, "")
		if err := fs.Parse(args[1:]); err != nil || *name == "" {
			return writeJSONError("invalid_name")
		}
		res, err := svc.Remove(profile.RemoveInput{Name: *name, Purge: *purge})
		return answer(res, err)
	default:
		return writeJSONError("operation_failed")
	}
}

func (a *app) yes(answer string) bool {
	answer = strings.TrimSpace(answer)
	return strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes")
}

func (a *app) runAdd(args []string) int {
	if len(args) > 0 {
		return a.misused("add", problem.New("too-many-words"))
	}
	tool, err := platform.SelectItem(a.text.Get("choose-tool"), a.text.Get("choose-number"), a.svc.Registry.Names())
	if err != nil {
		return a.fail(problem.New("nothing-chosen"))
	}
	spec, _ := a.svc.Registry.Get(tool)
	reader := bufio.NewReader(os.Stdin)
	if _, ready := spec.BinaryReady(); !ready {
		url := provider.InstallURL(tool)
		if url == "" || !platform.IsTerminal(os.Stdin) {
			return a.fail(problem.New("tool-by-hand", "tool", tool))
		}
		a.say("tool-not-there", "tool", tool)
		a.ask("tool-install-ask", "url", url)
		answer, err := reader.ReadString('\n')
		if err != nil || !a.yes(answer) {
			return 1
		}
		if err := provider.Install(tool); err != nil {
			return a.fail(err)
		}
		if _, ok := spec.BinaryReady(); !ok {
			return a.fail(problem.New("tool-not-on-path", "tool", tool))
		}
	}
	a.ask("ask-profile")
	nameLine, _ := reader.ReadString('\n')
	name := strings.TrimSpace(nameLine)
	if !validation.ValidProfileName(name) {
		return a.fail(problem.New("profile-name-invalid"))
	}
	command := a.svc.DefaultCommand(tool, name)
	a.ask("ask-command", "command", command)
	cmdLine, _ := reader.ReadString('\n')
	typed := strings.TrimSpace(cmdLine)
	if typed != "" {
		command = typed
	}
	res, err := a.svc.Create(profile.CreateInput{
		Provider:        tool,
		Name:            name,
		Command:         command,
		ExplicitCommand: typed != "",
	})
	if err != nil {
		return a.fail(err)
	}
	fmt.Println()
	a.say("added", "profile", name, "tool", tool)
	a.say("added-start", "command", res.Row.Command)
	a.sayWhenNotOnPath(name)
	a.say("added-settings", "path", a.short(res.Row.Home), "usual", a.short(spec.NativeHome(a.svc.Paths.RealHome)))
	return 0
}

// sayWhenNotOnPath is for a command that the shell will not find.
func (a *app) sayWhenNotOnPath(name string) {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.Clean(dir) == filepath.Clean(a.svc.Paths.BinDir) {
			return
		}
	}
	a.say("not-on-path", "folder", a.svc.Paths.BinDir, "command", profile.ShellWords("janus", "run", name))
}

// short is a path as a person writes it.
func (a *app) short(path string) string { return ui.CompactHome(path, a.svc.Paths.RealHome) }

func (a *app) runImport(args []string) int {
	if len(args) < 3 || len(args) > 4 {
		return a.misused("import", problem.New("import-words"))
	}
	command := ""
	if len(args) == 4 {
		command = args[3]
	}
	res, err := a.svc.Create(profile.CreateInput{
		Provider:        args[0],
		Name:            args[1],
		ExplicitPath:    args[2],
		Command:         command,
		ExplicitCommand: len(args) == 4,
		Import:          true,
	})
	if err != nil {
		return a.fail(err)
	}
	a.say("imported", "profile", res.Row.Name, "path", a.short(res.Row.Home))
	a.say("imported-start", "command", res.Row.Command)
	a.sayWhenNotOnPath(res.Row.Name)
	return 0
}

func (a *app) chooseProfile() (string, int) {
	records, err := a.svc.Records()
	if err != nil {
		return "", a.fail(err)
	}
	if len(records) == 0 {
		return "", a.fail(problem.New("no-profiles"))
	}
	names := make([]string, 0, len(records))
	for _, r := range records {
		names = append(names, r.Name)
	}
	chosen, err := platform.SelectItem(a.text.Get("choose-profile"), a.text.Get("choose-number"), names)
	if err != nil {
		return "", a.fail(problem.New("nothing-chosen"))
	}
	return chosen, 0
}

func (a *app) runRemove(args []string) int {
	purge := false
	yes := false
	var target string
	for _, arg := range args {
		switch {
		case arg == "--purge":
			purge = true
		case arg == "--yes" || arg == "-y":
			yes = true
		case strings.HasPrefix(arg, "-"):
			return a.misused("remove", problem.New("option-unknown", "option", arg))
		case target != "":
			return a.misused("remove", problem.New("too-many-words"))
		default:
			target = arg
		}
	}
	// What is piped in is no answer to a question about deleting.
	if purge && !platform.IsTerminal(os.Stdin) && (!yes || target == "") {
		return a.fail(problem.New("purge-needs-yes"))
	}
	if target == "" {
		var code int
		if target, code = a.chooseProfile(); code != 0 {
			return code
		}
	}
	if purge && !yes {
		a.ask("purge-ask", "profile", target)
		answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if !a.yes(answer) {
			return a.fail(problem.New("cancelled"))
		}
	}
	res, err := a.svc.Remove(profile.RemoveInput{Name: target, Purge: purge})
	if err != nil {
		return a.fail(err)
	}
	a.say("removed", "profile", res.Name, "command", res.Command)
	if res.Purged {
		a.say("removed-purged", "path", a.short(res.Home))
	} else if res.Existed {
		a.say("removed-kept", "path", a.short(res.Home))
		a.say("removed-again", "command", profile.ShellWords("janus", "import", res.Provider, res.Name, res.Home))
	}
	return 0
}

// wantsJSON reads the only option of list and paths.
func (a *app) wantsJSON(command string, args []string) (bool, int) {
	switch {
	case len(args) == 0:
		return false, 0
	case args[0] != "--json":
		return false, a.misused(command, problem.New("option-unknown", "option", args[0]))
	case len(args) > 1:
		return false, a.misused(command, problem.New("too-many-words"))
	}
	return true, 0
}

func (a *app) runList(args []string) int {
	asJSON, code := a.wantsJSON("list", args)
	if code != 0 {
		return code
	}
	items, err := a.svc.ListAll()
	if err != nil {
		return a.fail(err)
	}
	if asJSON {
		if err := writeJSON(items); err != nil {
			return a.fail(err)
		}
		return 0
	}
	own := [][]string{{a.text.Get("col-profile"), a.text.Get("col-tool"), a.text.Get("col-command"), a.text.Get("col-state"), a.text.Get("col-folder")}}
	usual := [][]string{{a.text.Get("col-command"), a.text.Get("col-folder")}}
	for _, it := range items {
		if it.Source == "janus" {
			own = append(own, []string{it.Name, it.Provider, it.Command, ui.State(a.text, it.State), a.short(it.Home)})
		} else if spec, ok := a.svc.Registry.Get(it.Provider); ok && installed(spec) {
			usual = append(usual, []string{it.Command, a.short(it.Home)})
		}
	}
	if len(own) == 1 {
		a.say("no-profiles")
	} else {
		table(own)
	}
	if len(usual) > 1 {
		fmt.Println()
		a.say("list-usual")
		table(usual)
	}
	return 0
}

func installed(spec provider.Spec) bool {
	_, ready := spec.BinaryReady()
	return ready
}

// table shows rows with their columns under each other.
func table(rows [][]string) {
	wide := make([]int, len(rows[0]))
	for _, row := range rows {
		for i := range row {
			row[i] = validation.Printable(row[i])
			wide[i] = max(wide[i], ui.DisplayWidth(row[i]))
		}
	}
	for _, row := range rows {
		var b strings.Builder
		for i, cell := range row {
			b.WriteString(ui.PadRight(cell, wide[i]+2))
		}
		fmt.Println(strings.TrimRight(b.String(), " "))
	}
}

func (a *app) runPaths(args []string) int {
	asJSON, code := a.wantsJSON("paths", args)
	if code != 0 {
		return code
	}
	if asJSON {
		items, err := a.svc.ListPaths()
		if err == nil {
			err = writeJSON(items)
		}
		if err != nil {
			return a.fail(err)
		}
		return 0
	}
	records, err := a.svc.Records()
	if err != nil {
		return a.fail(err)
	}
	for _, r := range records {
		// Read by scripts: the same in every language.
		var fields []string
		for _, field := range []string{r.Name, r.Provider, r.Command, r.Home} {
			fields = append(fields, validation.Printable(field))
		}
		fmt.Println(strings.Join(fields, "\t"))
	}
	return 0
}

func (a *app) runExec(args []string) int {
	if len(args) == 0 {
		target, code := a.chooseProfile()
		if code != 0 {
			return code
		}
		args = []string{target}
	}
	if err := a.svc.Run(args[0], args[1:]); err != nil {
		var exitErr interface{ ExitCode() int }
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		return a.fail(err)
	}
	return 0
}

func (a *app) runDoctor(args []string) int {
	if len(args) > 0 {
		return a.misused("doctor", problem.New("too-many-words"))
	}
	rep, err := a.svc.Doctor()
	if err != nil {
		return a.fail(err)
	}
	a.say("doctor-tools")
	for _, p := range rep.Providers {
		bin := p.Binary
		if bin == "" {
			bin = a.text.Get("not-installed")
		}
		line(os.Stdout, "  "+ui.PadRight(p.ID, 10)+bin)
		for _, name := range p.LoginVars {
			line(os.Stdout, "    ! "+a.text.Get("login-variable", "variable", name, "tool", p.ID))
		}
	}
	fmt.Println()
	if len(rep.Profiles) == 0 {
		a.say("no-profiles")
		return 0
	}
	a.say("doctor-profiles")
	for _, prof := range rep.Profiles {
		line(os.Stdout, "  "+ui.PadRight(prof.Name, 20)+" "+ui.Issues(a.text, prof))
	}
	return 0
}

// installFlags is what install and uninstall take.
func (a *app) installFlags(command string, args []string) (opts profile.InstallOptions, yes bool, err error) {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dataDir := fs.String("data-dir", a.svc.Paths.DataDir, "")
	binDir := fs.String("bin-dir", a.svc.Paths.BinDir, "")
	if command == "uninstall" {
		fs.BoolVar(&yes, "yes", false, "")
		fs.BoolVar(&yes, "y", false, "")
	}
	if err := fs.Parse(args); err != nil {
		return opts, false, problem.New("options-wrong").Because(err)
	}
	if fs.NArg() > 0 {
		return opts, false, problem.New("too-many-words")
	}
	return profile.InstallOptions{DataDir: *dataDir, BinDir: *binDir, ConfigDir: a.svc.Paths.ConfigDir}, yes, nil
}

func (a *app) runInstall(args []string) int {
	opts, _, err := a.installFlags("install", args)
	if err != nil {
		return a.misused("install", err)
	}
	res, err := profile.InstallSelf(opts)
	if err != nil {
		return a.fail(err)
	}
	a.say("installed", "version", version.Version, "file", a.short(res.JanusBin))
	if opts.BinDir == a.svc.Paths.BinDir {
		if back := a.svc.RestoreCommands(); len(back) > 0 {
			a.say("installed-commands", "commands", strings.Join(back, ", "))
		}
	}
	return 0
}

func (a *app) runUninstall(args []string) int {
	opts, yes, err := a.installFlags("uninstall", args)
	if err != nil {
		return a.misused("uninstall", err)
	}
	if err := a.svc.CanUninstall(opts); err != nil {
		return a.fail(err)
	}
	if !yes {
		if !platform.IsTerminal(os.Stdin) {
			return a.fail(problem.New("uninstall-needs-yes"))
		}
		a.ask("uninstall-ask")
		answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if !a.yes(answer) {
			return a.fail(problem.New("cancelled"))
		}
	}
	self, _ := os.Executable()
	res, err := a.svc.Uninstall(opts)
	if err != nil {
		return a.fail(err)
	}
	a.say("uninstalled")
	if len(res.Commands) > 0 {
		a.say("uninstalled-commands", "commands", strings.Join(res.Commands, ", "))
	}
	for _, file := range res.Kept {
		a.say("uninstalled-kept", "file", a.short(file))
	}
	if _, err := os.Stat(self); err == nil && self != "" {
		a.say("uninstalled-self", "file", a.short(self))
	}
	if _, err := os.Stat(a.svc.Paths.ConfigDir); err == nil {
		a.say("uninstalled-data", "path", a.short(a.svc.Paths.ConfigDir))
	}
	for _, r := range res.Profiles {
		if !profile.IsUnder(r.Home, a.svc.Paths.ConfigDir) {
			line(os.Stdout, "  "+a.short(r.Home))
		}
	}
	return 0
}
