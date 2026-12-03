// Package workflows reads a GitHub Actions workflow file and writes the facts
// that the docs show about it: the events, the inputs, and for each job its
// order, its needs, its environment, its permissions and the secrets that its
// steps read. The docs read the result, so the job lists cannot get old.
package workflows

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Workflow is the part of a workflow file that the docs show.
type Workflow struct {
	// Source names the file: owner/repository/path, with @<commit> for a
	// file of another repository.
	Source string `json:"source"`
	// Name is the name key of the workflow.
	Name string `json:"name"`
	// Permissions are the permissions at the top of the file. A job without
	// its own permissions gets these.
	Permissions []string `json:"permissions"`
	// Events are the events that start the workflow, in file order.
	Events []Event `json:"events"`
	// Inputs are the inputs of workflow_call or workflow_dispatch.
	Inputs []Input `json:"inputs"`
	// Jobs are the jobs in file order.
	Jobs []Job `json:"jobs"`
}

// Event is one event of the on key.
type Event struct {
	Name string `json:"name"`
	// Detail is the cron lines of a schedule, or the branches of a push.
	Detail []string `json:"detail"`
}

// Input is one input of a workflow_call or a workflow_dispatch event.
type Input struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Default     string `json:"default"`
	Description string `json:"description"`
}

// Job is one job of a workflow.
type Job struct {
	ID string `json:"id"`
	// Name is the name key. It is empty when the key is missing or holds an
	// expression.
	Name  string   `json:"name"`
	Needs []string `json:"needs"`
	// After are the needs that no other need already implies: the edges of a
	// diagram of the jobs. Level is the length of the longest chain of needs
	// before the job: the column of the diagram.
	After []string `json:"after"`
	Level int      `json:"level"`
	// Condition is the if key without its ${{ }} marks.
	Condition   string `json:"condition"`
	Environment string `json:"environment"`
	// Permissions has one "scope: level" for each permission. Inherit is
	// true when the job sets none.
	Permissions []string `json:"permissions"`
	Inherit     bool     `json:"inherit"`
	// Matrix has the keys of the matrix of the job.
	Matrix []string `json:"matrix"`
	// Secrets and Variables are the names that the job reads from the
	// secrets and vars contexts, sorted.
	Secrets   []string `json:"secrets"`
	Variables []string `json:"variables"`
}

var (
	secretRef   = regexp.MustCompile(`\bsecrets\.([A-Za-z0-9_-]+)`)
	variableRef = regexp.MustCompile(`\bvars\.([A-Za-z0-9_-]+)`)
	exprMarks   = regexp.MustCompile(`^\s*\$\{\{\s*(.*?)\s*\}\}\s*$`)
)

// Parse reads the workflow file data. source names the file in the result.
func Parse(source string, data []byte) (*Workflow, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("workflows: %s: %w", source, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("workflows: %s: the file is not a mapping", source)
	}
	w := &Workflow{Source: source, Permissions: []string{}, Events: []Event{}, Inputs: []Input{}, Jobs: []Job{}}
	for k, v := range pairs(doc.Content[0]) {
		switch k {
		case "name":
			w.Name = v.Value
		case "on":
			w.Events, w.Inputs = events(v)
		case "permissions":
			w.Permissions = permissions(v)
		case "jobs":
			if v.Kind != yaml.MappingNode {
				return nil, fmt.Errorf("workflows: %s: jobs is not a mapping", source)
			}
			for id, j := range pairs(v) {
				job, err := parseJob(id, j)
				if err != nil {
					return nil, fmt.Errorf("workflows: %s: job %s: %w", source, id, err)
				}
				w.Jobs = append(w.Jobs, job)
			}
		}
	}
	if len(w.Jobs) == 0 {
		return nil, fmt.Errorf("workflows: %s: the workflow has no job", source)
	}
	if err := w.order(); err != nil {
		return nil, fmt.Errorf("workflows: %s: %w", source, err)
	}
	return w, nil
}

// pairs yields the key and the value of each entry of a mapping node, in file
// order.
func pairs(n *yaml.Node) func(yield func(string, *yaml.Node) bool) {
	return func(yield func(string, *yaml.Node) bool) {
		if n == nil || n.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if !yield(n.Content[i].Value, n.Content[i+1]) {
				return
			}
		}
	}
}

// permissions lists the "scope: level" of a permissions key. A key of one word,
// such as read-all, gives that word.
func permissions(n *yaml.Node) []string {
	out := []string{}
	switch n.Kind {
	case yaml.ScalarNode:
		out = append(out, n.Value)
	case yaml.MappingNode:
		for scope, level := range pairs(n) {
			out = append(out, scope+": "+level.Value)
		}
	}
	return out
}

func events(on *yaml.Node) ([]Event, []Input) {
	var out []Event
	var inputs []Input
	switch on.Kind {
	case yaml.ScalarNode:
		out = append(out, Event{Name: on.Value, Detail: []string{}})
	case yaml.SequenceNode:
		for _, e := range on.Content {
			out = append(out, Event{Name: e.Value, Detail: []string{}})
		}
	case yaml.MappingNode:
		for name, v := range pairs(on) {
			e := Event{Name: name, Detail: []string{}}
			switch name {
			case "schedule":
				for _, item := range v.Content {
					for k, c := range pairs(item) {
						if k == "cron" {
							e.Detail = append(e.Detail, c.Value)
						}
					}
				}
			case "push":
				for k, b := range pairs(v) {
					if k == "branches" {
						for _, x := range b.Content {
							e.Detail = append(e.Detail, x.Value)
						}
					}
				}
			case "workflow_call", "workflow_dispatch":
				for k, in := range pairs(v) {
					if k == "inputs" {
						inputs = append(inputs, parseInputs(in)...)
					}
				}
			}
			out = append(out, e)
		}
	}
	if out == nil {
		out = []Event{}
	}
	return out, inputs
}

