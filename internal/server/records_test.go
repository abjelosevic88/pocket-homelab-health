package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-health/internal/config"
	"github.com/abjelosevic88/pocket-homelab-health/internal/store"
)

// recordsLinks starts Health behind a fake Core whose pcx_<who>_<records|export>
// tokens are links acting for alice@ or bob@ with pocket:records or move:export.
func recordsLinks(t *testing.T) *app {
	t.Helper()
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v1/auth/introspect" {
			io.WriteString(w, `{}`)
			return
		}
		var in struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		parts := strings.SplitN(strings.TrimPrefix(in.Token, "pcx_"), "_", 2)
		if len(parts) != 2 {
			io.WriteString(w, `{"active":false}`)
			return
		}
		scope := map[string]string{"records": core.ScopeRecords, "export": core.ScopeMoveExport}[parts[1]]
		email := parts[0] + "@example.com"
		fmt.Fprintf(w, `{"active":true,"kind":"delegated","scope":%q,"audience":"health","user":{"id":1,"sub":%q,"email":%q,"name":%q,"role":"member"},"app":{"id":9,"slug":"insights","name":"Pocket Insights"}}`, scope, email, email, parts[0])
	}))
	t.Cleanup(coreSrv.Close)
	return newApp(t, func(c *config.Config) { c.CoreURL = coreSrv.URL })
}

const recordsSecret = "PRIVATE-TEXT-never-sent"

