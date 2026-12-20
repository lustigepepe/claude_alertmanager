package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func loadPayload(t *testing.T, file string) Payload {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var p Payload
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func newTestStore() *Store {
	s := NewStore()
	s.now = func() time.Time { return time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC) }
	return s
}

func apply(t *testing.T, s *Store, file string) {
	t.Helper()
	changes, errs := validate(loadPayload(t, file))
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	s.Apply(changes)
}

func TestFiringThenResolved(t *testing.T) {
	s := newTestStore()
	apply(t, s, "sample-firing.json")
	if got := len(s.List("")); got != 4 {
		t.Fatalf("want 4 firing, got %d", got)
	}
	apply(t, s, "sample-resolved.json")
	for _, a := range s.List("") {
		if a.Alertname == "DiskFull" {
			t.Fatal("DiskFull should be resolved")
		}
	}
	if got := len(s.List("")); got != 3 {
		t.Fatalf("want 3 firing, got %d", got)
	}
}

func TestInvalidPayloadLeavesStateUnchanged(t *testing.T) {
	s := newTestStore()
	apply(t, s, "sample-firing.json")

	changes, errs := validate(loadPayload(t, "sample-invalid.json"))
	if changes != nil {
		t.Fatal("invalid payload must not produce changes")
	}
	want := []string{
		`alerts[1].status: expected "firing" or "resolved", got "fire"`,
		`alerts[1].labels.alertname: missing`,
		`alerts[1].startsAt: invalid RFC3339 time "yesterday"`,
	}
	if strings.Join(errs, "\n") != strings.Join(want, "\n") {
		t.Fatalf("errors:\n%s\nwant:\n%s", strings.Join(errs, "\n"), strings.Join(want, "\n"))
	}
	if got := len(s.List("")); got != 4 {
		t.Fatalf("state changed: want 4, got %d", got)
	}
}

func TestMissingAlertsArray(t *testing.T) {
	_, errs := validate(Payload{Version: "4"})
	if len(errs) != 1 || errs[0] != "alerts: missing" {
		t.Fatalf("got %v", errs)
	}
}

func TestSortFilterAndSummary(t *testing.T) {
	s := newTestStore()
	apply(t, s, "sample-firing.json")

	var order []string
	for _, a := range s.List("") {
		order = append(order, a.Severity)
	}
	if strings.Join(order, ",") != "critical,warning,info,none" {
		t.Fatalf("bad order: %v", order)
	}

	crit := s.List("critical")
	if len(crit) != 1 || crit[0].Alertname != "DiskFull" || crit[0].Duration != "9h50m" {
		t.Fatalf("bad filter result: %+v", crit)
	}

	sum := s.Summary()
	if sum.TotalFiring != 4 || sum.FiringBySeverity["none"] != 1 {
		t.Fatalf("bad summary: %+v", sum)
	}
	if sum.LongestFiring == nil || sum.LongestFiring.Alertname != "DiskFull" {
		t.Fatalf("bad longest: %+v", sum.LongestFiring)
	}
}

func TestAffectedLabels(t *testing.T) {
	s := newTestStore()
	apply(t, s, "sample-firing.json")

	a := s.List("critical")[0]
	want := map[string]string{
		"instance":   "db-1:9100",
		"job":        "node",
		"mountpoint": "/var/lib/postgresql",
		"env":        "prod",
	}
	if len(a.Affected) != len(want) {
		t.Fatalf("affected: got %v, want %v", a.Affected, want)
	}
	for k, v := range want {
		if a.Affected[k] != v {
			t.Fatalf("affected[%s]: got %q, want %q", k, a.Affected[k], v)
		}
	}
	if _, ok := a.Affected["alertname"]; ok {
		t.Fatal("alertname must not be in affected")
	}
	if _, ok := a.Affected["severity"]; ok {
		t.Fatal("severity must not be in affected")
	}
	if a.Labels["severity"] != "critical" {
		t.Fatal("full labels must stay unchanged")
	}
}

func TestFingerprintFallback(t *testing.T) {
	labels := map[string]string{"alertname": "X", "instance": "a"}
	p := Payload{Alerts: &[]Alert{{Status: "firing", Labels: labels, StartsAt: "2026-12-19T07:00:00Z"}}}
	changes, errs := validate(p)
	if len(errs) > 0 || !strings.HasPrefix(changes[0].key, "lbl-") {
		t.Fatalf("got %v %v", changes, errs)
	}
	if changes[0].key != labelHash(map[string]string{"instance": "a", "alertname": "X"}) {
		t.Fatal("label hash must not depend on map order")
	}
}
