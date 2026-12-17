package deployments

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"aether/internal/database/db"
)

func TestValues(t *testing.T) {
	p := db.Project{ID: uuid.New(), Name: "Evil\"\nimage:\n  tag: hacked", Slug: "web", RepoFullName: "Octo/Web", Namespace: "aether-web-abc123",
		Port: 3000, Replicas: 2, CpuMillicores: 500, MemoryMib: 512, HealthCheckPath: "/ready\nreplicas: 99"}
	d := db.Deployment{ID: uuid.New(), Kind: "push", CommitSha: strings.Repeat("a", 40)}
	if ValuesPath(p) != "apps/aether-web-abc123/values.yaml" {
		t.Fatalf("path: %s", ValuesPath(p))
	}
	var v struct {
		Image struct {
			Repository string `yaml:"repository"`
			Tag        string `yaml:"tag"`
		} `yaml:"image"`
		Port            int    `yaml:"port"`
		Replicas        int    `yaml:"replicas"`
		HealthCheckPath string `yaml:"healthCheckPath"`
		Resources       struct {
			CPU    int `yaml:"cpuMillicores"`
			Memory int `yaml:"memoryMiB"`
		} `yaml:"resources"`
	}
	out := Values(p, d)
	dec := yaml.NewDecoder(strings.NewReader(string(out)))
	dec.KnownFields(true) // fails if a user value managed to add a key
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("values are not valid YAML with known keys: %v\n%s", err, out)
	}
	if v.Image.Repository != "ghcr.io/octo/web" || v.Image.Tag != d.CommitSha || v.Port != 3000 || v.Replicas != 2 ||
		v.HealthCheckPath != "/ready\nreplicas: 99" || v.Resources.CPU != 500 || v.Resources.Memory != 512 {
		t.Fatalf("unexpected values: %+v\n%s", v, out)
	}
}
