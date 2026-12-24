package main

import (
	"strings"

	"github.com/Maderaojen/tessera-janus/internal/ui"
)

// usages is how each command is written.
var usages = map[string][]string{
	"add":       {"janus add"},
	"import":    {"janus import TOOL PROFILE FOLDER [COMMAND]"},
	"list":      {"janus list [--json]"},
	"run":       {"janus run [PROFILE] [ARGUMENTS...]"},
	"remove":    {"janus remove [--purge] [--yes] [PROFILE]"},
	"doctor":    {"janus doctor"},
	"ui":        {"janus ui", "janus-cli"},
	"paths":     {"janus paths [--json]"},
	"install":   {"janus install [--bin-dir FOLDER] [--data-dir FOLDER]"},
	"uninstall": {"janus uninstall [--yes] [--bin-dir FOLDER] [--data-dir FOLDER]"},
	"manage": {
		"janus manage capabilities",
		"janus manage list",
		"janus manage create --provider TOOL --name PROFILE [--command COMMAND] [--label LABEL] [--path FOLDER]",
		"janus manage remove --name PROFILE [--purge]",
	},
}

// abouts is one sentence about each command, in the order they are shown.
var abouts = [][2]string{
	{"add", "help-add"}, {"import", "help-import"}, {"list", "help-list"}, {"run", "help-run"},
	{"remove", "help-remove"}, {"doctor", "help-doctor"}, {"ui", "help-ui"}, {"paths", "help-paths"},
	{"install", "help-install"}, {"uninstall", "help-uninstall"}, {"manage", "help-manage"},
}

// details is what the parts of a command mean.
var details = map[string][][2]string{
	"import":  {{"TOOL", "help-tool"}, {"PROFILE", "help-profile"}, {"FOLDER", "help-folder"}, {"COMMAND", "help-command"}},
	"list":    {{"--json", "help-json"}},
	"run":     {{"PROFILE", "help-run-profile"}, {"ARGUMENTS", "help-arguments"}},
	"remove":  {{"--purge", "help-purge"}, {"-y, --yes", "help-yes"}},
	"paths":   {{"--json", "help-json"}},
	"install": {{"--bin-dir", "help-bin-dir"}, {"--data-dir", "help-data-dir"}},
	"uninstall": {
		{"-y, --yes", "help-yes"}, {"--bin-dir", "help-bin-dir"}, {"--data-dir", "help-data-dir"},
	},
}

func (a *app) help(command string) string {
	t := func(key string) string { return a.text.Get(key) }
	var b strings.Builder
	usage := func(lines ...string) {
		title := t("usage-title") + " "
		b.WriteString("\n" + title + strings.Join(lines, "\n"+strings.Repeat(" ", ui.DisplayWidth(title))) + "\n")
	}
	table := func(rows [][2]string) {
		wide := 0
		for _, r := range rows {
			wide = max(wide, len(r[0]))
		}
		for _, r := range rows {
			b.WriteString("  " + ui.PadRight(r[0], wide+2) + t(r[1]) + "\n")
		}
	}
	help := [2]string{"-h, --help", "help-help"}

	if command == "" {
		b.WriteString(t("about") + "\n")
		usage("janus COMMAND", "janus-cli")
		b.WriteString("\n" + t("commands-title") + "\n")
		table(abouts)
		b.WriteString("\n" + t("options-title") + "\n")
		table([][2]string{help, {"-v, --version", "help-version"}})
		b.WriteString("\n" + a.text.Get("help-more", "command", "janus COMMAND --help") + "\n")
		return b.String()
	}
	if command == "janus-cli" {
		command = "ui"
	}
	for _, about := range abouts {
		if about[0] == command {
			b.WriteString(t(about[1]) + "\n")
		}
	}
	usage(usages[command]...)
	b.WriteString("\n")
	table(append(append([][2]string{}, details[command]...), help))
	return b.String()
}
