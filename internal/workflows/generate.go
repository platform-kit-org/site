package workflows

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Target is one workflow that the docs describe.
type Target struct {
	// Name is the name of the data file, without .json.
	Name string
	// Kit is true for a file of the module kit at the commit of kit.ref.
	Kit bool
	// File is the path of the workflow: below the root of kit, or below the
	// root of this repository.
	File string
	// Page is the page that describes the jobs, below the root of this
	// repository.
	Page string
}

// Targets are the workflows that the docs describe.
var Targets = []Target{
	{Name: "release-workflow", Kit: true, File: ".github/workflows/release.yml", Page: "docs/src/content/docs/reference/release-workflow.mdx"},
	{Name: "packages-workflow", File: ".github/workflows/packages.yml", Page: "docs/src/content/docs/reference/packages-workflow.mdx"},
}

// DataDir is the folder of the data files, below the root of the repository.
const DataDir = "docs/src/data/generated"

// Sources are the places that the files come from.
type Sources struct {
	// Root is the root of this repository.
	Root string
	// KitDir is the folder of the module kit at the commit of kit.ref.
	KitDir string
	// KitRef is the commit in kit.ref.
	KitRef string
}

// Build reads the workflow of each target and returns the data files, by
// path below the root of the repository.
func Build(src Sources) (map[string][]byte, error) {
	files := map[string][]byte{}
	for _, t := range Targets {
		w, err := Read(src, t)
		if err != nil {
			return nil, err
		}
		data, err := w.JSON()
		if err != nil {
			return nil, err
		}
		files[filepath.ToSlash(filepath.Join(DataDir, t.Name+".json"))] = data
	}
	return files, nil
}

// Read parses the workflow of a target.
func Read(src Sources, t Target) (*Workflow, error) {
	path := filepath.Join(src.Root, filepath.FromSlash(t.File))
	source := "platform-kit-org/site/" + t.File
	if t.Kit {
		path = filepath.Join(src.KitDir, filepath.FromSlash(t.File))
		source = "platform-kit-org/kit/" + t.File + "@" + src.KitRef
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("workflows: %w", err)
	}
	return Parse(source, data)
}

// Write writes the data files.
func Write(src Sources) error {
	files, err := Build(src)
	if err != nil {
		return err
	}
	for rel, data := range files {
		path := filepath.Join(src.Root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Check fails when a data file is not the file that Write would write, or when
// the page of a target describes other jobs than the workflow has.
func Check(src Sources) error {
	files, err := Build(src)
	if err != nil {
		return err
	}
	var problems []string
	for rel, want := range files {
		got, err := os.ReadFile(filepath.Join(src.Root, filepath.FromSlash(rel)))
		if err != nil || !bytes.Equal(got, want) {
			problems = append(problems, fmt.Sprintf("%s is not the file of the workflow: run mise run generate", rel))
		}
	}
	for _, t := range Targets {
		w, err := Read(src, t)
		if err != nil {
			return err
		}
		page, err := os.ReadFile(filepath.Join(src.Root, filepath.FromSlash(t.Page)))
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		if err := CheckPage(string(page), w); err != nil {
			problems = append(problems, fmt.Sprintf("%s:\n  %s", t.Page, strings.ReplaceAll(err.Error(), "\n", "\n  ")))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("workflows: %s", strings.Join(problems, "\n"))
	}
	return nil
}

var pseudo = regexp.MustCompile(`^v\d+\.\d+\.\d+-(?:[0-9A-Za-z.]+\.)?\d{14}-([0-9a-f]{12})$`)

// Locate finds the sources: the root of the repository (the folder with
// kit.ref, from dir upwards), the commit in kit.ref, and the folder of the
// module kit. It fails when go.mod names another commit of kit than kit.ref.
func Locate(dir string) (Sources, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return Sources{}, err
	}
	for {
		if _, err := os.Stat(filepath.Join(root, "kit.ref")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			return Sources{}, fmt.Errorf("workflows: no kit.ref above %s", dir)
		}
		root = parent
	}
	ref, err := readRef(filepath.Join(root, "kit.ref"))
	if err != nil {
		return Sources{}, err
	}
	cmd := exec.Command("go", "list", "-m", "-f", "{{.Version}} {{.Dir}}", "github.com/platform-kit-org/kit")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return Sources{}, fmt.Errorf("workflows: go list: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	version, kitDir, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	m := pseudo.FindStringSubmatch(version)
	if m == nil {
		return Sources{}, fmt.Errorf("workflows: go.mod has the version %s of kit, not a commit: run mise run kit:update %s", version, ref)
	}
	if !strings.HasPrefix(ref, m[1]) {
		return Sources{}, fmt.Errorf("workflows: go.mod has the commit %s of kit, and kit.ref has %s: run mise run kit:update %s", m[1], ref, ref)
	}
	return Sources{Root: root, KitDir: kitDir, KitRef: ref}, nil
}

func readRef(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			return line, nil
		}
	}
	return "", fmt.Errorf("workflows: %s has no commit", path)
}
