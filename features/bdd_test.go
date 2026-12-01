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
	registerMCPSteps(ctx)
	registerHindsightSteps(ctx)
	registerPagesSteps(ctx)
}

func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{
		Name:                "bubo",
		ScenarioInitializer: InitializeScenario,
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"."},
			Strict:   true,
			TestingT: t,
		},
	}
	if status := suite.Run(); status != 0 {
		t.Fatalf("godog suite failed with status %d", status)
	}
}
