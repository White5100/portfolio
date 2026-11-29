package model

import "time"

// Route is a planned bus route with stops and a schedule.
type Route struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Direction     string         `json:"direction,omitempty"` // forward | reverse | loop
	Geometry      [][2]float64   `json:"geometry"`            // [lon, lat]
	Stops         []Stop         `json:"stops"`
	Schedule      []Schedule     `json:"schedule"`
	ControlPoints []ControlPoint `json:"control_points,omitempty"`
}

// ControlPoint is a user-defined checkpoint that a trip must pass within its
// scheduled window. It is an acceptance criterion, not a passenger stop.
type ControlPoint struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Lon              float64 `json:"lon"`
	Lat              float64 `json:"lat"`
	Seq              int     `json:"seq"`
	ScheduledOffsetS int     `json:"scheduled_offset_s"`
}

type Stop struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Lon              float64 `json:"lon"`
	Lat              float64 `json:"lat"`
	Seq              int     `json:"seq"`
	ScheduledOffsetS int     `json:"scheduled_offset_s"`
}

type Schedule struct {
	TripID    string `json:"trip_id"`
	Direction string `json:"direction"`
	StartTime string `json:"start_time"`
	IntervalS int    `json:"interval_s"`
}

// ScenarioParams is the user request for a simulation.
type ScenarioParams struct {
	Name            string         `json:"name"`
	BusCount        int            `json:"bus_count"`
	BusCounts       map[string]int `json:"bus_counts,omitempty"`
	RouteIDs        []string       `json:"route_ids"`
	Events          []string       `json:"events"`
	IncidentCount   int            `json:"incident_count,omitempty"`
	Seed            int64          `json:"seed"`
	DurationS       int            `json:"duration_s"`
	DeviationM      float64        `json:"deviation_m,omitempty"`
	DeviationS      int            `json:"deviation_s,omitempty"`
	GPSIntervalS    int            `json:"gps_interval_s,omitempty"`
	GPSIntervalMinS int            `json:"gps_interval_min_s,omitempty"`
	GPSIntervalMaxS int            `json:"gps_interval_max_s,omitempty"`
	GPSLossS        int            `json:"gps_loss_s,omitempty"`
	OutlierM        float64        `json:"outlier_m,omitempty"`
	DelayS          int            `json:"delay_s,omitempty"`
	GPSDropPct      float64        `json:"gps_drop_pct,omitempty"`
}

type Scenario struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Params      ScenarioParams `json:"params"`
	Seed        int64          `json:"seed"`
	Status      string         `json:"status"`
	GroundTruth []Event        `json:"ground_truth"`
	CreatedAt   time.Time      `json:"created_at"`
}

// Point is one GPS observation.
type Point struct {
	VehicleID string    `json:"vehicle_id"`
	TripID    string    `json:"trip_id,omitempty"`
	RouteID   string    `json:"route_id,omitempty"`
	TS        time.Time `json:"ts"`
	Lat       float64   `json:"lat"`
	Lon       float64   `json:"lon"`
	SpeedKMH  float64   `json:"speed_kmh"`
	Course    float64   `json:"course"`
	Outlier   bool      `json:"outlier,omitempty"`
}

type Event struct {
	Type         string         `json:"type"`
	VehicleID    string         `json:"vehicle_id"`
	TripID       string         `json:"trip_id,omitempty"`
	StartTS      time.Time      `json:"start_ts"`
	EndTS        time.Time      `json:"end_ts"`
	DurationS    int            `json:"duration_s"`
	MaxDistanceM float64        `json:"max_distance_m"`
	Cause        string         `json:"cause,omitempty"`
	Segment      map[string]any `json:"segment,omitempty"`
	Severity     string         `json:"severity"`
	GroundTruth  bool           `json:"ground_truth"`
	VisualOnly   bool           `json:"visual_only,omitempty"`
	Detected     bool           `json:"detected"`
	Explanation  string         `json:"explanation"`
	Evidence     map[string]any `json:"evidence,omitempty"`
}

type TripMetrics struct {
	StopsPassedPct float64 `json:"stops_passed_pct"`
	StopsPassed    int     `json:"stops_passed"`
	StopsTotal     int     `json:"stops_total"`
	StopsInTime    int     `json:"stops_in_time"`
	AvgDelayS      float64 `json:"avg_delay_s"`
	MaxDeviationM  float64 `json:"max_deviation_m"`
	EventsCount    int     `json:"events_count"`
	OnTimePct      float64 `json:"on_time_pct"`
}

// RuleCheck explains one acceptance criterion: what the threshold was, what
// the trip actually did, and why it did or did not pass. The UI shows this
// instead of a bare pass/fail, so the verdict stays explainable.
type RuleCheck struct {
	Enabled    bool     `json:"enabled"`
	Applicable bool     `json:"applicable"`
	OK         bool     `json:"ok"`
	Threshold  float64  `json:"threshold,omitempty"`
	Actual     float64  `json:"actual,omitempty"`
	Passed     int      `json:"passed,omitempty"`
	Total      int      `json:"total,omitempty"`
	InTime     int      `json:"in_time,omitempty"`
	Violations []string `json:"violations,omitempty"`
}

// VerdictRules is the full rule set applied to a trip. Deviation is always a
// hard fail; control points and stops are combined with the configured mode.
type VerdictRules struct {
	Combine             string    `json:"combine"`
	EarlyToleranceS     int       `json:"early_tolerance_s"`
	LateToleranceS      int       `json:"late_tolerance_s"`
	StopRadiusM         float64   `json:"stop_radius_m"`
	ControlPointRadiusM float64   `json:"control_point_radius_m"`
	Deviation           RuleCheck `json:"deviation"`
	ControlPoints       RuleCheck `json:"control_points"`
	Stops               RuleCheck `json:"stops"`
}

type Trip struct {
	ID             string        `json:"id"`
	ScenarioID     string        `json:"scenario_id"`
	RouteID        string        `json:"route_id"`
	VehicleID      string        `json:"vehicle_id"`
	ScheduledStart time.Time     `json:"scheduled_start"`
	ActualStart    time.Time     `json:"actual_start"`
	ActualEnd      time.Time     `json:"actual_end"`
	Verdict        string        `json:"verdict"`
	Reasons        []string      `json:"reasons"`
	Metrics        TripMetrics   `json:"metrics"`
	Rules          *VerdictRules `json:"rules,omitempty"`
	Events         []Event       `json:"events,omitempty"`
}

type Quality struct {
	ScenarioID     string  `json:"scenario_id"`
	Precision      float64 `json:"precision"`
	Recall         float64 `json:"recall"`
	F1             float64 `json:"f1"`
	Matched        int     `json:"matched"`
	Missed         int     `json:"missed"`
	FalsePositives int     `json:"false_positives"`
	GroundTruth    int     `json:"ground_truth"`
	Detected       int     `json:"detected"`
}

type ScenarioState struct {
	ScenarioID string    `json:"scenario_id"`
	Status     string    `json:"status"`
	TS         time.Time `json:"ts"`
	Buses      []Point   `json:"buses"`
}
