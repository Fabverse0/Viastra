package goalimport

// The format is described for the person writing it in docs/goals-2027.md.

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

const formatName = "viastra-goals/v1"

const (
	areaLevel      = 2
	goalLevel      = 3
	milestoneLevel = 4
)

const (
	areaKeyword      = "Area:"
	goalKeyword      = "Goal:"
	milestoneKeyword = "Milestone:"
	// The section under this heading explains the format and is never imported.
	instructionsHeading = "Cara mengisi"
)

const (
	maxTargetRunes = 30
	maxUnitRunes   = 50
	// Goals and milestones together. It bounds how long an import holds the lock.
	maxEntries = 500
)

// attributeNames are the attributes of goals and milestones together.
var attributeNames = []string{"progress", "target", "unit", "due", "celebrate"}

var targetPattern = regexp.MustCompile(`^[0-9]+([.,][0-9]+)*$`)

// An Issue is a problem or a warning. Its code is translated by the frontend.
type Issue struct {
	Line int    `json:"line"`
	Code string `json:"code"`
}

// Codes of the problems that stop an import.
const (
	codeMissingFrontmatter    = "missing_frontmatter"
	codeInvalidFrontmatter    = "invalid_frontmatter"
	codeInvalidFormat         = "invalid_format"
	codeInvalidPeriod         = "invalid_period"
	codeUnclosedCodeBlock     = "unclosed_code_block"
	codeUnclosedComment       = "unclosed_comment"
	codeTooManyEntries        = "too_many_entries"
	codeUnknownHeading        = "unknown_heading"
	codeInvalidAreaName       = "invalid_area_name"
	codeAreaArchived          = "area_archived"
	codeGoalOutsideArea       = "goal_outside_area"
	codeInvalidGoalTitle      = "invalid_goal_title"
	codeDuplicateGoal         = "duplicate_goal"
	codeInvalidDescription    = "invalid_description"
	codeMilestoneOutsideGoal  = "milestone_outside_goal"
	codeInvalidMilestoneTitle = "invalid_milestone_title"
	codeUnknownAttribute      = "unknown_attribute"
	codeDuplicateAttribute    = "duplicate_attribute"
	codeInvalidProgress       = "invalid_progress"
	codeMissingTarget         = "missing_target"
	codeInvalidTarget         = "invalid_target"
	codeInvalidUnit           = "invalid_unit"
	codeTargetNotAllowed      = "target_not_allowed"
	codeInvalidDueDate        = "invalid_due_date"
	codeInvalidCelebrate      = "invalid_celebrate"
)

// Codes of the warnings about text that is imported differently or not at all.
const (
	codeTargetAsManual         = "target_imported_as_manual"
	codeAreaTextIgnored        = "area_text_ignored"
	codeMilestoneTextIgnored   = "milestone_text_ignored"
	codeCodeBlockSkipped       = "code_block_skipped"
	codeAttributeInDescription = "attribute_in_description"
)

type document struct {
	// year is the period. It is zero when the frontmatter has none, which is
	// also a problem, so such a document is never written.
	year     int
	areas    []*docArea
	problems []Issue
	warnings []Issue
}

type docArea struct {
	name  string
	line  int
	goals []docGoal
	// titles holds the lower case goal titles, to find a goal written twice.
	titles map[string]bool
}

type docGoal struct {
	title        string
	progressType string
	description  string
	milestones   []docMilestone
}

type docMilestone struct {
	title     string
	dueDate   *string
	celebrate bool
}

// A textLine is one line under a heading. code marks where a code block was.
type textLine struct {
	number int
	text   string
	code   bool
}

// A block is a heading and the lines up to the next one. Level 0 is a heading
// that names an area, goal or milestone at the wrong level.
type block struct {
	level int
	title string
	line  int
	body  []textLine
}

type parser struct {
	doc    document
	byName map[string]*docArea
	// area and goal are where the next goal and milestone belong. A refused
	// heading still sets them, so its content does not report further problems.
	area *docArea
	goal *docGoal
	// entries counts the goals and milestones so far.
	entries int
}

// parse reads a whole document and reports everything that is wrong with it.
func parse(markdown string) document {
	text := strings.TrimPrefix(markdown, "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n")

	p := &parser{byName: map[string]*docArea{}}
	start := p.frontmatter(lines)
	p.blocks(p.split(lines, start))
	p.flushGoal()

	// An area without goals is left out, so an unfilled template imports nothing.
	p.doc.areas = slices.DeleteFunc(p.doc.areas, func(a *docArea) bool { return len(a.goals) == 0 })
	sortByLine(p.doc.problems)
	sortByLine(p.doc.warnings)
	return p.doc
}

