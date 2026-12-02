package worker

import "testing"

func TestRoundRobinOwnersReachesBeyondFirstHundred(t *testing.T) {
	owners := make([]int32, 101)
	for i := range owners {
		owners[i] = int32(i + 1)
	}
	order := roundRobinOwners(owners, 100)
	if len(order) != 101 || order[0] != 101 || order[1] != 1 {
		t.Fatalf("unexpected order around cursor: %v", order)
	}
	order = roundRobinOwners(owners, 101)
	if order[0] != 1 {
		t.Fatalf("expected wrap to first owner, got %d", order[0])
	}
}
