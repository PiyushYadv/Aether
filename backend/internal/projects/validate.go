// Package projects manages applications: a GitHub repository, how to build it, and how
// to run it on Kubernetes. Every project belongs to exactly one user.
package projects

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	repoPattern   = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}$`)
	branchPattern = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,200}$`)
	pathPattern   = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,255}$`)
	healthPattern = regexp.MustCompile(`^/[A-Za-z0-9._~/-]{0,254}$`)
	slugPattern   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,28}[a-z0-9])?$`)
)

const maxSlugLen = 30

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

// validRelPath accepts a path inside the repository: relative, no "..", no absolute
// paths. The value ends up in the CI workflow, so this also stops path traversal there.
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

// validTestCommand accepts one line of shell for the workflow's test job. It runs on
// the user's own GitHub runner, so the point is not to restrict what it does but to
// keep the generated YAML well-formed: no line breaks or control characters, and no
// "${{" (a GitHub expression, which would be evaluated before the shell sees it).
func validTestCommand(c string) bool {
	if c == "" || len(c) > 500 || strings.Contains(c, "${{") {
		return false
	}
	for _, r := range c {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Slugify turns a display name into a DNS-label-safe slug (lowercase letters, digits and
// single hyphens, at most 30 characters), because it becomes part of a namespace name.
func Slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if b.Len() > 0 && !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > maxSlugLen {
		out = strings.TrimRight(out[:maxSlugLen], "-")
	}
	if out == "" {
		return "app"
	}
	return out
}

// projectInput is the JSON body for create and update. On update, the handler fills it
// with the current values first, so clients may send only the fields that change.
type projectInput struct {
	Name            string `json:"name"`
	Slug            string `json:"slug"`
	RepoFullName    string `json:"repo_full_name"`
	Branch          string `json:"branch"`
	DockerfilePath  string `json:"dockerfile_path"`
	BuildContext    string `json:"build_context"`
	Port            int32  `json:"port"`
	HealthCheckPath string `json:"health_check_path"`
	Replicas        int32  `json:"replicas"`
	CPUMillicores   int32  `json:"cpu_millicores"`
	MemoryMiB       int32  `json:"memory_mib"`
	TestCommand     string `json:"test_command"`
}

func (in *projectInput) normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Slug = strings.TrimSpace(in.Slug)
	in.RepoFullName = strings.TrimSpace(in.RepoFullName)
	in.Branch = strings.TrimSpace(in.Branch)
	in.DockerfilePath = strings.TrimPrefix(strings.TrimSpace(in.DockerfilePath), "./")
	in.BuildContext = strings.TrimSpace(in.BuildContext)
	in.HealthCheckPath = strings.TrimSpace(in.HealthCheckPath)
	in.TestCommand = strings.TrimSpace(in.TestCommand)
	def := func(p *string, v string) {
		if *p == "" {
			*p = v
		}
	}
	def(&in.Branch, "main")
	def(&in.DockerfilePath, "Dockerfile")
	def(&in.BuildContext, ".")
	def(&in.HealthCheckPath, "/healthz")
	def(&in.TestCommand, "go test ./...")
	defInt := func(p *int32, v int32) {
		if *p == 0 {
			*p = v
		}
	}
	defInt(&in.Replicas, 1)
	defInt(&in.CPUMillicores, 250)
	defInt(&in.MemoryMiB, 256)
}

func (in projectInput) validate(creating bool) fieldErrors {
	f := fieldErrors{}
	f.check(in.Name != "" && len(in.Name) <= 64, "name", "must be 1-64 characters")
	if creating {
		f.check(slugPattern.MatchString(in.Slug), "slug", "use lowercase letters, digits and hyphens (max 30)")
		f.check(repoPattern.MatchString(in.RepoFullName), "repo_full_name", "must look like owner/repository")
	}
	f.check(validBranch(in.Branch), "branch", "is not a valid branch name")
	f.check(validRelPath(in.DockerfilePath, false), "dockerfile_path", "must be a relative path inside the repository")
	f.check(validRelPath(in.BuildContext, true), "build_context", "must be '.' or a relative path inside the repository")
	f.check(in.Port >= 1 && in.Port <= 65535, "port", "must be between 1 and 65535")
	f.check(healthPattern.MatchString(in.HealthCheckPath), "health_check_path", "must be a path starting with /")
	f.check(in.Replicas >= 1 && in.Replicas <= 5, "replicas", "must be between 1 and 5")
	f.check(in.CPUMillicores >= 50 && in.CPUMillicores <= 2000, "cpu_millicores", "must be between 50 and 2000 (0.05-2 CPU)")
	f.check(validTestCommand(in.TestCommand), "test_command", "must be one line of up to 500 characters, without ${{ }} expressions")
	f.check(in.MemoryMiB >= 64 && in.MemoryMiB <= 4096, "memory_mib", "must be between 64 and 4096 MiB")
	return f
}
