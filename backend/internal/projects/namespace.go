package projects

import (
	"strings"

	"github.com/google/uuid"
)

// Namespace is the Kubernetes namespace a project runs in: "aether-<slug>-<6 hex of
// the project ID>". It is computed once and stored, so renaming a project never moves
// its workloads, and the ID fragment keeps two users' "api" projects apart.
// Longest possible: 7 + 30 + 1 + 6 = 44 characters, under Kubernetes' 63.
func Namespace(projectID uuid.UUID, slug string) string {
	return "aether-" + slug + "-" + strings.ReplaceAll(projectID.String(), "-", "")[:6]
}
