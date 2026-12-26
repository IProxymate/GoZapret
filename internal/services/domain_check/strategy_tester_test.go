package domain_check

import "testing"

func TestRankingRequiresConfirmedImprovement(t *testing.T) {
	result := AllStrategiesTestResult{Baseline: 2, Results: []StrategyTestResult{
		{StrategyName: "unconfirmed", Score: 5}, {StrategyName: "B", Score: 3, Confirmed: true}, {StrategyName: "A", Score: 3, Confirmed: true},
	}}
	rankStrategies(&result)
	if result.BestStrategy != "" || len(result.Tied) != 2 || result.Tied[0] != "A" {
		t.Fatalf("unexpected ranking: %+v", result)
	}
	result = AllStrategiesTestResult{Baseline: 3, Results: result.Results}
	rankStrategies(&result)
	if len(result.Tied) != 0 {
		t.Fatal("baseline already performs equally well")
	}
}
