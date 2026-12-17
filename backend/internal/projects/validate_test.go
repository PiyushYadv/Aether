package projects

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"aether/internal/database/db"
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
	bad := projectInput{Name: "", Slug: "Bad Slug", RepoFullName: "not-a-repo", Port: 70000, DockerfilePath: "../Dockerfile", HealthCheckPath: "health"}
	bad.normalize()
	f := bad.validate(true)
	for _, field := range []string{"name", "slug", "repo_full_name", "port", "dockerfile_path", "health_check_path"} {
		if _, ok := f[field]; !ok {
			t.Errorf("expected error on %s, got %v", field, f)
		}
	}
}

func TestEnvironmentApply(t *testing.T) {
	cur := db.Environment{Branch: "main", CpuRequestMillicores: 100, CpuLimitMillicores: 500,
		MemoryRequestMib: 128, MemoryLimitMib: 256, MinReplicas: 1, MaxReplicas: 3}
	two := int32(2)
	p, f := environmentInput{MinReplicas: &two}.apply(cur)
	if len(f) != 0 || p.MinReplicas != 2 || p.MaxReplicas != 3 || p.Branch != "main" {
		t.Fatalf("partial update: %+v %v", p, f)
	}
	big, small := int32(900), int32(5)
	_, f = environmentInput{CPURequestMillicores: &big, MinReplicas: &small}.apply(cur)
	if _, ok := f["cpu_request_millicores"]; !ok {
		t.Errorf("request above limit must fail: %v", f)
	}
	if _, ok := f["min_replicas"]; !ok {
		t.Errorf("min above max must fail: %v", f)
	}
}

func TestNamespace(t *testing.T) {
	id := uuid.MustParse("3f2a9c1e-0000-0000-0000-000000000000")
	if got := Namespace(id, "api", db.EnvironmentNameProduction); got != "ae-api-3f2a9c-prod" {
		t.Errorf("got %q", got)
	}
	long := strings.Repeat("a", 40)
	if n := Namespace(id, long, db.EnvironmentNameProduction); len(n) > 63 {
		t.Errorf("namespace too long (%d): %s", len(n), n)
	}
}
