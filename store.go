package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Alert is one entry of the Alertmanager webhook "alerts" array.
type Alert struct {
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    string            `json:"startsAt"`
	EndsAt      string            `json:"endsAt"`
	Fingerprint string            `json:"fingerprint"`
}

// Payload is the Alertmanager webhook body (version 4).
// Alerts is a pointer so a missing "alerts" field can be told apart from an empty one.
type Payload struct {
	Version  string   `json:"version"`
	Status   string   `json:"status"`
	Receiver string   `json:"receiver"`
	Alerts   *[]Alert `json:"alerts"`
}

// ActiveAlert is what we keep in memory and return from the API.
type ActiveAlert struct {
	Fingerprint string `json:"fingerprint"`
	Alertname   string `json:"alertname"`
	Severity    string `json:"severity"`
	// Affected holds the labels that say what is affected (instance, job,
	// service, ...). It is all labels except alertname and severity.
	Affected    map[string]string `json:"affected"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations,omitempty"`
	StartsAt    time.Time         `json:"startsAt"`
	Duration    string            `json:"duration"`
}

// Summary is returned by GET /summary.
type Summary struct {
	TotalFiring      int            `json:"total_firing"`
	FiringBySeverity map[string]int `json:"firing_by_severity"`
	LongestFiring    *ActiveAlert   `json:"longest_firing"`
}

// change is one validated alert, ready to be applied to the store.
type change struct {
	key      string
	resolved bool
	alert    ActiveAlert
}

const noSeverity = "none"

// validate checks the whole payload and returns either the changes to apply
// or a list of errors that point at the offending field.
func validate(p Payload) ([]change, []string) {
	var errs []string
	if p.Alerts == nil {
		return nil, []string{"alerts: missing"}
	}
	changes := make([]change, 0, len(*p.Alerts))
	for i, a := range *p.Alerts {
		path := fmt.Sprintf("alerts[%d]", i)
		ok := true

		if a.Status != "firing" && a.Status != "resolved" {
			errs = append(errs, fmt.Sprintf("%s.status: expected \"firing\" or \"resolved\", got %q", path, a.Status))
			ok = false
		}
		name := a.Labels["alertname"]
		if strings.TrimSpace(name) == "" {
			errs = append(errs, fmt.Sprintf("%s.labels.alertname: missing", path))
			ok = false
		}
		startsAt, err := time.Parse(time.RFC3339, a.StartsAt)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s.startsAt: invalid RFC3339 time %q", path, a.StartsAt))
			ok = false
		}
		if !ok {
			continue
		}

		key := a.Fingerprint
		if key == "" {
			key = labelHash(a.Labels)
		}
		sev := a.Labels["severity"]
		if sev == "" {
			sev = noSeverity
		}
		changes = append(changes, change{
			key:      key,
			resolved: a.Status == "resolved",
			alert: ActiveAlert{
				Fingerprint: key,
				Alertname:   name,
				Severity:    sev,
				Affected:    affectedLabels(a.Labels),
				Labels:      a.Labels,
				Annotations: a.Annotations,
				StartsAt:    startsAt.UTC(),
			},
		})
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return changes, nil
}

// affectedLabels returns every label except alertname and severity,
// because those describe the alert itself and not the affected target.
func affectedLabels(labels map[string]string) map[string]string {
	out := make(map[string]string, len(labels))
	for k, v := range labels {
		if k == "alertname" || k == "severity" {
			continue
		}
		out[k] = v
	}
	return out
}

// labelHash builds a stable key from the labels when no fingerprint is sent.
func labelHash(labels map[string]string) string {
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		fmt.Fprintf(h, "%s=%s\n", k, labels[k])
	}
	return "lbl-" + hex.EncodeToString(h.Sum(nil))[:16]
}

// Store holds the currently firing alerts in memory.
type Store struct {
	mu     sync.RWMutex
	alerts map[string]ActiveAlert
	now    func() time.Time
}

func NewStore() *Store {
	return &Store{alerts: map[string]ActiveAlert{}, now: time.Now}
}

// Apply writes all changes under one lock, so a payload is applied as a whole.
func (s *Store) Apply(changes []change) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range changes {
		if c.resolved {
			delete(s.alerts, c.key)
		} else {
			s.alerts[c.key] = c.alert
		}
	}
}

// List returns firing alerts, optionally filtered by severity,
// sorted by severity (critical first) and then by age (oldest first).
func (s *Store) List(severity string) []ActiveAlert {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := s.now()
	out := make([]ActiveAlert, 0, len(s.alerts))
	for _, a := range s.alerts {
		if severity != "" && a.Severity != severity {
			continue
		}
		a.Duration = formatDuration(now.Sub(a.StartsAt))
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := severityRank(out[i].Severity), severityRank(out[j].Severity)
		if ri != rj {
			return ri < rj
		}
		if !out[i].StartsAt.Equal(out[j].StartsAt) {
			return out[i].StartsAt.Before(out[j].StartsAt)
		}
		return out[i].Fingerprint < out[j].Fingerprint
	})
	return out
}

// Summary counts firing alerts per severity and finds the oldest one.
func (s *Store) Summary() Summary {
	all := s.List("")
	sum := Summary{TotalFiring: len(all), FiringBySeverity: map[string]int{}}
	for i, a := range all {
		sum.FiringBySeverity[a.Severity]++
		if sum.LongestFiring == nil || a.StartsAt.Before(sum.LongestFiring.StartsAt) {
			sum.LongestFiring = &all[i]
		}
	}
	return sum
}

func severityRank(s string) int {
	switch s {
	case "critical":
		return 0
	case "warning":
		return 1
	case "info":
		return 2
	default:
		return 3
	}
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	d = d.Truncate(time.Minute)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h >= 24 {
		return fmt.Sprintf("%dd%dh%dm", h/24, h%24, m)
	}
	return fmt.Sprintf("%dh%dm", h, m)
}
