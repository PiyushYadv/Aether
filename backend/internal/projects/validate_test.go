package projects

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestValidBranch(t *testing.T) {
	for _, ok := range []string{"main", "release/1.2", "feature/x_y-z", "v1.0"} {
		if !validBranch(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "-rm", "/abs", "a..b", "a//b", "trailing/", "x.lock", "has space", "semi;colon", "dot."} {
		if validBranch(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
}

func TestValidRelPath(t *testing.T) {
	for _, ok := range []string{"Dockerfile", "docker/Dockerfile.prod", "services/api"} {
		if !validRelPath(ok, false) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"/etc/passwd", "../outside", "a/../../b", "a//b", "", "$(whoami)"} {
		if validRelPath(bad, false) {
			t.Errorf("%q should be invalid", bad)
		}
	}
	if !validRelPath(".", true) || validRelPath(".", false) {
		t.Error("'.' is only valid where allowed")
	}
}

func TestProjectInputValidation(t *testing.T) {
	in := projectInput{Name: "API", Slug: "api", RepoFullName: "octo/hello-world", Port: 8080}
	in.normalize()
	if f := in.validate(true); len(f) != 0 {
		t.Fatalf("expected valid input, got %v", f)
	}
	if in.Branch != "main" || in.TestCommand != "go test ./..." || in.Replicas != 1 || in.CPUMillicores != 250 || in.MemoryMiB != 256 {
		t.Fatalf("defaults not applied: %+v", in)
	}
	bad := projectInput{Name: "", Slug: "Bad Slug", RepoFullName: "not-a-repo", Port: 70000, DockerfilePath: "../Dockerfile",
		HealthCheckPath: "health", Replicas: 9, CPUMillicores: 10, MemoryMiB: 99999}
	bad.normalize()
	f := bad.validate(true)
	for _, field := range []string{"name", "slug", "repo_full_name", "port", "dockerfile_path", "health_check_path", "replicas", "cpu_millicores", "memory_mib"} {
		if _, ok := f[field]; !ok {
			t.Errorf("expected error on %s, got %v", field, f)
		}
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{"Hello API": "hello-api", "  --Weird__Name!! ": "weird-name", "!!!": "app",
		strings.Repeat("a", 50): strings.Repeat("a", 30)}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNamespace(t *testing.T) {
	id := uuid.MustParse("3f2a9c1e-0000-0000-0000-000000000000")
	if got := Namespace(id, "api"); got != "aether-api-3f2a9c" {
		t.Errorf("got %q", got)
	}
	if n := Namespace(id, strings.Repeat("a", maxSlugLen)); len(n) > 63 {
		t.Errorf("namespace too long (%d): %s", len(n), n)
	}
}

func TestValidTestCommand(t *testing.T) {
	for _, ok := range []string{"go test ./...", "npm ci && npm test", `pytest -k "not slow"`} {
		if !validTestCommand(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "go test\nrm -rf /", "echo ${{ secrets.GITHUB_TOKEN }}", "a\tb", strings.Repeat("x", 501)} {
		if validTestCommand(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
}