// seedRecords gives Alice a filled-in demo history (every listed field set)
// and Bob his own, with notes, a route, a medicine, a symptom and cycle
// tracking that must never be listed.
func seedRecords(t *testing.T, a *app) {
	t.Helper()
	ctx := context.Background()
	st := a.st
	f := func(v float64) *float64 { return &v }
	for _, who := range []string{"Alice", "Bob"} {
		uid := a.ids[who]
		day := "2026-11-20"
		if who == "Bob" {
			day = "2026-11-21"
		}
		samples := []store.Sample{
			{Metric: "steps", StartAt: day + "T08:00:00Z", EndAt: day + "T20:00:00Z", Value: 9123, Unit: "count", Source: "demo", Device: "Watch", Note: recordsSecret},
			{Metric: "heart_rate", StartAt: day + "T09:00:00Z", EndAt: day + "T09:00:00Z", Value: 71, ValueMin: f(52), ValueMax: f(140), Unit: "bpm", Source: "demo"},
			{Metric: "blood_pressure", StartAt: day + "T07:30:00Z", EndAt: day + "T07:30:00Z", Value: 121, Value2: f(79), Unit: "mmHg", Source: "demo"},
			{Metric: "menstrual_flow", StartAt: day + "T07:00:00Z", EndAt: day + "T07:00:00Z", Value: 2, Unit: "0–3", Source: "demo"},
		}
		if who == "Bob" {
			samples = samples[:1]
		}
		_, touched, err := st.UpsertSamples(ctx, uid, samples)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Rollup(ctx, uid, touched, ""); err != nil {
			t.Fatal(err)
		}
		_, ids, err := st.UpsertWorkouts(ctx, uid, []store.Workout{{Kind: "running", Name: "Morning run", StartAt: day + "T07:00:00Z", EndAt: day + "T07:35:00Z",
			DistanceM: 5200, EnergyKcal: 310, TotalKcal: 380, AvgHR: 151, MaxHR: 171, ElevationM: 42, Steps: 5400, Place: "Sarajevo", Source: "demo", Device: "Watch",
			Effort: f(6), PlanID: "p1", PlanName: "Easy 5k", Notes: recordsSecret, Route: [][4]float64{{43.8563, 18.4131, 520, 0}, {43.8571, 18.4142, 522, 60}}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetWorkoutHabit(ctx, uid, ids[0], 3, ""); err != nil {
			t.Fatal(err)
		}
		if _, _, err := st.UpsertSleep(ctx, uid, []store.SleepSession{{StartAt: store.AddDays(day, -1) + "T23:10:00Z", EndAt: day + "T06:40:00Z",
			CoreS: 15480, DeepS: 3960, RemS: 5040, AwakeS: 2520, Source: "demo", Device: "Watch", Note: recordsSecret}}); err != nil {
			t.Fatal(err)
		}
		for _, g := range []*store.Goal{{Metric: "steps", Target: 8000, Active: true}, {Metric: "menstrual_flow", Target: 1, Active: true}} {
			if err := st.UpsertGoal(ctx, uid, g); err != nil {
				t.Fatal(err)
			}
		}
		if err := st.CreateMedication(ctx, uid, &store.Medication{Name: recordsSecret, Dose: "1 tablet", Times: "08:00", Active: true, Notes: recordsSecret}); err != nil {
			t.Fatal(err)
		}
		if err := st.CreateSymptom(ctx, uid, &store.Symptom{Name: recordsSecret, Severity: 2, At: day + "T10:00:00Z", Note: recordsSecret}); err != nil {
			t.Fatal(err)
		}
	}
}

// The contract: pocket:records lists Alice's daily numbers, workouts, nights
// and goals, cut down to the listed fields, and nothing private.
func TestRecordsContract(t *testing.T) {
	a := recordsLinks(t)
	seedRecords(t, a)
	code, body := a.raw("pcx_alice_records", "GET", core.RecordsPath, nil)
	if code != 200 {
		t.Fatalf("records → %d %s", code, body)
	}
	if path := os.Getenv("WRITE_FIXTURE"); path != "" {
		if err := os.WriteFile(path, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out core.RecordList
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	if out.Format != "pocket-records/1" || !out.Filtered || out.Meta["schema_version"] != "1" || out.Meta["app"] != "pocket-health" {
		t.Fatalf("answer: %+v", out.Meta)
	}
	contract := a.s.recordsRoute().Contract()
	seen := map[string]map[string]bool{}
	ids := map[string][]string{}
	for _, c := range out.Changes {
		if seen[c.Kind] == nil {
			seen[c.Kind] = map[string]bool{}
		}
		for _, p := range core.RecordPaths(c.Record) {
			seen[c.Kind][p] = true
			if !slices.Contains(contract[c.Kind], p) {
				t.Errorf("%s %s: %s is not listed", c.Kind, c.ID, p)
			}
		}
		ids[c.Kind] = append(ids[c.Kind], c.ID)
	}
	for kind, fields := range contract {
		for _, f := range fields {
			if !seen[kind][f] {
				t.Errorf("%s: listed field %s is in no record", kind, f)
			}
		}
	}
	// Alice's only (Bob's day is 2026-11-21); cycle tracking is left out
	goals, _ := a.st.ListGoals(context.Background(), a.ids["Alice"])
	var wantGoals []string
	for _, g := range goals {
		if g.Metric != "menstrual_flow" {
			wantGoals = append(wantGoals, fmt.Sprint(g.ID))
		}
	}
	want := map[string]string{"workout": "1", "sleep": "1", "goal": strings.Join(wantGoals, ",")}
	for k, w := range want {
		if got := strings.Join(ids[k], ","); got != w {
			t.Errorf("%s ids %s, want %s", k, got, w)
		}
	}
	if !slices.Contains(ids["measurement"], "steps:2026-11-20") || !slices.Contains(ids["measurement"], "blood_pressure:2026-11-20") {
		t.Errorf("measurements %v", ids["measurement"])
	}
	for _, bad := range []string{recordsSecret, "2026-11-21", "menstrual", "43.85", "18.41", "1 tablet", "Bob", "bob@"} {
		if strings.Contains(string(body), bad) {
			t.Errorf("the answer holds %q: %s", bad, body)
		}
	}
	if s := string(body); !strings.Contains(s, `"place":"Sarajevo"`) || !strings.Contains(s, `"value2":79`) {
		t.Errorf("answer: %s", s)
	}
}

// pocket:records reaches the records route and nothing else; move:export
// does not reach it.
func TestRecordsLinkScopes(t *testing.T) {
	a := recordsLinks(t)
	for _, c := range []struct {
		tok, method, path string
		want              int
	}{
		{"pcx_bob_records", "GET", core.RecordsPath, 200},
		{"pcx_bob_records", "POST", core.RecordsPath, 405},
		{"pcx_bob_records", "GET", "/api/v1/export.json", 403},
		{"pcx_bob_records", "GET", core.PortablePath, 403},
		{"pcx_bob_records", "GET", "/api/v1/workouts", 403},
		{"pcx_bob_records", "GET", "/api/v1/medications", 403},
		{"pcx_bob_records", "GET", "/api/v1/settings", 403},
		{"pcx_bob_export", "GET", core.RecordsPath, 403},
		{"pcx_bob_export", "GET", "/api/v1/export.json", 200},
	} {
		if code, body := a.raw(c.tok, c.method, c.path, nil); code != c.want {
			t.Errorf("%s %s %s → %d, want %d (%s)", c.tok, c.method, c.path, code, c.want, body)
		}
	}
}
