package simulator

import (
	"testing"

	"github.com/routeproof/server/internal/model"
)

func TestValidateParamsRejectsOversizedFleet(t *testing.T) {
	params := model.ScenarioParams{BusCount: 100001, DurationS: 3600}
	if err := ValidateParams(params); err == nil {
		t.Fatal("expected oversized bus_count to be rejected")
	}
}

func TestValidateParamsRejectsLongDuration(t *testing.T) {
	params := model.ScenarioParams{BusCount: 100, DurationS: 999999}
	if err := ValidateParams(params); err == nil {
		t.Fatal("expected oversized duration_s to be rejected")
	}
}

func TestValidateParamsAcceptsDemoValues(t *testing.T) {
	params := model.ScenarioParams{
		BusCount:  100,
		DurationS: 7200,
		Events:    []string{"deviation", "gps_loss", "outlier", "delay"},
	}
	if err := ValidateParams(params); err != nil {
		t.Fatalf("demo values must be accepted: %v", err)
	}
}
