package bdd

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// DataTable represents an inline Gherkin table attached to a step.
type DataTable struct {
	Headers []string
	Rows    [][]string
}

// Maps returns rows keyed by header column name (excluding the header row).
func (dt *DataTable) Maps() []map[string]string {
	if dt == nil || len(dt.Headers) == 0 {
		return nil
	}
	out := make([]map[string]string, 0, len(dt.Rows))
	for _, r := range dt.Rows {
		m := make(map[string]string, len(dt.Headers))
		for i, h := range dt.Headers {
			if i < len(r) {
				m[h] = r[i]
			} else {
				m[h] = ""
			}
		}
		out = append(out, m)
	}
	return out
}

// Column returns all values in a given header column (excluding the header row).
func (dt *DataTable) Column(name string) []string {
	if dt == nil {
		return nil
	}
	idx := -1
	for i, h := range dt.Headers {
		if h == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	out := make([]string, 0, len(dt.Rows))
	for _, r := range dt.Rows {
		if idx < len(r) {
			out = append(out, r[idx])
		}
	}
	return out
}

// Step represents a single Given/When/Then/And/But Gherkin line.
type Step struct {
	Keyword string
	Text    string
	Line    int
	Table   *DataTable
}

// Scenario represents a parsed executable Gherkin scenario (including expanded outlines).
type Scenario struct {
	Name  string
	Line  int
	Tags  []string
	Steps []Step
}

// HasTag reports whether the scenario (including inherited feature tags) carries tag (case-insensitive).
func (s *Scenario) HasTag(tag string) bool {
	want := strings.ToLower(strings.TrimSpace(tag))
	for _, t := range s.Tags {
		if strings.ToLower(t) == want {
			return true
		}
	}
	return false
}

// Feature represents a parsed .feature file.
type Feature struct {
	File        string
	Name        string
	Description []string
	Tags        []string
	Background  []Step
	Scenarios   []Scenario
}

type rawOutline struct {
	name     string
	line     int
	tags     []string
	steps    []Step
	examples *DataTable
}

var stepKeywords = []string{"Given ", "When ", "Then ", "And ", "But "}

// ParseFeatureFile parses a single .feature file from disk into a Feature AST.
func ParseFeatureFile(path string) (*Feature, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open feature %s: %w", path, err)
	}
	defer f.Close()

	feature := &Feature{File: path}
	scanner := bufio.NewScanner(f)
	// Allow long lines if needed.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	const (
		stateInit = iota
		stateFeatureHeader
		stateBackground
		stateScenario
		stateOutline
		stateExamples
	)

	state := stateInit
	var pendingTags []string
	var curScenario *Scenario
	var curOutline *rawOutline
	var lastStep *Step

	flushCurrent := func() error {
		if curScenario != nil {
			feature.Scenarios = append(feature.Scenarios, *curScenario)
			curScenario = nil
		}
		if curOutline != nil {
			if curOutline.examples == nil || len(curOutline.examples.Rows) == 0 {
				return fmt.Errorf("%s:%d: Scenario Outline %q missing Examples rows", path, curOutline.line, curOutline.name)
			}
			expanded := expandOutline(curOutline)
			feature.Scenarios = append(feature.Scenarios, expanded...)
			curOutline = nil
		}
		lastStep = nil
		return nil
	}

	lineNum := 0
	for scanner.Scan() {
		lineNum++
		raw := scanner.Text()
		trimmed := strings.TrimSpace(raw)

		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		if strings.HasPrefix(trimmed, "@") {
			fields := strings.Fields(trimmed)
			for _, tok := range fields {
				if strings.HasPrefix(tok, "@") {
					pendingTags = append(pendingTags, tok)
				}
			}
			continue
		}

		if strings.HasPrefix(trimmed, "Feature:") {
			if err := flushCurrent(); err != nil {
				return nil, err
			}
			feature.Name = strings.TrimSpace(strings.TrimPrefix(trimmed, "Feature:"))
			feature.Tags = append([]string(nil), pendingTags...)
			pendingTags = nil
			state = stateFeatureHeader
			continue
		}

		if strings.HasPrefix(trimmed, "Background:") {
			if err := flushCurrent(); err != nil {
				return nil, err
			}
			pendingTags = nil
			state = stateBackground
			continue
		}

		if strings.HasPrefix(trimmed, "Scenario Outline:") || strings.HasPrefix(trimmed, "Scenario Template:") {
			if err := flushCurrent(); err != nil {
				return nil, err
			}
			name := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(trimmed, "Scenario Outline:"), "Scenario Template:"))
			tags := mergeTags(feature.Tags, pendingTags)
			pendingTags = nil
			curOutline = &rawOutline{
				name: name,
				line: lineNum,
				tags: tags,
			}
			state = stateOutline
			continue
		}

		if strings.HasPrefix(trimmed, "Scenario:") {
			if err := flushCurrent(); err != nil {
				return nil, err
			}
			name := strings.TrimSpace(strings.TrimPrefix(trimmed, "Scenario:"))
			tags := mergeTags(feature.Tags, pendingTags)
			pendingTags = nil
			curScenario = &Scenario{
				Name: name,
				Line: lineNum,
				Tags: tags,
			}
			state = stateScenario
			continue
		}

		if strings.HasPrefix(trimmed, "Examples:") {
			if state != stateOutline || curOutline == nil {
				return nil, fmt.Errorf("%s:%d: Examples outside Scenario Outline", path, lineNum)
			}
			state = stateExamples
			lastStep = nil
			continue
		}

		if strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|") {
			cells := parseTableRow(trimmed)
			if state == stateExamples && curOutline != nil {
				if curOutline.examples == nil {
					curOutline.examples = &DataTable{Headers: cells}
				} else {
					curOutline.examples.Rows = append(curOutline.examples.Rows, cells)
				}
				continue
			}
			if lastStep == nil {
				return nil, fmt.Errorf("%s:%d: DataTable without preceding step", path, lineNum)
			}
			if lastStep.Table == nil {
				lastStep.Table = &DataTable{Headers: cells}
			} else {
				lastStep.Table.Rows = append(lastStep.Table.Rows, cells)
			}
			continue
		}

		if kw, text, ok := matchStepKeyword(trimmed); ok {
			st := Step{
				Keyword: kw,
				Text:    text,
				Line:    lineNum,
			}
			switch state {
			case stateBackground:
				feature.Background = append(feature.Background, st)
				lastStep = &feature.Background[len(feature.Background)-1]
			case stateScenario:
				curScenario.Steps = append(curScenario.Steps, st)
				lastStep = &curScenario.Steps[len(curScenario.Steps)-1]
			case stateOutline:
				curOutline.steps = append(curOutline.steps, st)
				lastStep = &curOutline.steps[len(curOutline.steps)-1]
			default:
				return nil, fmt.Errorf("%s:%d: step %q outside Background/Scenario", path, lineNum, trimmed)
			}
			continue
		}

		if state == stateFeatureHeader {
			feature.Description = append(feature.Description, trimmed)
			continue
		}

		return nil, fmt.Errorf("%s:%d: unexpected line in Gherkin file: %q", path, lineNum, trimmed)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan %s: %w", path, err)
	}
	if err := flushCurrent(); err != nil {
		return nil, err
	}
	if feature.Name == "" {
		return nil, fmt.Errorf("%s: missing Feature header", path)
	}
	return feature, nil
}

