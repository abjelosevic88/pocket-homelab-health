package server

import (
	"net/http"
	"strconv"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-health/internal/metrics"
	"github.com/abjelosevic88/pocket-homelab-health/internal/store"
)

// Listed fields only (docs/records.md in pocket-homelab-core): a reader that
// analyses, such as Pocket Insights, reads GET /api/v1/pocket/records under
// pocket:records and gets each record cut down to the fields listed here.
// The daily numbers per measurement (not every raw sample), workouts without
// their notes or route, nights without their notes, and goals. Never
// medications, symptoms, notes, routes or cycle tracking.

// records is the route's contract (its Offer and LinkAllows); the listing
// itself, which reads the store, is recordsRoute.
var records = &core.Records{
	Schema: "1",
	Meta: func(r *http.Request) (map[string]any, error) {
		// values are stored in the catalog's canonical (metric) units
		return map[string]any{"app": "pocket-health", "version": Version, "units": "metric"}, nil
	},
}

// recordsRoute is records with this server's kinds.
func (s *Server) recordsRoute() *core.Records {
	return &core.Records{
		Schema: records.Schema,
		Meta:   records.Meta,
		Kinds: []core.RecordKind{
			{Kind: "measurement", Fields: []string{"id", "metric", "name", "category", "date", "value", "value2", "min", "max", "n", "unit"}, List: s.recordMeasurements},
			{Kind: "workout", Fields: []string{"id", "kind", "name", "date", "start_at", "end_at", "duration_s", "distance_m", "energy_kcal", "total_kcal",
				"avg_hr", "max_hr", "elevation_m", "steps", "place", "source", "device", "effort", "plan_name", "habit_id", "created_at", "updated_at"}, List: s.recordWorkouts},
			{Kind: "sleep", Fields: []string{"id", "date", "start_at", "end_at", "in_bed_s", "asleep_s", "core_s", "deep_s", "rem_s", "awake_s", "source", "device"}, List: s.recordSleep},
			{Kind: "goal", Fields: []string{"id", "metric", "target", "direction", "period", "active", "created_at"}, List: s.recordGoals},
		},
	}
}

type measurementRecord struct {
	ID       string   `json:"id"`
	Metric   string   `json:"metric"`
	Name     string   `json:"name"`
	Category string   `json:"category"`
	Date     string   `json:"date"`
	Value    float64  `json:"value"`
	Value2   *float64 `json:"value2"`
	Min      *float64 `json:"min"`
	Max      *float64 `json:"max"`
	N        int      `json:"n"`
	Unit     string   `json:"unit"`
}

// recordMeasurements lists the person's daily number per measurement
// (id "<metric>:<date>"), cycle tracking left out.
func (s *Server) recordMeasurements(r *http.Request) (map[string]any, error) {
	rows, err := s.store.DB.QueryContext(r.Context(), `SELECT metric, date, value, value2, min, max, n FROM daily WHERE user_id = ?`, actorID(r.Context()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]any{}
	for rows.Next() {
		var m measurementRecord
		if err := rows.Scan(&m.Metric, &m.Date, &m.Value, &m.Value2, &m.Min, &m.Max, &m.N); err != nil {
			return nil, err
		}
		if metrics.Private(m.Metric) {
			continue
		}
		mt := metrics.Get(m.Metric)
		m.ID, m.Name, m.Category, m.Unit = m.Metric+":"+m.Date, mt.Name, string(mt.Category), mt.Unit
		out[m.ID] = m
	}
	return out, rows.Err()
}

func (s *Server) recordWorkouts(r *http.Request) (map[string]any, error) {
	ws, err := s.store.ListWorkouts(r.Context(), actorID(r.Context()), store.WorkoutFilter{})
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(ws))
	for _, w := range ws {
		out[strconv.FormatInt(w.ID, 10)] = w
	}
	return out, nil
}

func (s *Server) recordSleep(r *http.Request) (map[string]any, error) {
	ns, err := s.store.ListSleep(r.Context(), actorID(r.Context()), "", "", 0)
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(ns))
	for _, n := range ns {
		out[strconv.FormatInt(n.ID, 10)] = n
	}
	return out, nil
}

func (s *Server) recordGoals(r *http.Request) (map[string]any, error) {
	gs, err := s.store.ListGoals(r.Context(), actorID(r.Context()))
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(gs))
	for _, g := range gs {
		if metrics.Private(g.Metric) {
			continue
		}
		out[strconv.FormatInt(g.ID, 10)] = g
	}
	return out, nil
}