func parseInputs(n *yaml.Node) []Input {
	var out []Input
	for name, v := range pairs(n) {
		in := Input{Name: name}
		for k, x := range pairs(v) {
			switch k {
			case "type":
				in.Type = x.Value
			case "default":
				in.Default = x.Value
			case "description":
				in.Description = strings.TrimSpace(x.Value)
			}
		}
		out = append(out, in)
	}
	return out
}

func parseJob(id string, n *yaml.Node) (Job, error) {
	j := Job{ID: id, Needs: []string{}, After: []string{}, Permissions: []string{}, Matrix: []string{}, Secrets: []string{}, Variables: []string{}, Inherit: true}
	if n.Kind != yaml.MappingNode {
		return j, fmt.Errorf("the job is not a mapping")
	}
	for k, v := range pairs(n) {
		switch k {
		case "name":
			if !strings.Contains(v.Value, "${{") {
				j.Name = v.Value
			}
		case "needs":
			if v.Kind == yaml.ScalarNode {
				j.Needs = append(j.Needs, v.Value)
			}
			for _, x := range v.Content {
				j.Needs = append(j.Needs, x.Value)
			}
		case "if":
			j.Condition = unwrap(v.Value)
		case "environment":
			if v.Kind == yaml.ScalarNode {
				j.Environment = v.Value
			}
			for key, x := range pairs(v) {
				if key == "name" {
					j.Environment = x.Value
				}
			}
		case "permissions":
			j.Inherit = false
			j.Permissions = permissions(v)
		case "strategy":
			for key, m := range pairs(v) {
				if key != "matrix" {
					continue
				}
				for name := range pairs(m) {
					if name != "include" && name != "exclude" {
						j.Matrix = append(j.Matrix, name)
					}
				}
			}
		}
	}
	// The secrets and the variables that any text of the job names.
	var text []string
	collect(n, &text)
	all := strings.Join(text, "\n")
	j.Secrets = names(secretRef, all)
	j.Variables = names(variableRef, all)
	return j, nil
}

// unwrap takes the ${{ }} marks off an expression.
func unwrap(s string) string {
	s = strings.TrimSpace(s)
	if m := exprMarks.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return s
}

// collect adds the value of each scalar below n to out.
func collect(n *yaml.Node, out *[]string) {
	if n.Kind == yaml.ScalarNode {
		*out = append(*out, n.Value)
	}
	for _, c := range n.Content {
		collect(c, out)
	}
}

func names(re *regexp.Regexp, text string) []string {
	set := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		set[m[1]] = true
	}
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// JSON is the text of w that the docs read: indented, with a final newline.
func (w *Workflow) JSON() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(w); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// JobIDs are the ids of the jobs, in file order.
func (w *Workflow) JobIDs() []string {
	ids := make([]string, len(w.Jobs))
	for i, j := range w.Jobs {
		ids[i] = j.ID
	}
	return ids
}

// Job returns the job with the id, or nil.
func (w *Workflow) Job(id string) *Job {
	for i := range w.Jobs {
		if w.Jobs[i].ID == id {
			return &w.Jobs[i]
		}
	}
	return nil
}

// order sets Level and After of each job. A need of a job that the file does
// not define is an error, and so is a cycle.
func (w *Workflow) order() error {
	byID := map[string]*Job{}
	for i := range w.Jobs {
		byID[w.Jobs[i].ID] = &w.Jobs[i]
	}
	for _, j := range w.Jobs {
		for _, n := range j.Needs {
			if byID[n] == nil {
				return fmt.Errorf("the job %s needs %s, which is not a job", j.ID, n)
			}
		}
	}
	// ancestors[id] has each job that must finish before the job id.
	ancestors := map[string]map[string]bool{}
	var visit func(id string, path []string) error
	visit = func(id string, path []string) error {
		if ancestors[id] != nil {
			return nil
		}
		if contains(path, id) {
			return fmt.Errorf("the needs of the jobs have a cycle: %s", strings.Join(append(path, id), " -> "))
		}
		set := map[string]bool{}
		level := 0
		for _, n := range byID[id].Needs {
			if err := visit(n, append(path, id)); err != nil {
				return err
			}
			set[n] = true
			for a := range ancestors[n] {
				set[a] = true
			}
			level = max(level, byID[n].Level+1)
		}
		ancestors[id] = set
		byID[id].Level = level
		return nil
	}
	for _, j := range w.Jobs {
		if err := visit(j.ID, nil); err != nil {
			return err
		}
	}
	for i := range w.Jobs {
		j := &w.Jobs[i]
		for _, n := range j.Needs {
			implied := false
			for _, other := range j.Needs {
				if other != n && ancestors[other][n] {
					implied = true
				}
			}
			if !implied {
				j.After = append(j.After, n)
			}
		}
	}
	return nil
}