// ParseFeaturesDir loads and parses every *.feature file in dir sorted by filename.
func ParseFeaturesDir(dir string) ([]*Feature, error) {
	entries, err := filepath.Glob(filepath.Join(dir, "*.feature"))
	if err != nil {
		return nil, fmt.Errorf("glob features in %s: %w", dir, err)
	}
	sort.Strings(entries)
	if len(entries) == 0 {
		return nil, fmt.Errorf("no .feature files found in %s", dir)
	}
	features := make([]*Feature, 0, len(entries))
	for _, p := range entries {
		feat, err := ParseFeatureFile(p)
		if err != nil {
			return nil, err
		}
		features = append(features, feat)
	}
	return features, nil
}

func matchStepKeyword(line string) (keyword, text string, ok bool) {
	for _, kw := range stepKeywords {
		if strings.HasPrefix(line, kw) {
			return strings.TrimSpace(kw), strings.TrimSpace(strings.TrimPrefix(line, kw)), true
		}
	}
	return "", "", false
}

func parseTableRow(line string) []string {
	inner := strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|")
	parts := strings.Split(inner, "|")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}

func mergeTags(featureTags, scenarioTags []string) []string {
	seen := make(map[string]struct{}, len(featureTags)+len(scenarioTags))
	out := make([]string, 0, len(featureTags)+len(scenarioTags))
	for _, t := range append(append([]string(nil), featureTags...), scenarioTags...) {
		low := strings.ToLower(t)
		if _, exists := seen[low]; !exists {
			seen[low] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}

func expandOutline(o *rawOutline) []Scenario {
	maps := o.examples.Maps()
	out := make([]Scenario, 0, len(maps))
	for idx, row := range maps {
		name := substitutePlaceholders(o.name, row)
		if name == o.name {
			name = fmt.Sprintf("%s [exemplo %d]", name, idx+1)
		}
		steps := make([]Step, len(o.steps))
		for i, st := range o.steps {
			cloned := Step{
				Keyword: st.Keyword,
				Text:    substitutePlaceholders(st.Text, row),
				Line:    st.Line,
			}
			if st.Table != nil {
				tbl := &DataTable{
					Headers: append([]string(nil), st.Table.Headers...),
					Rows:    make([][]string, len(st.Table.Rows)),
				}
				for rIdx, r := range st.Table.Rows {
					nr := make([]string, len(r))
					for cIdx, cell := range r {
						nr[cIdx] = substitutePlaceholders(cell, row)
					}
					tbl.Rows[rIdx] = nr
				}
				cloned.Table = tbl
			}
			steps[i] = cloned
		}
		out = append(out, Scenario{
			Name:  name,
			Line:  o.line,
			Tags:  append([]string(nil), o.tags...),
			Steps: steps,
		})
	}
	return out
}

func substitutePlaceholders(s string, row map[string]string) string {
	res := s
	for k, v := range row {
		res = strings.ReplaceAll(res, "<"+k+">", v)
	}
	return res
}

// StepHandler executes a matched Gherkin step against the scenario context.
type StepHandler func(ctx *ScenarioContext, args []string, table *DataTable) error

type stepDef struct {
	re      *regexp.Regexp
	handler StepHandler
}

// Registry maps Gherkin step regexes to Go handlers.
type Registry struct {
	defs []stepDef
}

// NewRegistry constructs an empty step definition registry.
func NewRegistry() *Registry {
	return &Registry{}
}

// Step registers a regex pattern (anchored automatically if missing ^/$) to a handler.
func (r *Registry) Step(pattern string, handler StepHandler) {
	if !strings.HasPrefix(pattern, "^") {
		pattern = "^" + pattern
	}
	if !strings.HasSuffix(pattern, "$") {
		pattern = pattern + "$"
	}
	r.defs = append(r.defs, stepDef{
		re:      regexp.MustCompile(pattern),
		handler: handler,
	})
}

func (r *Registry) match(text string) (StepHandler, []string, bool) {
	for _, d := range r.defs {
		if m := d.re.FindStringSubmatch(text); m != nil {
			return d.handler, m[1:], true
		}
	}
	return nil, nil, false
}

// RunFeaturesDir parses and executes all *.feature files in dir as nested go test subtests.
// Scenarios tagged @pending are skipped with "awaiting wave implementation" unless BDD_STRICT=1.
func RunFeaturesDir(t *testing.T, dir string, reg *Registry) {
	t.Helper()
	features, err := ParseFeaturesDir(dir)
	if err != nil {
		t.Fatalf("ParseFeaturesDir(%s): %v", dir, err)
	}
	strict := os.Getenv("BDD_STRICT") == "1"
	for _, feat := range features {
		feat := feat
		t.Run(feat.Name, func(t *testing.T) {
			for _, sc := range feat.Scenarios {
				sc := sc
				t.Run(sc.Name, func(t *testing.T) {
					if sc.HasTag("@pending") {
						if !strict {
							t.Skip("awaiting wave implementation")
						}
						t.Fatalf("BDD_STRICT=1: scenario %q (%s:%d) is still @pending (awaiting wave implementation)",
							sc.Name, filepath.Base(feat.File), sc.Line)
					}

					ctx := NewScenarioContext(t)
					allSteps := make([]Step, 0, len(feat.Background)+len(sc.Steps))
					allSteps = append(allSteps, feat.Background...)
					allSteps = append(allSteps, sc.Steps...)

					for _, st := range allSteps {
						handler, args, ok := reg.match(st.Text)
						if !ok {
							t.Fatalf("undefined BDD step at %s:%d: %s %s",
								filepath.Base(feat.File), st.Line, st.Keyword, st.Text)
						}
						if err := handler(ctx, args, st.Table); err != nil {
							t.Fatalf("BDD step failed at %s:%d (%s %s): %v",
								filepath.Base(feat.File), st.Line, st.Keyword, st.Text, err)
						}
					}
				})
			}
		})
	}
}
