package deployments

import (
	"errors"
	"testing"
)

func TestTransitions(t *testing.T) {
	allowed := [][2]Status{
		{StatusBuilding, StatusBuilt}, {StatusBuilding, StatusFailed},
		{StatusBuilt, StatusDeploying}, {StatusBuilt, StatusFailed},
		{StatusDeploying, StatusHealthy}, {StatusDeploying, StatusFailed},
	}
	for _, c := range allowed {
		if err := CanTransition(c[0], c[1]); err != nil {
			t.Errorf("%s → %s should be allowed: %v", c[0], c[1], err)
		}
	}
	refused := [][2]Status{
		{StatusBuilding, StatusHealthy},   // cannot skip the rollout
		{StatusDeploying, StatusBuilding}, // never backwards
		{StatusHealthy, StatusFailed},     // finished is final
		{StatusFailed, StatusDeploying},   // a failed build can never be deployed
		{StatusBuilding, StatusBuilding},  // no-op is not a transition
	}
	for _, c := range refused {
		if err := CanTransition(c[0], c[1]); !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("%s → %s should be refused, got %v", c[0], c[1], err)
		}
	}
}

func TestInitialStatus(t *testing.T) {
	if Initial(KindPush) != StatusBuilding || Initial(KindRollback) != StatusDeploying {
		t.Fatal("pushes start building; rollbacks skip the build")
	}
	if !StatusHealthy.Finished() || !StatusFailed.Finished() || StatusDeploying.Finished() || StatusBuilt.Finished() {
		t.Fatal("Finished is wrong")
	}
}
