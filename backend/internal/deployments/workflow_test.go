package deployments

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"aether/internal/database/db"
)

func sampleProject() db.Project {
	return db.Project{Name: "Hello Go", RepoFullName: "Octo/Hello-Go", Branch: "main", TestCommand: "go test ./...",
		BuildContext: ".", DockerfilePath: "Dockerfile"}
}

type workflowDoc struct {
	On   map[string]any `yaml:"on"`
	Jobs map[string]struct {
		Needs       any               `yaml:"needs"`
		Permissions map[string]string `yaml:"permissions"`
		Steps       []map[string]any  `yaml:"steps"`
	} `yaml:"jobs"`
}

func parse(t *testing.T, s string) workflowDoc {
	t.Helper()
	var d workflowDoc
	if err := yaml.Unmarshal([]byte(s), &d); err != nil {
		t.Fatalf("workflow is not valid YAML: %v\n%s", err, s)
	}
	return d
}

func TestWorkflowStructure(t *testing.T) {
	wf := Workflow(sampleProject())
	d := parse(t, wf)
	if len(d.Jobs) != 2 {
		t.Fatalf("want test and build jobs, got %v", d.Jobs)
	}
	// The safety rule: the image is only built if the tests passed.
	if d.Jobs["build"].Needs != "test" {
		t.Fatalf("build must need test, got %v", d.Jobs["build"].Needs)
	}
	if d.Jobs["build"].Permissions["packages"] != "write" || d.Jobs["test"].Permissions != nil {
		t.Fatal("only the build job may write packages")
	}
	// Images must run on amd64 servers and on arm64 machines (Kind on Apple Silicon).
	if !strings.Contains(wf, "platforms: linux/amd64,linux/arm64") || !strings.Contains(wf, "docker/setup-qemu-action") {
		t.Fatal("the image must be built for amd64 and arm64")
	}
	run := d.Jobs["test"].Steps[1]["run"].(string)
	if strings.TrimSpace(run) != "go test ./..." {
		t.Fatalf("test command: %q", run)
	}
	// Image names must be lowercase and tagged with the commit SHA.
	with := d.Jobs["build"].Steps[4]["with"].(map[string]any)
	if with["tags"] != "ghcr.io/octo/hello-go:${{ github.sha }}" {
		t.Fatalf("tags: %v", with["tags"])
	}
	push := d.On["push"].(map[string]any)["branches"].([]any)
	if len(push) != 1 || push[0] != "main" {
		t.Fatalf("branches: %v", push)
	}
}

// Values that look like YAML must stay plain strings and not change the file's shape.
func TestWorkflowQuotesUserValues(t *testing.T) {
	p := sampleProject()
	p.Name = `x" , evil: [1]`
	p.Branch = "release/1.0"
	p.DockerfilePath = "docker/Dockerfile.prod"
	p.BuildContext = "services/api: true"
	p.TestCommand = `echo "a: b" && make test # not a comment problem`
	d := parse(t, Workflow(p))
	with := d.Jobs["build"].Steps[4]["with"].(map[string]any)
	if with["context"] != "services/api: true" || with["file"] != "docker/Dockerfile.prod" {
		t.Fatalf("paths changed by YAML: %v", with)
	}
	if strings.TrimSpace(d.Jobs["test"].Steps[1]["run"].(string)) != p.TestCommand {
		t.Fatalf("test command changed: %q", d.Jobs["test"].Steps[1]["run"])
	}
	if len(d.Jobs) != 2 || len(d.Jobs["build"].Steps) != 5 {
		t.Fatal("user values added jobs or steps")
	}
}

func TestImage(t *testing.T) {
	if got := Image("Octo/Hello-Go", "abc"); got != "ghcr.io/octo/hello-go:abc" {
		t.Fatal(got)
	}
}
