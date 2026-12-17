// Package projects manages applications (a repository plus how to build and run it)
// and their development, staging and production environments.
package projects

import (
	"fmt"
	"regexp"
	"strings"

	"aether/internal/database/db"
)

var (
	repoPattern   = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}$`)
	branchPattern = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,200}$`)
	pathPattern   = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,255}$`)
	healthPattern = regexp.MustCompile(`^/[A-Za-z0-9._~/-]{0,254}$`)
	slugPattern   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$`)
	varKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
)

type fieldErrors map[string]string

func (f fieldErrors) check(ok bool, field, msg string) {
	if !ok {
		if _, exists := f[field]; !exists {
			f[field] = msg
		}
	}
}

// validBranch follows the parts of git-check-ref-format that matter for user input.
func validBranch(b string) bool {
	return branchPattern.MatchString(b) && !strings.Contains(b, "..") && !strings.Contains(b, "//") &&
		!strings.HasPrefix(b, "/") && !strings.HasPrefix(b, "-") && !strings.HasSuffix(b, "/") &&
		!strings.HasSuffix(b, ".lock") && !strings.HasSuffix(b, ".")
}

// validRelPath accepts a path inside the repository: relative, no "..", no absolute paths.
// The value is passed to the CI workflow, so this also stops path traversal there.
func validRelPath(p string, allowDot bool) bool {
	if p == "." {
		return allowDot
	}
	if !pathPattern.MatchString(p) || strings.HasPrefix(p, "/") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." || seg == "" {
			return false
		}
	}
	return true
}

type projectInput struct {
	Name            string `json:"name"`
	Slug            string `json:"slug"`
	RepoFullName    string `json:"repo_full_name"`
	DefaultBranch   string `json:"default_branch"`
	DockerfilePath  string `json:"dockerfile_path"`
	BuildContext    string `json:"build_context"`
	Port            int32  `json:"port"`
	HealthCheckPath string `json:"health_check_path"`
}

func (in *projectInput) normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Slug = strings.TrimSpace(in.Slug)
	in.RepoFullName = strings.TrimSpace(in.RepoFullName)
	in.DefaultBranch = strings.TrimSpace(in.DefaultBranch)
	in.DockerfilePath = strings.TrimPrefix(strings.TrimSpace(in.DockerfilePath), "./")
	in.BuildContext = strings.TrimSpace(in.BuildContext)
	in.HealthCheckPath = strings.TrimSpace(in.HealthCheckPath)
	if in.DockerfilePath == "" {
		in.DockerfilePath = "Dockerfile"
	}
	if in.BuildContext == "" {
		in.BuildContext = "."
	}
	if in.HealthCheckPath == "" {
		in.HealthCheckPath = "/healthz"
	}
	if in.DefaultBranch == "" {
		in.DefaultBranch = "main"
	}
}

func (in projectInput) validate(creating bool) fieldErrors {
	f := fieldErrors{}
	f.check(in.Name != "" && len(in.Name) <= 64, "name", "must be 1-64 characters")
	if creating {
		f.check(slugPattern.MatchString(in.Slug), "slug", "use lowercase letters, digits and hyphens (max 40)")
		f.check(repoPattern.MatchString(in.RepoFullName), "repo_full_name", "must look like owner/repository")
	}
	f.check(validBranch(in.DefaultBranch), "default_branch", "is not a valid branch name")
	f.check(validRelPath(in.DockerfilePath, false), "dockerfile_path", "must be a relative path inside the repository")
	f.check(validRelPath(in.BuildContext, true), "build_context", "must be '.' or a relative path inside the repository")
	f.check(in.Port >= 1 && in.Port <= 65535, "port", "must be between 1 and 65535")
	f.check(healthPattern.MatchString(in.HealthCheckPath), "health_check_path", "must be a path starting with /")
	return f
}

type environmentInput struct {
	Branch               *string `json:"branch"`
	CPURequestMillicores *int32  `json:"cpu_request_millicores"`
	CPULimitMillicores   *int32  `json:"cpu_limit_millicores"`
	MemoryRequestMiB     *int32  `json:"memory_request_mib"`
	MemoryLimitMiB       *int32  `json:"memory_limit_mib"`
	MinReplicas          *int32  `json:"min_replicas"`
	MaxReplicas          *int32  `json:"max_replicas"`
	AutoDeploy           *bool   `json:"auto_deploy"`
}

// apply merges a partial update onto the current environment and validates the result.
func (in environmentInput) apply(e db.Environment) (db.UpdateEnvironmentParams, fieldErrors) {
	p := db.UpdateEnvironmentParams{
		ProjectID: e.ProjectID, Name: e.Name, Branch: e.Branch,
		CpuRequestMillicores: e.CpuRequestMillicores, CpuLimitMillicores: e.CpuLimitMillicores,
		MemoryRequestMib: e.MemoryRequestMib, MemoryLimitMib: e.MemoryLimitMib,
		MinReplicas: e.MinReplicas, MaxReplicas: e.MaxReplicas, AutoDeploy: e.AutoDeploy,
	}
	set(&p.Branch, in.Branch)
	set(&p.CpuRequestMillicores, in.CPURequestMillicores)
	set(&p.CpuLimitMillicores, in.CPULimitMillicores)
	set(&p.MemoryRequestMib, in.MemoryRequestMiB)
	set(&p.MemoryLimitMib, in.MemoryLimitMiB)
	set(&p.MinReplicas, in.MinReplicas)
	set(&p.MaxReplicas, in.MaxReplicas)
	set(&p.AutoDeploy, in.AutoDeploy)
	p.Branch = strings.TrimSpace(p.Branch)

	f := fieldErrors{}
	f.check(validBranch(p.Branch), "branch", "is not a valid branch name")
	f.check(inRange(p.CpuRequestMillicores, 10, 8000), "cpu_request_millicores", "must be 10-8000")
	f.check(inRange(p.CpuLimitMillicores, 10, 8000), "cpu_limit_millicores", "must be 10-8000")
	f.check(p.CpuRequestMillicores <= p.CpuLimitMillicores, "cpu_request_millicores", "must not exceed the CPU limit")
	f.check(inRange(p.MemoryRequestMib, 16, 16384), "memory_request_mib", "must be 16-16384")
	f.check(inRange(p.MemoryLimitMib, 16, 16384), "memory_limit_mib", "must be 16-16384")
	f.check(p.MemoryRequestMib <= p.MemoryLimitMib, "memory_request_mib", "must not exceed the memory limit")
	f.check(inRange(p.MaxReplicas, 1, 20), "max_replicas", "must be 1-20")
	f.check(p.MinReplicas >= 0 && p.MinReplicas <= p.MaxReplicas, "min_replicas", fmt.Sprintf("must be 0-%d (the maximum)", p.MaxReplicas))
	return p, f
}

func set[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

func inRange(v, lo, hi int32) bool { return v >= lo && v <= hi }
