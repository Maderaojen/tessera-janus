package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Maderaojen/tessera-janus/internal/profile"
	"github.com/Maderaojen/tessera-janus/internal/provider"
	"github.com/Maderaojen/tessera-janus/internal/text"
	"github.com/Maderaojen/tessera-janus/internal/version"
)

const (
	ansiReset   = "\x1b[0m"
	ansiBold    = "\x1b[1m"
	ansiDim     = "\x1b[38;5;244m"
	ansiBorder  = "\x1b[38;5;240m"
	ansiHeader  = "\x1b[48;5;236m\x1b[38;5;255m"
	ansiAccent  = "\x1b[38;5;117m"
	ansiSelect  = "\x1b[48;5;238m\x1b[38;5;255m"
	ansiGreen   = "\x1b[38;5;114m"
	ansiBlue    = "\x1b[38;5;110m"
	ansiAmber   = "\x1b[38;5;221m"
	ansiRed     = "\x1b[38;5;203m"
	ansiMagenta = "\x1b[38;5;183m"
)

func providerColor(id string) string {
	switch id {
	case "claude":
		return ansiAmber
	case "codex":
		return ansiGreen
	case "agy":
		return ansiAccent
	case "copilot":
		return ansiMagenta
	default:
		return ansiBlue
	}
}