func sortByLine(issues []Issue) {
	slices.SortStableFunc(issues, func(a, b Issue) int { return cmp.Compare(a.Line, b.Line) })
}

func (p *parser) problem(line int, code string) {
	p.doc.problems = append(p.doc.problems, Issue{Line: line, Code: code})
}

func (p *parser) warn(line int, code string) {
	p.doc.warnings = append(p.doc.warnings, Issue{Line: line, Code: code})
}

// frontmatter reads the settings between the two "---" lines and returns the
// index of the first line after them.
func (p *parser) frontmatter(lines []string) int {
	isFence := func(line string) bool { return trimEnd(line) == "---" }
	end := -1
	if isFence(lines[0]) {
		if i := slices.IndexFunc(lines[1:], isFence); i >= 0 {
			end = i + 1
		}
	}
	if end < 0 {
		p.problem(1, codeMissingFrontmatter)
		return 0
	}

	seen := map[string]bool{}
	for i := 1; i < end; i++ {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		key, value, found := strings.Cut(lines[i], ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !found || seen[key] || (key != "format" && key != "period") {
			p.problem(i+1, codeInvalidFrontmatter)
			continue
		}
		seen[key] = true
		if key == "format" {
			if value != formatName {
				p.problem(i+1, codeInvalidFormat)
			}
			continue
		}
		year, err := strconv.ParseUint(value, 10, 16)
		if len(value) != 4 || err != nil || year == 0 {
			p.problem(i+1, codeInvalidPeriod)
			continue
		}
		p.doc.year = int(year)
	}
	if !seen["format"] {
		p.problem(1, codeInvalidFormat)
	}
	if !seen["period"] {
		p.problem(1, codeInvalidPeriod)
	}
	return end + 1
}

// split cuts the lines from start into blocks and drops the code blocks and
// comments. Text before the first heading is introduction and is not kept.
func (p *parser) split(lines []string, start int) []block {
	var blocks []block
	add := func(line textLine) {
		if len(blocks) > 0 {
			last := &blocks[len(blocks)-1]
			last.body = append(last.body, line)
		}
	}
	fence, fenceLine := "", 0
	commentLine := 0
	for i := start; i < len(lines); i++ {
		line, number := lines[i], i+1
		if fence != "" {
			if closesFence(line, fence) {
				fence = ""
			}
			continue
		}
		// As in Markdown, a comment that starts a line hides whole lines.
		if text, ok := unindent(line); commentLine == 0 && ok && strings.HasPrefix(text, "<!--") {
			commentLine = number
		}
		if commentLine > 0 {
			if strings.Contains(line, "-->") {
				commentLine = 0
			}
			continue
		}
		if fence = opensFence(line); fence != "" {
			fenceLine = number
			add(textLine{number: number, code: true})
			continue
		}
		if level, title, ok := heading(line); ok {
			blocks = append(blocks, block{level: level, title: title, line: number})
			continue
		}
		add(textLine{number: number, text: line})
	}
	if fence != "" {
		// Everything after it would otherwise be dropped without a word.
		p.problem(fenceLine, codeUnclosedCodeBlock)
	}
	if commentLine > 0 {
		p.problem(commentLine, codeUnclosedComment)
	}
	return blocks
}

func (p *parser) blocks(blocks []block) {
	skipping := false
	for _, b := range blocks {
		if skipping && b.level != areaLevel {
			continue
		}
		skipping = false
		switch b.level {
		case areaLevel:
			p.flushGoal()
			if b.title == instructionsHeading {
				skipping, p.area = true, nil
				continue
			}
			p.areaBlock(b)
		case goalLevel:
			p.flushGoal()
			p.countEntry(b.line)
			p.goalBlock(b)
		case milestoneLevel:
			p.countEntry(b.line)
			p.milestoneBlock(b)
		default:
			p.problem(b.line, codeUnknownHeading)
		}
	}
}

// countEntry reports the first goal or milestone over the limit.
func (p *parser) countEntry(line int) {
	p.entries++
	if p.entries == maxEntries+1 {
		p.problem(line, codeTooManyEntries)
	}
}

func (p *parser) areaBlock(b block) {
	p.area = &docArea{titles: map[string]bool{}}
	raw, ok := strings.CutPrefix(b.title, areaKeyword)
	if !ok {
		p.problem(b.line, codeUnknownHeading)
		return
	}
	attrs, rest := splitAttributes(b.body)
	p.checkAttributes(attrs)
	p.reportText(rest, codeAreaTextIgnored)

	name, ok := areas.CleanName(raw)
	if !ok {
		p.problem(b.line, codeInvalidAreaName)
		return
	}
	// The same area may be named twice. Its goals are then listed together.
	key := strings.ToLower(name)
	if known := p.byName[key]; known != nil {
		p.area = known
		return
	}
	p.area.name, p.area.line = name, b.line
	p.byName[key] = p.area
	p.doc.areas = append(p.doc.areas, p.area)
}

func (p *parser) goalBlock(b block) {
	p.goal = &docGoal{progressType: "auto"}
	raw, ok := strings.CutPrefix(b.title, goalKeyword)
	if !ok {
		p.problem(b.line, codeUnknownHeading)
		return
	}
	title, titleOK := goals.CleanTitle(raw)
	if !titleOK {
		p.problem(b.line, codeInvalidGoalTitle)
	}
	switch {
	case p.area == nil:
		p.problem(b.line, codeGoalOutsideArea)
	case titleOK && p.area.titles[strings.ToLower(title)]:
		p.problem(b.line, codeDuplicateGoal)
	case titleOK:
		p.area.titles[strings.ToLower(title)] = true
		p.goal.title = title
	}

	lines, rest := splitAttributes(b.body)
	attrs := p.checkAttributes(lines, "progress", "target", "unit")
	p.reportLookalike(rest, "progress", "target", "unit")

	targetLine := p.progress(attrs)
	var description []string
	for _, line := range rest {
		if line.code {
			p.warn(line.number, codeCodeBlockSkipped)
			continue
		}
		description = append(description, line.text)
	}
	p.goal.description = strings.Join(trimBlank(description), "\n")
	if targetLine != "" {
		p.goal.description = strings.TrimPrefix(p.goal.description+"\n\n"+targetLine, "\n\n")
	}
	if !goals.ValidDescription(p.goal.description) {
		p.problem(b.line, codeInvalidDescription)
	}
}

// progress sets the goal's progress type. Automatic target progress does not
// exist yet, so such a goal becomes manual and keeps its target as the returned
// last line of the description.
func (p *parser) progress(attrs map[string]attribute) string {
	progress, set := attrs["progress"]
	if set {
		switch progress.value {
		case "auto", "manual":
			p.goal.progressType = progress.value
		case "target":
		default:
			p.problem(progress.line, codeInvalidProgress)
			return ""
		}
	}
	target, hasTarget := attrs["target"]
	unit, hasUnit := attrs["unit"]
	if progress.value != "target" {
		for _, extra := range []attribute{target, unit} {
			if extra.line > 0 {
				p.problem(extra.line, codeTargetNotAllowed)
			}
		}
		return ""
	}

	p.goal.progressType = "manual"
	p.warn(progress.line, codeTargetAsManual)
	if !hasTarget {
		p.problem(progress.line, codeMissingTarget)
		return ""
	}
	if len(target.value) > maxTargetRunes || !targetPattern.MatchString(target.value) {
		p.problem(target.line, codeInvalidTarget)
	}
	text := "Target: " + target.value
	if hasUnit {
		name, ok := request.SingleLine(unit.value, maxUnitRunes)
		if !ok {
			p.problem(unit.line, codeInvalidUnit)
		}
		text += " " + name
	}
	return text
}

// flushGoal adds the finished goal, with its milestones, to its area.
func (p *parser) flushGoal() {
	// A refused goal has no title and is not listed.
	if p.goal != nil && p.goal.title != "" {
		p.area.goals = append(p.area.goals, *p.goal)
	}
	p.goal = nil
}

func (p *parser) milestoneBlock(b block) {
	raw, ok := strings.CutPrefix(b.title, milestoneKeyword)
	if !ok {
		p.problem(b.line, codeUnknownHeading)
		return
	}
	title, ok := goals.CleanTitle(raw)
	if !ok {
		p.problem(b.line, codeInvalidMilestoneTitle)
	}
	if p.goal == nil {
		p.problem(b.line, codeMilestoneOutsideGoal)
	}

	lines, rest := splitAttributes(b.body)
	attrs := p.checkAttributes(lines, "due", "celebrate")
	p.reportLookalike(rest, "due", "celebrate")
	p.reportText(rest, codeMilestoneTextIgnored)

	milestone := docMilestone{title: title}
	if due, set := attrs["due"]; set {
		if goals.ValidDate(due.value) {
			milestone.dueDate = &due.value
		} else {
			p.problem(due.line, codeInvalidDueDate)
		}
	}
	if celebrate, set := attrs["celebrate"]; set {
		switch celebrate.value {
		case "true", "false":
			milestone.celebrate = celebrate.value == "true"
		default:
			p.problem(celebrate.line, codeInvalidCelebrate)
		}
	}
	if p.goal != nil {
		p.goal.milestones = append(p.goal.milestones, milestone)
	}
}

// reportText warns once about text that has nowhere to be stored, and about
// every code block.
func (p *parser) reportText(rest []textLine, code string) {
	reported := false
	for _, line := range rest {
		switch {
		case line.code:
			p.warn(line.number, codeCodeBlockSkipped)
		case !reported && strings.TrimSpace(line.text) != "":
			p.warn(line.number, code)
			reported = true
		}
	}
}

// reportLookalike warns when the text starts like an attribute that is not read
// as one, such as after a blank line or without its "-".
func (p *parser) reportLookalike(rest []textLine, allowed ...string) {
	for _, line := range rest {
		if !line.code && strings.TrimSpace(line.text) == "" {
			continue
		}
		name, _, found := strings.Cut(strings.TrimLeft(line.text, " \t-*+"), ":")
		if found && slices.Contains(allowed, strings.ToLower(strings.TrimSpace(name))) {
			p.warn(line.number, codeAttributeInDescription)
		}
		return
	}
}

type attribute struct {
	name  string
	value string
	line  int
}

// splitAttributes separates the "- name: value" lines directly under a heading
// from the text after them.
func splitAttributes(body []textLine) ([]attribute, []textLine) {
	var attrs []attribute
	for i, line := range body {
		attr, ok := readAttribute(line)
		if !ok {
			return attrs, body[i:]
		}
		attrs = append(attrs, attr)
	}
	return attrs, nil
}

func readAttribute(line textLine) (attribute, bool) {
	text, ok := unindent(line.text)
	// All three list markers count, so a "*" never turns an attribute into text.
	if !ok || len(text) < 2 || !strings.ContainsRune("-*+", rune(text[0])) || !isSpace(text[1]) {
		return attribute{}, false
	}
	name, value, found := strings.Cut(text[2:], ":")
	name = strings.TrimSpace(name)
	// A link or a time of day has no space after its colon. Only a known
	// attribute may leave that space out.
	spaced := value == "" || isSpace(value[0])
	if !found || name == "" || (!spaced && !slices.Contains(attributeNames, name)) {
		return attribute{}, false
	}
	return attribute{name: name, value: strings.TrimSpace(value), line: line.number}, true
}

func (p *parser) checkAttributes(attrs []attribute, allowed ...string) map[string]attribute {
	known := make(map[string]attribute, len(allowed))
	for _, attr := range attrs {
		switch _, seen := known[attr.name]; {
		case !slices.Contains(allowed, attr.name):
			p.problem(attr.line, codeUnknownAttribute)
		case seen:
			p.problem(attr.line, codeDuplicateAttribute)
		default:
			known[attr.name] = attr
		}
	}
	return known
}

// heading reads a Markdown heading that matters here: an area, goal or
// milestone level, or any line that names one of them.
func heading(line string) (int, string, bool) {
	text, ok := unindent(line)
	if !ok {
		return 0, "", false
	}
	rest := strings.TrimLeft(text, "#")
	level := len(text) - len(rest)
	if level == 0 {
		return 0, "", false
	}
	spaced := rest == "" || isSpace(rest[0])
	title := trimClosingHashes(strings.TrimSpace(rest))
	if spaced && level >= areaLevel && level <= milestoneLevel {
		return level, title, true
	}
	for _, keyword := range []string{areaKeyword, goalKeyword, milestoneKeyword} {
		if strings.HasPrefix(title, keyword) {
			return 0, title, true
		}
	}
	return 0, "", false
}

// trimClosingHashes removes the optional "##" at the end of a heading. It must
// follow a space, so "Learn C#" keeps its last character.
func trimClosingHashes(title string) string {
	text := strings.TrimRight(title, "#")
	if text != "" && !isSpace(text[len(text)-1]) {
		return title
	}
	return trimEnd(text)
}

// opensFence returns the run of backticks or tildes that starts a code block,
// or an empty string.
func opensFence(line string) string {
	text, ok := unindent(line)
	if !ok || text == "" || (text[0] != '`' && text[0] != '~') {
		return ""
	}
	rest := strings.TrimLeft(text, text[:1])
	fence := text[:len(text)-len(rest)]
	if len(fence) < 3 || (fence[0] == '`' && strings.Contains(rest, "`")) {
		return ""
	}
	return fence
}

func closesFence(line, fence string) bool {
	text, ok := unindent(line)
	text = trimEnd(text)
	return ok && len(text) >= len(fence) && strings.Trim(text, fence[:1]) == ""
}

// unindent removes up to three leading spaces. Four or more make a line code in
// Markdown, which it reports as false.
func unindent(line string) (string, bool) {
	text := strings.TrimLeft(line, " ")
	return text, len(line)-len(text) <= 3
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' }

func trimEnd(line string) string { return strings.TrimRight(line, " \t") }

// trimBlank removes the empty lines around a description.
func trimBlank(lines []string) []string {
	blank := func(line string) bool { return strings.TrimSpace(line) == "" }
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}
