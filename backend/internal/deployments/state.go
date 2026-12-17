// Package deployments models a deployment's lifecycle.
//
// A deployment is one attempt to run one commit's image. Its status only moves forward:
//
//	building ──→ deploying ──→ healthy
//	    │             │
//	    └──→ failed ←─┘
//
// building:  GitHub Actions is testing the code and building the image.
// deploying: the image tag was committed to the GitOps repo; Argo CD is rolling it out.
// healthy:   every replica is running the new image and passing its readiness probe.
// failed:    tests or build failed (nothing was deployed), or the rollout did not
//
//	become healthy in time.
//
// A rollback is a new deployment of kind "rollback" that starts at deploying, because
// its image was already built and tested when it was first deployed.
package deployments

import (
	"errors"
	"fmt"
)

type Status string

const (
	StatusBuilding  Status = "building"
	StatusBuilt     Status = "built"
	StatusDeploying Status = "deploying"
	StatusHealthy   Status = "healthy"
	StatusFailed    Status = "failed"
)

type Kind string

const (
	KindPush     Kind = "push"     // a push to the project's branch
	KindRollback Kind = "rollback" // redeploy an earlier image
)

var ErrInvalidTransition = errors.New("invalid deployment status change")

// next lists the only legal moves. Anything else (going backwards, leaving a finished
// deployment) is refused, so a late or repeated update cannot rewrite history.
var next = map[Status][]Status{
	StatusBuilding:  {StatusBuilt, StatusFailed},
	StatusBuilt:     {StatusDeploying, StatusFailed},
	StatusDeploying: {StatusHealthy, StatusFailed},
}

// Initial is where a new deployment of the given kind starts.
func Initial(k Kind) Status {
	if k == KindRollback {
		return StatusDeploying
	}
	return StatusBuilding
}

func (s Status) Finished() bool { return s == StatusHealthy || s == StatusFailed }

// CanTransition returns nil if a deployment may move from one status to another.
func CanTransition(from, to Status) error {
	for _, s := range next[from] {
		if s == to {
			return nil
		}
	}
	return fmt.Errorf("%w: %s → %s", ErrInvalidTransition, from, to)
}
