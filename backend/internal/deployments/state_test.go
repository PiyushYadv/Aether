package deployments

import (
	"errors"
	"testing"
)

func TestHappyPathPush(t *testing.T) {
	path := []Status{StatusQueued, StatusTesting, StatusBuilding, StatusSecurityScanning, StatusPublishing,
		StatusUpdatingGitOps, StatusSyncing, StatusDeploying, StatusHealthy}
	for i := 0; i < len(path)-1; i++ {
		if err := Validate(KindPush, path[i], path[i+1]); err != nil {
			t.Errorf("%s → %s: %v", path[i], path[i+1], err)
		}
		if got := Next(KindPush, path[i]); got != path[i+1] {
			t.Errorf("Next(%s) = %s, want %s", path[i], got, path[i+1])
		}
	}
	if Next(KindPush, StatusHealthy) != "" {
		t.Error("healthy must have no next status")
	}
}

func TestRollbackSkipsCI(t *testing.T) {
	if err := Validate(KindRollback, StatusQueued, StatusUpdatingGitOps); err != nil {
		t.Fatalf("rollback queued → updating_gitops: %v", err)
	}
	for _, ci := range []Status{StatusTesting, StatusBuilding, StatusSecurityScanning, StatusPublishing} {
		if err := Validate(KindRollback, StatusQueued, ci); !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("rollback must not enter %s, got %v", ci, err)
		}
	}
	for _, k := range []Kind{KindPush, KindManual} {
		if err := Validate(k, StatusQueued, StatusUpdatingGitOps); !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("%s deployment must not skip CI, got %v", k, err)
		}
	}
	if err := Validate(KindRollback, StatusUpdatingGitOps, StatusSyncing); err != nil {
		t.Errorf("rollback updating_gitops → syncing: %v", err)
	}
}

func TestDuplicateEventIsNoop(t *testing.T) {
	for _, s := range AllStatuses {
		if err := Validate(KindPush, s, s); !errors.Is(err, ErrNoop) {
			t.Errorf("%s → %s: want ErrNoop, got %v", s, s, err)
		}
	}
}

func TestOutOfOrderEventsRejected(t *testing.T) {
	cases := [][2]Status{
		{StatusBuilding, StatusTesting},         // late "testing" event
		{StatusHealthy, StatusDeploying},        // late "deploying" event
		{StatusQueued, StatusBuilding},          // skipped testing gate
		{StatusTesting, StatusPublishing},       // skipped build + scan
		{StatusBuilding, StatusPublishing},      // skipped security scan
		{StatusSecurityScanning, StatusHealthy}, // skipped everything after the scan
	}
	for _, c := range cases {
		if err := Validate(KindPush, c[0], c[1]); !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("%s → %s should be rejected, got %v", c[0], c[1], err)
		}
	}
}

func TestFailureFromAnyActiveState(t *testing.T) {
	for _, s := range AllStatuses {
		err := Validate(KindPush, s, StatusFailed)
		switch {
		case s == StatusFailed:
			if !errors.Is(err, ErrNoop) {
				t.Errorf("failed → failed: want noop, got %v", err)
			}
		case s.Terminal():
			if !errors.Is(err, ErrInvalidTransition) {
				t.Errorf("terminal %s → failed should be rejected, got %v", s, err)
			}
		default:
			if err != nil {
				t.Errorf("%s → failed: %v", s, err)
			}
		}
	}
}

func TestCancelOnlyBeforeGitOps(t *testing.T) {
	for _, s := range AllStatuses {
		err := Validate(KindManual, s, StatusCancelled)
		want := ciStages[s]
		if s == StatusCancelled {
			continue
		}
		if want && err != nil {
			t.Errorf("%s → cancelled should be allowed: %v", s, err)
		}
		if !want && !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("%s → cancelled should be rejected, got %v", s, err)
		}
	}
}

func TestRolledBackOnlyFromFailed(t *testing.T) {
	for _, s := range AllStatuses {
		if s == StatusRolledBack {
			continue
		}
		err := Validate(KindPush, s, StatusRolledBack)
		if s == StatusFailed && err != nil {
			t.Errorf("failed → rolled_back: %v", err)
		}
		if s != StatusFailed && !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("%s → rolled_back should be rejected, got %v", s, err)
		}
	}
}

func TestTerminalStatesAreFinal(t *testing.T) {
	for _, from := range []Status{StatusHealthy, StatusCancelled, StatusRolledBack} {
		for _, to := range AllStatuses {
			if from == to {
				continue
			}
			for _, k := range []Kind{KindPush, KindManual, KindRollback} {
				if err := Validate(k, from, to); !errors.Is(err, ErrInvalidTransition) {
					t.Errorf("%s deployment: terminal %s → %s should be rejected, got %v", k, from, to, err)
				}
			}
		}
	}
}

func TestUnknownValuesRejected(t *testing.T) {
	if err := Validate("cron", StatusQueued, StatusTesting); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("unknown kind: %v", err)
	}
	if err := Validate(KindPush, "paused", StatusTesting); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("unknown status: %v", err)
	}
}
