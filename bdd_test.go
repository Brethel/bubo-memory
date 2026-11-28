//go:build bdd

package bubo_test

import (
	"testing"

	"github.com/cucumber/godog"
)

func InitializeScenario(ctx *godog.ScenarioContext) {
	registerBankSteps(ctx)
	registerObservabilitySteps(ctx)
	registerTransportSteps(ctx)
	registerRetainSteps(ctx)
	registerLLMSteps(ctx)
	registerConsolidationSteps(ctx)
	registerRecallSteps(ctx)
	registerReflectSteps(ctx)
}

func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{
		Name:                "bubo",
		ScenarioInitializer: InitializeScenario,
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"features"},
			Strict:   true,
			Tags:     "@slice1,@slice2,@slice3,@slice4,@slice5,@slice6,@slice7,@slice8,@slice9",
			TestingT: t,
		},
	}
	if status := suite.Run(); status != 0 {
		t.Fatalf("godog suite failed with status %d", status)
	}
}
