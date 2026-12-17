package projects

import (
	"strings"

	"github.com/google/uuid"

	"aether/internal/database/db"
)

var envShort = map[db.EnvironmentName]string{
	db.EnvironmentNameDevelopment: "dev",
	db.EnvironmentNameStaging:     "stg",
	db.EnvironmentNameProduction:  "prod",
}

// Namespace returns the Kubernetes namespace for one environment of a project:
// "ae-<slug>-<6 hex of project id>-<dev|stg|prod>". It is computed once and stored, so
// renaming a project never moves its workloads. The project-ID fragment keeps two
// workspaces' "api" projects apart. Worst case length is 3+40+1+6+1+4 = 55 ≤ 63.
func Namespace(projectID uuid.UUID, slug string, env db.EnvironmentName) string {
	id := strings.ReplaceAll(projectID.String(), "-", "")[:6]
	return "ae-" + slug + "-" + id + "-" + envShort[env]
}

// environmentDefaults are deliberately conservative: production gets two replicas so a
// single pod restart does not cause downtime; development auto-deploys every push.
func environmentDefaults(projectID uuid.UUID, slug, branch string) []db.CreateEnvironmentParams {
	mk := func(name db.EnvironmentName, minR, maxR int32, auto bool) db.CreateEnvironmentParams {
		return db.CreateEnvironmentParams{
			ProjectID: projectID, Name: name, Branch: branch, Namespace: Namespace(projectID, slug, name),
			CpuRequestMillicores: 100, CpuLimitMillicores: 500, MemoryRequestMib: 128, MemoryLimitMib: 256,
			MinReplicas: minR, MaxReplicas: maxR, AutoDeploy: auto,
		}
	}
	return []db.CreateEnvironmentParams{
		mk(db.EnvironmentNameDevelopment, 1, 2, true),
		mk(db.EnvironmentNameStaging, 1, 3, false),
		mk(db.EnvironmentNameProduction, 2, 5, false),
	}
}
