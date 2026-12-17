// Package deployments models the deployment lifecycle.
//
// state.go is the state machine: the complete list of legal status changes. Every
// code path that changes a deployment's status (webhook handler, pipeline callback,
// GitOps worker, health watcher, rollback) goes through Validate, and the database
// update is conditional on the expected current status, so out-of-order or duplicated
// events cannot move a deployment backwards or skip a gate.
package deployments

import (
	"errors"
	"fmt"
)

type Status string

const (
	StatusQueued           Status = "queued"
	StatusTesting          Status = "testing"
	StatusBuilding         Status = "building"
	StatusSecurityScanning Status = "security_scanning"
	StatusPublishing       Status = "publishing"
	StatusUpdatingGitOps   Status = "updating_gitops"
	StatusSyncing          Status = "syncing"
	StatusDeploying        Status = "deploying"
	StatusHealthy          Status = "healthy"
	StatusFailed           Status = "failed"
	StatusCancelled        Status = "cancelled"
	StatusRolledBack       Status = "rolled_back"
)

// Kind is what started a deployment.
type Kind string

const (
	KindPush     Kind = "push"     // a commit to a branch with auto-deploy on
	KindManual   Kind = "manual"   // "Deploy" button: same pipeline as push
	KindRollback Kind = "rollback" // re-release a previously healthy image; skips CI
)

var (
	ErrInvalidTransition = errors.New("invalid deployment status transition")
	// ErrNoop means the deployment is already in the requested status. Callers treat it
	// as success: it is what a duplicated webhook or retried job looks like.
	ErrNoop = errors.New("deployment already in requested status")
)

// AllStatuses lists statuses in pipeline order, for UIs and validation.
var AllStatuses = []Status{
	StatusQueued, StatusTesting, StatusBuilding, StatusSecurityScanning, StatusPublishing,
	StatusUpdatingGitOps, StatusSyncing, StatusDeploying, StatusHealthy,
	StatusFailed, StatusCancelled, StatusRolledBack,
}

// forward is the happy path for CI-built deployments.
var forward = map[Status]Status{
	StatusQueued:           StatusTesting,
	StatusTesting:          StatusBuilding,
	StatusBuilding:         StatusSecurityScanning,
	StatusSecurityScanning: StatusPublishing,
	StatusPublishing:       StatusUpdatingGitOps,
	StatusUpdatingGitOps:   StatusSyncing,
	StatusSyncing:          StatusDeploying,
	StatusDeploying:        StatusHealthy,
}

// ciStages are the statuses that only exist while GitHub Actions is working.
// Cancelling is allowed only here: after updating_gitops, Git has already changed and
// undoing that is a rollback.
var ciStages = map[Status]bool{
	StatusQueued: true, StatusTesting: true, StatusBuilding: true,
	StatusSecurityScanning: true, StatusPublishing: true,
}

func (s Status) Valid() bool {
	for _, v := range AllStatuses {
		if v == s {
			return true
		}
	}
	return false
}

func (s Status) Terminal() bool {
	switch s {
	case StatusHealthy, StatusFailed, StatusCancelled, StatusRolledBack:
		return true
	}
	return false
}

func (k Kind) Valid() bool { return k == KindPush || k == KindManual || k == KindRollback }

// Validate reports whether a deployment of the given kind may move from one status to another.
func Validate(kind Kind, from, to Status) error {
	if !kind.Valid() || !from.Valid() || !to.Valid() {
		return fmt.Errorf("%w: unknown kind or status (%q, %q → %q)", ErrInvalidTransition, kind, from, to)
	}
	if from == to {
		return ErrNoop
	}
	if allowed(kind, from, to) {
		return nil
	}
	return fmt.Errorf("%w: %s → %s (%s deployment)", ErrInvalidTransition, from, to, kind)
}

func allowed(kind Kind, from, to Status) bool {
	switch to {
	case StatusFailed:
		return !from.Terminal()
	case StatusCancelled:
		return ciStages[from]
	case StatusRolledBack:
		return from == StatusFailed
	}
	if kind == KindRollback {
		// The image already passed CI when it was first released; never run CI stages.
		if from == StatusQueued {
			return to == StatusUpdatingGitOps
		}
		if ciStages[to] {
			return false
		}
	} else if from == StatusQueued && to == StatusUpdatingGitOps {
		return false
	}
	return forward[from] == to
}

// Next returns the next status on the happy path for a deployment kind, or "" if none.
func Next(kind Kind, s Status) Status {
	if kind == KindRollback && s == StatusQueued {
		return StatusUpdatingGitOps
	}
	return forward[s]
}