// CompactHome is p with ~ for the home folder.
func CompactHome(p, realHome string) string {
	if realHome == "" {
		return p
	}
	if p == realHome {
		return "~"
	}
	if strings.HasPrefix(p, realHome+"/") || strings.HasPrefix(p, realHome+`\`) {
		return "~" + p[len(realHome):]
	}
	return p
}

// Render builds the complete frame buffer for the given terminal dimensions.
func Render(s *AppState, width, height int) string {
	if width < 36 {
		width = 36
	}
	if height < 12 {
		height = 12
	}

	var lines []string
	switch s.Mode {
	case ViewDashboard:
		lines = renderDashboard(s, width, height)
	case ViewDetail:
		lines = renderDetail(s, width, height)
	case ViewAdd:
		lines = renderAdd(s, width, height)
	case ViewRemove:
		lines = renderRemove(s, width, height)
	case ViewDoctor:
		lines = renderDoctor(s, width, height)
	case ViewPaths:
		lines = renderPaths(s, width, height)
	}

	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}

	var out strings.Builder
	out.WriteString("\x1b[H")
	for i, line := range lines {
		out.WriteString(clipANSIToWidth(onlyColors(line), width))
		out.WriteString(ansiReset)
		out.WriteString("\x1b[K")
		if i < len(lines)-1 {
			out.WriteString("\r\n")
		}
	}
	return out.String()
}

// clipANSIToWidth ensures visible width never exceeds maxW even on narrow terminals.
func clipANSIToWidth(s string, maxW int) string {
	if DisplayWidth(s) <= maxW {
		return s
	}
	return Truncate(StripANSI(s), maxW)
}

func renderHeader(s *AppState, width int) string {
	janusCount, nativeCount := 0, 0
	for _, it := range s.AllItems {
		if it.Source == "native" {
			nativeCount++
		} else {
			janusCount++
		}
	}
	left := fmt.Sprintf(" %s◆ JANUS%s  %sv%s%s", ansiAccent+ansiBold, ansiReset+ansiHeader, ansiDim, version.Version, ansiReset+ansiHeader)
	right := s.Text.Get("panel-counts", "profiles", strconv.Itoa(janusCount), "usual", strconv.Itoa(nativeCount)) + " "
	if s.SearchQuery != "" {
		right = s.Text.Get("panel-filter", "words", s.SearchQuery, "count", strconv.Itoa(len(s.Filtered))) + " · " + right
	}
	gap := width - DisplayWidth(left) - DisplayWidth(right)
	if gap < 1 {
		gap = 1
	}
	return ansiHeader + left + strings.Repeat(" ", gap) + right + ansiReset
}

func renderFooter(s *AppState, width int, hints string) string {
	if s.Toast.Message != "" {
		color := ansiGreen
		icon := "✓"
		if s.Toast.IsError {
			color = ansiRed
			icon = "✗"
		}
		msg := fmt.Sprintf(" %s%s %s%s", color+ansiBold, icon, s.Toast.Message, ansiReset)
		return PadRight(msg, width)
	}
	return " " + ansiDim + Truncate(hints, width-1) + ansiReset
}

func boxTop(title string, innerW int) string {
	if title == "" {
		return ansiBorder + "╭" + strings.Repeat("─", innerW) + "╮" + ansiReset
	}
	label := " " + title + " "
	rem := innerW - DisplayWidth(label) - 1
	if rem < 0 {
		rem = 0
	}
	return ansiBorder + "╭─" + ansiReset + ansiBold + label + ansiReset + ansiBorder + strings.Repeat("─", rem) + "╮" + ansiReset
}

func boxRow(content string, innerW int) string {
	padded := PadRight(content, innerW)
	return ansiBorder + "│" + ansiReset + padded + ansiBorder + "│" + ansiReset
}

// errorRows is a message that may be longer than a row.
func errorRows(message string, innerW int) []string {
	var rows []string
	for _, line := range wrap(message, innerW-4) {
		rows = append(rows, boxRow("  "+ansiRed+line+ansiReset, innerW))
	}
	return rows
}

func pathRow(title, path string, innerW int) string {
	title = PadRight(title, 14)
	return "    " + ansiDim + title + ansiReset + " " + TruncatePath(path, innerW-6-DisplayWidth(title))
}

// State is the state of a profile in words.
func State(t *text.Text, state string) string {
	switch state {
	case "ready":
		return t.Get("state-ready")
	case "missing":
		return t.Get("state-missing")
	}
	return t.Get("state-external")
}

// Issues is what doctor found about a profile.
func Issues(t *text.Text, p profile.DoctorProfile) string {
	if len(p.Issues) == 0 {
		return t.Get("state-ready")
	}
	var all []string
	for _, issue := range p.Issues {
		all = append(all, t.Error(issue))
	}
	return strings.Join(all, " ")
}

func boxBottom(innerW int) string {
	return ansiBorder + "╰" + strings.Repeat("─", innerW) + "╯" + ansiReset
}

func renderDashboard(s *AppState, width, height int) []string {
	lines := make([]string, 0, height)
	lines = append(lines, renderHeader(s, width))

	if s.SearchActive {
		searchLine := fmt.Sprintf(" %s/%s %s%s_%s", ansiAccent+ansiBold, ansiReset, s.SearchQuery, ansiAccent, ansiReset)
		lines = append(lines, PadRight(searchLine, width))
	} else {
		lines = append(lines, "")
	}

	innerW := width - 2
	if innerW < 20 {
		innerW = 20
	}

	type dispRow struct {
		isHeader bool
		text     string
		itemIdx  int
	}

	var rows []dispRow
	janusRows := make([]int, 0)
	nativeRows := make([]int, 0)
	for i, it := range s.Filtered {
		if it.Source == "native" {
			nativeRows = append(nativeRows, i)
		} else {
			janusRows = append(janusRows, i)
		}
	}

	appendSection := func(title string, indices []int) {
		rows = append(rows, dispRow{isHeader: true, text: title})
		if len(indices) == 0 {
			rows = append(rows, dispRow{isHeader: true, text: "  " + s.Text.Get("panel-none")})
			return
		}
		for _, idx := range indices {
			rows = append(rows, dispRow{itemIdx: idx})
		}
	}

	appendSection(s.Text.Get("section-profiles"), janusRows)
	rows = append(rows, dispRow{isHeader: true, text: ""})
	appendSection(s.Text.Get("section-usual"), nativeRows)

	// Find display row matching s.Cursor to keep it visible
	cursorRow := 0
	for i, r := range rows {
		if !r.isHeader && r.itemIdx == s.Cursor {
			cursorRow = i
			break
		}
	}

	// Reserve: header(1) + search/blank(1) + boxTop(1) + colHeader(1) + boxBottom(1) + footer(1) = 6
	bodyCap := height - 6
	if bodyCap < 3 {
		bodyCap = 3
	}
	if cursorRow < s.ScrollOffset {
		s.ScrollOffset = cursorRow
	}
	if cursorRow >= s.ScrollOffset+bodyCap {
		s.ScrollOffset = cursorRow - bodyCap + 1
	}
	if s.ScrollOffset < 0 {
		s.ScrollOffset = 0
	}

	title := "Janus"
	if len(rows) > bodyCap {
		title = fmt.Sprintf("Janus (%d/%d)", s.Cursor+1, len(s.Filtered))
	}
	lines = append(lines, boxTop(title, innerW))
	lines = append(lines, boxRow(formatColumnHeader(s.Text, innerW), innerW))

	end := s.ScrollOffset + bodyCap
	if end > len(rows) {
		end = len(rows)
	}
	for i := s.ScrollOffset; i < end; i++ {
		r := rows[i]
		if r.isHeader {
			if r.text == "" {
				lines = append(lines, boxRow("", innerW))
			} else if strings.HasPrefix(r.text, "  ") {
				lines = append(lines, boxRow(ansiDim+r.text+ansiReset, innerW))
			} else {
				sec := " " + ansiDim + ansiBold + r.text + ansiReset
				lines = append(lines, boxRow(sec, innerW))
			}
			continue
		}
		it := s.Filtered[r.itemIdx]
		selected := r.itemIdx == s.Cursor
		lines = append(lines, boxRow(formatProfileRow(it, selected, s.Svc.Paths.RealHome, innerW), innerW))
	}
	for rendered := end - s.ScrollOffset; rendered < bodyCap; rendered++ {
		lines = append(lines, boxRow("", innerW))
	}

	lines = append(lines, boxBottom(innerW))
	hints := s.Text.Get("keys-panel")
	if s.SearchActive {
		hints = s.Text.Get("keys-search")
	}
	lines = append(lines, renderFooter(s, width, hints))
	return lines
}

func formatColumnHeader(t *text.Text, innerW int) string {
	provW, nameW, cmdW := columnWidths(innerW)
	line := fmt.Sprintf("     %s  %s  %s",
		PadRight(t.Get("col-tool"), provW),
		PadRight(t.Get("col-profile"), nameW),
		PadRight(t.Get("col-command"), cmdW),
	)
	if innerW > provW+nameW+cmdW+16 {
		line += "  " + t.Get("col-folder")
	}
	return ansiDim + line + ansiReset
}

func columnWidths(innerW int) (provW, nameW, cmdW int) {
	provW = 8
	nameW = 18
	cmdW = 18
	if innerW < 68 {
		nameW = 14
		cmdW = 14
	}
	return provW, nameW, cmdW
}

func formatProfileRow(it profile.ListItem, selected bool, realHome string, innerW int) string {
	provW, nameW, cmdW := columnWidths(innerW)

	dot := ansiBlue + "○" + ansiReset
	if it.Source == "janus" {
		if it.State == "ready" {
			dot = ansiGreen + "●" + ansiReset
		} else {
			dot = ansiRed + "✗" + ansiReset
		}
	}

	cursor := " "
	if selected {
		cursor = ansiAccent + "▸" + ansiReset
	}

	provText := PadRight(Truncate(it.Provider, provW), provW)
	nameText := PadRight(Truncate(it.Name, nameW), nameW)
	cmdText := PadRight(Truncate(it.Command, cmdW), cmdW)

	prefixPlainW := 4 + provW + 2 + nameW + 2 + cmdW + 2
	pathStr := ""
	if innerW > prefixPlainW+6 {
		avail := innerW - prefixPlainW - 1
		pathStr = TruncatePath(CompactHome(it.Home, realHome), avail)
	}

	if selected {
		// Keep a consistent soft highlight across the entire row.
		rowPlain := fmt.Sprintf(" ▸ %s %s  %s  %s  %s",
			plainDot(it), provText, nameText, cmdText, pathStr)
		return ansiSelect + ansiBold + PadRight(rowPlain, innerW) + ansiReset
	}

	return fmt.Sprintf(" %s %s %s%s%s  %s  %s%s%s  %s%s%s",
		cursor,
		dot,
		providerColor(it.Provider), provText, ansiReset,
		nameText,
		ansiDim, cmdText, ansiReset,
		ansiDim, pathStr, ansiReset,
	)
}

func plainDot(it profile.ListItem) string {
	if it.Source == "native" {
		return "○"
	}
	if it.State == "ready" {
		return "●"
	}
	return "✗"
}

func renderDetail(s *AppState, width, height int) []string {
	lines := make([]string, 0, height)
	lines = append(lines, renderHeader(s, width))
	lines = append(lines, "")

	it, ok := s.SelectedItem()
	if !ok {
		return renderDashboard(s, width, height)
	}

	innerW := width - 2
	if innerW < 24 {
		innerW = 24
	}

	fields := [][2]string{
		{s.Text.Get("detail-tool"), it.Provider},
		{s.Text.Get("detail-profile"), it.Name},
		{s.Text.Get("detail-label"), it.Label},
		{s.Text.Get("detail-command"), it.Command},
		{s.Text.Get("detail-state"), State(s.Text, it.State)},
		{s.Text.Get("detail-variable"), it.Env},
		{s.Text.Get("detail-folder"), it.Home},
		{s.Text.Get("detail-conversations"), it.ConversationRoot},
	}

	lines = append(lines, boxTop(s.Text.Get("title-detail"), innerW))
	lines = append(lines, boxRow("", innerW))
	for _, f := range fields {
		val := f[1]
		if val == "" {
			val = "—"
		}
		kPart := ansiDim + PadRight("  "+f[0], 16) + ansiReset
		vMax := innerW - 18
		vPart := TruncatePath(val, vMax)
		lines = append(lines, boxRow(kPart+"  "+vPart, innerW))
	}

	used := len(lines) + 2
	for used < height {
		lines = append(lines, boxRow("", innerW))
		used++
	}
	lines = append(lines, boxBottom(innerW))
	lines = append(lines, renderFooter(s, width, s.Text.Get("keys-detail")))
	return lines
}

func renderAdd(s *AppState, width, height int) []string {
	lines := make([]string, 0, height)
	lines = append(lines, renderHeader(s, width))
	lines = append(lines, "")

	innerW := width - 2
	if innerW < 24 {
		innerW = 24
	}
	lines = append(lines, boxTop(s.Text.Get("title-add"), innerW))
	lines = append(lines, boxRow("", innerW))

	stepBar := "  " + ansiAccent + ansiBold + s.Text.Get("add-step", "step", strconv.Itoa(s.Add.Step+1)) + ansiReset
	lines = append(lines, boxRow(stepBar, innerW))
	lines = append(lines, boxRow("", innerW))

	switch s.Add.Step {
	case 0:
		lines = append(lines, boxRow("  "+s.Text.Get("choose-tool"), innerW))
		lines = append(lines, boxRow("", innerW))
		for i, p := range s.Add.Providers {
			status, color := s.Text.Get("installed-yes"), ansiGreen
			if !p.Installed {
				status, color = s.Text.Get("not-installed"), ansiRed
			}
			if i == s.Add.ProviderIdx {
				row := fmt.Sprintf("  ▸ %-12s  (%s)", p.ID, status)
				lines = append(lines, boxRow(ansiSelect+ansiBold+PadRight(row, innerW)+ansiReset, innerW))
			} else {
				row := fmt.Sprintf("    %s%-12s%s  (%s%s%s)", providerColor(p.ID), p.ID, ansiReset, color, status, ansiReset)
				lines = append(lines, boxRow(row, innerW))
			}
		}
	case 1:
		prov := s.Add.Providers[s.Add.ProviderIdx].ID
		lines = append(lines, boxRow("  "+s.Text.Get("detail-tool")+": "+ansiBold+prov+ansiReset, innerW))
		lines = append(lines, boxRow("", innerW))
		lines = append(lines, boxRow("  "+s.Text.Get("ask-profile"), innerW))
		lines = append(lines, boxRow("", innerW))
		inputBox := fmt.Sprintf("  %s❯%s %s%s_%s", ansiAccent+ansiBold, ansiReset, s.Add.ProfileName, ansiAccent, ansiReset)
		lines = append(lines, boxRow(inputBox, innerW))
	case 2:
		prov := s.Add.Providers[s.Add.ProviderIdx].ID
		lines = append(lines, boxRow("  "+s.Text.Get("detail-tool")+": "+ansiBold+prov+ansiReset+"   "+s.Text.Get("detail-profile")+": "+ansiBold+s.Add.ProfileName+ansiReset, innerW))
		lines = append(lines, boxRow("", innerW))
		lines = append(lines, boxRow("  "+s.Text.Get("add-command"), innerW))
		lines = append(lines, boxRow("", innerW))
		inputBox := fmt.Sprintf("  %s❯%s %s%s_%s", ansiAccent+ansiBold, ansiReset, s.Add.CommandName, ansiAccent, ansiReset)
		lines = append(lines, boxRow(inputBox, innerW))
	}

	if s.Add.ConfirmInstall {
		id := s.Add.Providers[s.Add.ProviderIdx].ID
		lines = append(lines, boxRow("  "+provider.InstallURL(id), innerW), boxRow("  "+s.Text.Get("add-install"), innerW))
	}
	if s.Add.ErrorMsg != "" {
		lines = append(lines, boxRow("", innerW))
		lines = append(lines, errorRows(s.Add.ErrorMsg, innerW)...)
	}

	used := len(lines) + 2
	for used < height {
		lines = append(lines, boxRow("", innerW))
		used++
	}
	lines = append(lines, boxBottom(innerW))
	hints := s.Text.Get("keys-add")
	if s.Add.Step == 2 {
		hints = s.Text.Get("keys-add-last")
	}
	lines = append(lines, renderFooter(s, width, hints))
	return lines
}

func renderRemove(s *AppState, width, height int) []string {
	lines := make([]string, 0, height)
	lines = append(lines, renderHeader(s, width))
	lines = append(lines, "")

	innerW := width - 2
	if innerW < 24 {
		innerW = 24
	}
	rm := s.Remove
	lines = append(lines, boxTop(s.Text.Get("title-remove"), innerW))
	lines = append(lines, boxRow("", innerW))
	lines = append(lines, boxRow("  "+ansiBold+s.Text.Get("remove-ask", "profile", rm.Item.Name, "command", rm.Item.Command)+ansiReset, innerW))
	lines = append(lines, boxRow("  "+s.Text.Get("detail-folder")+": "+ansiDim+TruncatePath(rm.Item.Home, innerW-12)+ansiReset, innerW))
	lines = append(lines, boxRow("", innerW))

	optKeep := "  (●) " + s.Text.Get("remove-keep")
	optPurge := "  ( ) " + s.Text.Get("remove-purge")
	if rm.Purge {
		optKeep = "  ( ) " + s.Text.Get("remove-keep")
		optPurge = "  " + ansiRed + "(●) " + s.Text.Get("remove-purge") + ansiReset
	}
	lines = append(lines, boxRow(optKeep, innerW))
	if rm.CanPurge {
		lines = append(lines, boxRow(optPurge, innerW))
	} else {
		for _, line := range wrap(s.Text.Get("remove-no-purge"), innerW-8) {
			lines = append(lines, boxRow("      "+ansiDim+line+ansiReset, innerW))
		}
	}
	lines = append(lines, boxRow("", innerW))

	cancelBtn := " [ " + s.Text.Get("button-cancel") + " ] "
	confirmBtn := " [ " + s.Text.Get("button-remove") + " ] "
	if !rm.FocusYes {
		cancelBtn = ansiSelect + ansiBold + cancelBtn + ansiReset
	} else {
		confirmBtn = ansiRed + ansiBold + confirmBtn + ansiReset
	}
	lines = append(lines, boxRow("  "+cancelBtn+"   "+confirmBtn, innerW))

	if rm.ErrorMsg != "" {
		lines = append(lines, boxRow("", innerW))
		lines = append(lines, errorRows(rm.ErrorMsg, innerW)...)
	}

	used := len(lines) + 2
	for used < height {
		lines = append(lines, boxRow("", innerW))
		used++
	}
	lines = append(lines, boxBottom(innerW))
	lines = append(lines, renderFooter(s, width, s.Text.Get("keys-remove")))
	return lines
}

func renderDoctor(s *AppState, width, height int) []string {
	lines := make([]string, 0, height)
	lines = append(lines, renderHeader(s, width))
	lines = append(lines, "")

	innerW := width - 2
	if innerW < 24 {
		innerW = 24
	}
	lines = append(lines, boxTop(s.Text.Get("title-doctor"), innerW))

	var body []string
	for _, warning := range s.DoctorReport.Warnings {
		for _, line := range wrap(s.Text.Error(warning), innerW-4) {
			body = append(body, "  "+ansiRed+line+ansiReset)
		}
	}
	body = append(body, " "+ansiDim+ansiBold+s.Text.Get("doctor-tools")+ansiReset)
	for _, p := range s.DoctorReport.Providers {
		if p.Binary == "" {
			body = append(body, fmt.Sprintf("  %s✗%s %-10s  %s%s%s", ansiRed, ansiReset, p.ID, ansiDim, s.Text.Get("not-installed"), ansiReset))
		} else {
			body = append(body, fmt.Sprintf("  %s●%s %-10s  %s", ansiGreen, ansiReset, p.ID, TruncatePath(p.Binary, innerW-18)))
		}
		for _, name := range p.LoginVars {
			for _, line := range wrap(s.Text.Get("login-variable", "variable", name, "tool", p.ID), innerW-6) {
				body = append(body, "    "+ansiAmber+line+ansiReset)
			}
		}
	}
	body = append(body, "")
	body = append(body, " "+ansiDim+ansiBold+s.Text.Get("doctor-profiles")+ansiReset)
	if len(s.DoctorReport.Profiles) == 0 {
		body = append(body, "  "+ansiDim+s.Text.Get("no-profiles")+ansiReset)
	}
	for _, prof := range s.DoctorReport.Profiles {
		if len(prof.Issues) == 0 {
			body = append(body, fmt.Sprintf("  %s●%s %-18s  %s%s%s", ansiGreen, ansiReset, prof.Name, ansiGreen, Issues(s.Text, prof), ansiReset))
		} else {
			body = append(body, fmt.Sprintf("  %s✗%s %s", ansiRed, ansiReset, prof.Name))
			for _, line := range wrap(Issues(s.Text, prof), innerW-6) {
				body = append(body, "    "+ansiRed+line+ansiReset)
			}
		}
	}

	bodyCap := height - 5
	if bodyCap < 3 {
		bodyCap = 3
	}
	scroll := s.DoctorScroll
	if scroll > len(body)-bodyCap {
		scroll = len(body) - bodyCap
	}
	if scroll < 0 {
		scroll = 0
	}
	s.DoctorScroll = scroll
	end := scroll + bodyCap
	if end > len(body) {
		end = len(body)
	}
	for i := scroll; i < end; i++ {
		lines = append(lines, boxRow(body[i], innerW))
	}
	for r := end - scroll; r < bodyCap; r++ {
		lines = append(lines, boxRow("", innerW))
	}

	lines = append(lines, boxBottom(innerW))
	lines = append(lines, renderFooter(s, width, s.Text.Get("keys-read")))
	return lines
}

func renderPaths(s *AppState, width, height int) []string {
	lines := make([]string, 0, height)
	lines = append(lines, renderHeader(s, width))
	lines = append(lines, "")

	innerW := width - 2
	if innerW < 24 {
		innerW = 24
	}
	lines = append(lines, boxTop(s.Text.Get("title-paths"), innerW))

	var body []string
	if len(s.PathsList) == 0 {
		body = append(body, "  "+ansiDim+s.Text.Get("no-profiles")+ansiReset)
	}
	for _, p := range s.PathsList {
		body = append(body, fmt.Sprintf("  %s%s%s (%s)", ansiBold, p.Name, ansiReset, p.Provider))
		body = append(body, pathRow(s.Text.Get("detail-folder"), p.Home, innerW))
		body = append(body, pathRow(s.Text.Get("detail-conversations"), p.ConversationRoot, innerW))
		body = append(body, "")
	}

	bodyCap := height - 5
	if bodyCap < 3 {
		bodyCap = 3
	}
	scroll := s.PathsScroll
	if scroll > len(body)-bodyCap {
		scroll = len(body) - bodyCap
	}
	if scroll < 0 {
		scroll = 0
	}
	s.PathsScroll = scroll
	end := scroll + bodyCap
	if end > len(body) {
		end = len(body)
	}
	for i := scroll; i < end; i++ {
		lines = append(lines, boxRow(body[i], innerW))
	}
	for r := end - scroll; r < bodyCap; r++ {
		lines = append(lines, boxRow("", innerW))
	}

	lines = append(lines, boxBottom(innerW))
	lines = append(lines, renderFooter(s, width, s.Text.Get("keys-read")))
	return lines
}
