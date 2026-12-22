package goalimport

import (
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Fabverse0/viastra/backend/internal/goals"
)

const templatePath = "../../../docs/goals-2027.md"

const header = "---\nformat: viastra-goals/v1\nperiod: 2027\n---\n"

// bodyLine is the line number of the first line after header.
const bodyLine = 5

func codes(issues []Issue, offset int) []string {
	out := make([]string, 0, len(issues))
	for _, issue := range issues {
		out = append(out, issue.Code+"@"+strconv.Itoa(issue.Line-offset))
	}
	return out
}

func TestParseReportsProblems(t *testing.T) {
	// Lines are counted from the first line after the frontmatter.
	const goal = "## Area: A\n### Goal: G\n"
	tests := []struct {
		name, body string
		want       []string
	}{
		{"goal outside an area", "### Goal: G\n", []string{"goal_outside_area@1"}},
		{"goal after the instructions section", "## Cara mengisi\n## Area: A\n## Cara mengisi\n### Contoh\n## Notes\n### Goal: G\n",
			[]string{"unknown_heading@5"}},
		{"milestone outside a goal", "## Area: A\n#### Milestone: M\n", []string{"milestone_outside_goal@2"}},
		{"milestone after the next area", goal + "## Area: B\n#### Milestone: M\n", []string{"milestone_outside_goal@4"}},
		{"unknown level two", "## Notes\n### Goal: G\n#### Milestone: M\n", []string{"unknown_heading@1"}},
		{"unknown level three", "## Area: A\n### Gaol: G\n#### Milestone: M\n", []string{"unknown_heading@2"}},
		{"unknown level four", goal + "#### Step one\n- due: nonsense\n", []string{"unknown_heading@3"}},
		{"keyword at another level", "# Area: A\n" + goal + "##### Milestone: M\n",
			[]string{"unknown_heading@1", "unknown_heading@4"}},
		{"heading without a space", "##Area: A\n", []string{"unknown_heading@1"}},
		{"empty area name", "## Area:\n### Goal: G\n", []string{"invalid_area_name@1"}},
		{"long area name", "## Area: " + strings.Repeat("a", 51) + "\n", []string{"invalid_area_name@1"}},
		{"empty goal title", "## Area: A\n### Goal:  \n#### Milestone: M\n", []string{"invalid_goal_title@2"}},
		{"long goal title", "## Area: A\n### Goal: " + strings.Repeat("g", 201) + "\n", []string{"invalid_goal_title@2"}},
		{"tab in a title", "## Area: A\n### Goal: a\tb\n", []string{"invalid_goal_title@2"}},
		{"empty milestone title", goal + "#### Milestone:\n", []string{"invalid_milestone_title@3"}},
		{"same goal twice", "## Area: A\n### Goal: Run\n## Area:  a \n### Goal: RUN\n", []string{"duplicate_goal@4"}},
		{"long description", goal + strings.Repeat("x", 10001) + "\n", []string{"invalid_description@2"}},
		{"NUL in description", goal + "a\x00b\n", []string{"invalid_description@2"}},
		{"unknown goal attribute", goal + "- prio: 1\n- due: 2027-01-01\n", []string{"unknown_attribute@3", "unknown_attribute@4"}},
		{"unknown area attribute", "## Area: A\n- progress: auto\n### Goal: G\n", []string{"unknown_attribute@2"}},
		{"unknown milestone attribute", goal + "#### Milestone: M\n* Due : 2027-01-01\n", []string{"unknown_attribute@4"}},
		{"duplicate attribute", goal + "- progress: auto\n- progress: manual\n", []string{"duplicate_attribute@4"}},
		{"invalid progress", goal + "- progress: maybe\n- target: 5\n", []string{"invalid_progress@3"}},
		{"target without value", goal + "- progress: target\n- unit: km\n", []string{"missing_target@3"}},
		{"target not a number", goal + "- progress: target\n- target: a lot\n", []string{"invalid_target@4"}},
		{"empty target", goal + "- progress: target\n- target:\n", []string{"invalid_target@4"}},
		{"ambiguous dot", goal + "- progress: target\n- target: 1.000\n", []string{"invalid_target@4"}},
		{"ambiguous comma", goal + "- progress: target\n- target: 1,000\n", []string{"invalid_target@4"}},
		{"mixed separators", goal + "- progress: target\n- target: 1,2.3\n", []string{"invalid_target@4"}},
		{"zero target", goal + "- progress: target\n- target: 0\n", []string{"invalid_target@4"}},
		{"exponent target", goal + "- progress: target\n- target: 1e2\n", []string{"invalid_target@4"}},
		{"empty unit", goal + "- progress: target\n- target: 5\n- unit:\n", []string{"invalid_unit@5"}},
		{"target on auto", goal + "- target: 5\n- unit: km\n", []string{"target_not_allowed@3", "target_not_allowed@4"}},
		{"invalid dates", goal + "#### Milestone: M\n- due: 2027-02-30\n#### Milestone: N\n- due: 31-01-2027\n#### Milestone: O\n- due:\n",
			[]string{"invalid_due_date@4", "invalid_due_date@6", "invalid_due_date@8"}},
		{"invalid celebrate", goal + "#### Milestone: M\n- celebrate: yes\n", []string{"invalid_celebrate@4"}},
		{"unclosed code block", goal + "```\n### Goal: H\n", []string{"unclosed_code_block@3"}},
		{"fence closed by the other style", goal + "~~~\n```\n", []string{"unclosed_code_block@3"}},
		{"unclosed comment", goal + "<!-- note\n### Goal: H\n", []string{"unclosed_comment@3"}},
		{"too many entries", goal + strings.Repeat("#### Milestone: M\n", maxEntries+5),
			[]string{"too_many_entries@" + strconv.Itoa(maxEntries+2)}},
		{"every problem is listed", "### Goal: G\n## Area: A\n### Goal: H\n- progress: x\n#### Milestone:\n",
			[]string{"goal_outside_area@1", "invalid_progress@4", "invalid_milestone_title@5"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := codes(parse(header+tt.body).problems, bodyLine-1)
			if !slices.Equal(got, tt.want) {
				t.Errorf("problems = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseFrontmatter(t *testing.T) {
	tests := []struct {
		name, text string
		want       []string
	}{
		{"empty document", "", []string{"missing_frontmatter@1"}},
		{"no frontmatter", "## Area: A\n", []string{"missing_frontmatter@1"}},
		{"not closed", "---\nformat: viastra-goals/v1\n", []string{"missing_frontmatter@1"}},
		{"no settings", "---\n---\n", []string{"invalid_format@1", "invalid_period@1"}},
		{"other version", "---\nformat: viastra-goals/v2\nperiod: 2027\n---\n", []string{"invalid_format@2"}},
		{"short period", "---\nformat: viastra-goals/v1\nperiod: 27\n---\n", []string{"invalid_period@3"}},
		{"period not a number", "---\nformat: viastra-goals/v1\nperiod: 20x7\n---\n", []string{"invalid_period@3"}},
		{"signed period", "---\nformat: viastra-goals/v1\nperiod: +027\n---\n", []string{"invalid_period@3"}},
		{"year zero", "---\nformat: viastra-goals/v1\nperiod: 0000\n---\n", []string{"invalid_period@3"}},
		{"unknown key", "---\nformat: viastra-goals/v1\nperiod: 2027\nowner: me\n---\n", []string{"invalid_frontmatter@4"}},
		{"repeated key", "---\nformat: viastra-goals/v1\nperiod: 2027\nperiod: 2028\n---\n", []string{"invalid_frontmatter@4"}},
		{"valid with blank line", "---\n\nformat: viastra-goals/v1\nperiod: 2027\n---\n", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := codes(parse(tt.text).problems, 0); !slices.Equal(got, tt.want) {
				t.Errorf("problems = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseDocument(t *testing.T) {
	body := strings.Join([]string{
		"# Goal 2027",
		"Introduction that is not imported.",
		"## Cara mengisi",
		"### Contoh",
		"~~~~markdown",
		"## Area: Example",
		"~~~",
		"~~~~",
		"## Area:  Health  ",
		"### Goal:  Run far  ",
		"- progress: target",
		"- target: 500",
		"- unit: km",
		"",
		"Why it matters.  ",
		"",
		"- a list that belongs to the description",
		"- note: not an attribute either",
		"##### Detail",
		"```go",
		"## Area: not read",
		"```",
		"See: https://example.com",
		"",
		"#### Milestone: First 5k",
		"- due: 2027-03-31",
		"- celebrate: true",
		"",
		"#### Milestone: Second",
		"Text a milestone cannot hold.",
		"And a second line.",
		"```",
		"code",
		"```",
		"## Area: Empty",
		"Words under an area.",
		"## Area: HEALTH",
		"### Goal: Sleep",
		"",
		"- progress: manual",
		"- https://example.com",
		"",
	}, "\n")

	doc := parse(header + body)
	if len(doc.problems) != 0 {
		t.Fatalf("problems = %+v", doc.problems)
	}
	due := "2027-03-31"
	targetValue, _ := goals.ParseImportTarget("500")
	want := []docGoal{
		{
			title: "Run far", progressType: "target", targetValue: targetValue, unit: "km",
			description: "Why it matters.  \n\n- a list that belongs to the description\n- note: not an attribute either\n" +
				"##### Detail\nSee: https://example.com",
			milestones: []docMilestone{{title: "First 5k", dueDate: &due, celebrate: true}, {title: "Second"}},
		},
		{title: "Sleep", progressType: "auto", description: "- progress: manual\n- https://example.com"},
	}
	if doc.year != 2027 || len(doc.areas) != 1 || doc.areas[0].name != "Health" {
		t.Fatalf("year = %d, areas = %+v", doc.year, doc.areas)
	}
	if !reflect.DeepEqual(doc.areas[0].goals, want) {
		t.Errorf("goals = %#v\nwant %#v", doc.areas[0].goals, want)
	}
	wantWarnings := []string{
		"code_block_skipped@20", "milestone_text_ignored@30",
		"code_block_skipped@32", "area_text_ignored@36", "attribute_in_description@40",
	}
	if got := codes(doc.warnings, bodyLine-1); !slices.Equal(got, wantWarnings) {
		t.Errorf("warnings = %v, want %v", got, wantWarnings)
	}
}

func TestParseAttributeLines(t *testing.T) {
	const goal = "## Area: A\n### Goal: G\n"
	tests := []struct {
		name, after string
		progress    string
		warnings    []string
	}{
		{"no space after the colon", "- progress:manual\n", "manual", []string{}},
		{"indented and starred", "  * progress:  manual  \n", "manual", []string{}},
		{"time of day", "- Lari 10:30\n", "auto", []string{}},
		{"after a blank line", "\n- progress: manual\n", "auto", []string{"attribute_in_description@4"}},
		{"without a dash", "progress: manual\n", "auto", []string{"attribute_in_description@3"}},
		{"dash without a space", "-Progress: manual\n", "auto", []string{"attribute_in_description@3"}},
		{"later in the description", "Text.\n\n- progress: manual\n", "auto", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := parse(header + goal + tt.after)
			if len(doc.problems) != 0 {
				t.Fatalf("problems = %+v", doc.problems)
			}
			if got := doc.areas[0].goals[0].progressType; got != tt.progress {
				t.Errorf("progress = %q, want %q", got, tt.progress)
			}
			if got := codes(doc.warnings, bodyLine-1); !slices.Equal(got, tt.warnings) {
				t.Errorf("warnings = %v, want %v", got, tt.warnings)
			}
		})
	}
}

func TestParseAcceptsOtherLineEndings(t *testing.T) {
	text := header + "## Area: A  \n### Goal: G \n- progress: manual \nDescription\n\n#### Milestone: M\t\n- due: 2027-01-31  \n```  \n## Area: B\n```  \n"
	plain := parse(text)
	if len(plain.problems) != 0 || len(plain.areas) != 1 {
		t.Fatalf("parsed = %+v", plain)
	}
	for name, variant := range map[string]string{
		"CRLF":         strings.ReplaceAll(text, "\n", "\r\n"),
		"CR":           strings.ReplaceAll(text, "\n", "\r"),
		"BOM and CRLF": "\uFEFF" + strings.ReplaceAll(text, "\n", "\r\n"),
	} {
		if got := parse(variant); !reflect.DeepEqual(got, plain) {
			t.Errorf("%s: parsed = %+v, want %+v", name, got, plain)
		}
	}
}

func readTemplate(t testing.TB) string {
	t.Helper()
	raw, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

func TestParseTemplate(t *testing.T) {
	doc := parse(readTemplate(t))
	if len(doc.problems) != 0 || len(doc.warnings) != 0 || len(doc.areas) != 0 || doc.year != 2027 {
		t.Errorf("an unfilled template must import nothing: %+v", doc)
	}
}

func TestParseTemplateExample(t *testing.T) {
	_, after, found := strings.Cut(readTemplate(t), "```markdown\n")
	example, _, closed := strings.Cut(after, "\n```")
	if !found || !closed {
		t.Fatal("the template has no markdown example")
	}
	doc := parse(header + example)
	if len(doc.problems) != 0 || len(doc.warnings) != 0 || len(doc.areas) != 1 {
		t.Fatalf("parsed = %+v", doc)
	}
	first, second := "2027-01-31", "2027-03-31"
	want := []docGoal{{
		title: "Punya portofolio backend yang siap dipakai melamar", progressType: "auto",
		description: "Portofolio berisi project yang benar-benar dipakai dan bisa dijelaskan saat wawancara.",
		milestones: []docMilestone{
			{title: "Viastra Fase 1 dipakai setiap hari", dueDate: &first, celebrate: true},
			{title: "Dua project punya README lengkap", dueDate: &second},
		},
	}}
	if doc.areas[0].name != "Karier" || !reflect.DeepEqual(doc.areas[0].goals, want) {
		t.Errorf("area = %+v", doc.areas[0])
	}
}

func FuzzParse(f *testing.F) {
	f.Add(readTemplate(f))
	f.Add(header + "## Area: A\n### Goal: G\n- progress: target\n- target: 1\n#### Milestone: M\n- due: 2027-01-01\n")
	f.Add("\uFEFF---\r\n---\r\n~~~\r\n# Goal: x")
	f.Add("---\n\n# \n####### \n- :\n``` `\n")
	f.Fuzz(func(t *testing.T, text string) {
		doc := parse(text)
		lines := strings.Count(text, "\n") + strings.Count(text, "\r") + 1
		for _, issue := range append(slices.Clone(doc.problems), doc.warnings...) {
			if issue.Line < 1 || issue.Line > lines || issue.Code == "" {
				t.Fatalf("issue = %+v in %d lines", issue, lines)
			}
		}
		if len(doc.problems) > 0 {
			return
		}
		// A document without problems must be storable as it stands.
		for _, area := range doc.areas {
			if doc.year == 0 || area.name == "" || len(area.goals) == 0 {
				t.Fatalf("year = %d, area = %+v", doc.year, area)
			}
			for _, goal := range area.goals {
				if goal.title == "" || utf8.RuneCountInString(goal.description) > 10000 ||
					(goal.progressType != "auto" && goal.progressType != "manual" && goal.progressType != "target") ||
					(goal.progressType == "target" && !goal.targetValue.Valid) {
					t.Fatalf("goal = %+v", goal)
				}
				for _, milestone := range goal.milestones {
					if milestone.title == "" {
						t.Fatalf("milestone without title in %+v", goal)
					}
				}
			}
		}
	})
}

func TestParseTargetDecimalSeparators(t *testing.T) {
	for _, value := range []string{"12.5", "12,5"} {
		t.Run(value, func(t *testing.T) {
			doc := parse(header + "## Area: Health\n### Goal: Run\n- progress: target\n- target: " + value + "\n\nDescription")
			if len(doc.problems) != 0 || len(doc.warnings) != 0 {
				t.Fatalf("problems: %+v, warnings: %+v", doc.problems, doc.warnings)
			}
			goal := doc.areas[0].goals[0]
			numeric, err := goal.targetValue.MarshalJSON()
			if err != nil || string(numeric) != "12.50" || goal.unit != "" || goal.description != "Description" {
				t.Fatalf("unexpected target %s, goal %+v, err %v", numeric, goal, err)
			}
		})
	}
}

func TestParseSkipsComments(t *testing.T) {
	doc := parse(header + strings.Join([]string{
		"## Area: A", "<!--", "### Goal: Hidden", "```", "-->", "### Goal: Shown", "<!-- one line -->", "- progress: manual",
		"Text with <!-- an inline comment --> stays.", "  <!-- ## Area: B", "--> end", "```", "<!--", "```", "Last line.",
	}, "\n"))
	if len(doc.problems) != 0 || len(doc.areas) != 1 || len(doc.areas[0].goals) != 1 {
		t.Fatalf("document = %+v", doc)
	}
	goal := doc.areas[0].goals[0]
	want := "Text with <!-- an inline comment --> stays.\nLast line."
	if goal.title != "Shown" || goal.progressType != "manual" || goal.description != want {
		t.Fatalf("goal = %+v", goal)
	}
}

func TestParseClosingHashes(t *testing.T) {
	doc := parse(header + "## Cara mengisi ##\n### Goal: Skipped\n## Area: A ##\n### Goal: Learn C# ### \n#### Milestone: Learn F#\n")
	if len(doc.problems) != 0 || len(doc.areas) != 1 || len(doc.areas[0].goals) != 1 {
		t.Fatalf("document = %+v", doc)
	}
	area := doc.areas[0]
	if goal := area.goals[0]; area.name != "A" || goal.title != "Learn C#" || goal.milestones[0].title != "Learn F#" {
		t.Fatalf("area = %+v", area)
	}
}
