package quota

import (
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbe(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer login" || r.Header.Get("anthropic-beta") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		h := w.Header()
		h.Set("anthropic-ratelimit-unified-7d-utilization", "0.18")
		h.Set("anthropic-ratelimit-unified-7d-reset", "1797980400")
		if status == http.StatusTooManyRequests {
			h.Set("anthropic-ratelimit-unified-status", "rejected")
			h.Set("anthropic-ratelimit-unified-5h-utilization", "1.0")
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	probeURL = srv.URL

	l, err := Probe("login")
	if err != nil || len(l.Windows) != 1 || l.Windows[0].Name != "week" || l.Windows[0].Used != 0.18 ||
		l.Windows[0].Reset.Unix() != 1797980400 || l.AtLimit {
		t.Fatalf("an account with only a weekly limit (Ultra): %+v %v", l, err)
	}
	status = http.StatusTooManyRequests
	if l, err := Probe("login"); err != nil || !l.AtLimit || len(l.Windows) != 2 || l.Windows[0].Name != "5h" {
		t.Fatalf("an account at its limit still has its limits read: %+v %v", l, err)
	}
	if _, err := Probe("refused"); err == nil {
		t.Fatal("a refused token must be an error")
	}
}

func TestUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer login" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		// as Anthropic answers a Max account: the 5h, the weekly and Fable's weekly limit, and one this doesn't know
		w.Write([]byte(`{"five_hour":{"utilization":10.0},"limits":[
			{"kind":"session","percent":10,"percent_precise":9.3,"resets_at":"2026-12-21T05:30:00+00:00","scope":null},
			{"kind":"weekly_all","percent":19,"percent_precise":18.2,"resets_at":"2026-12-22T09:00:00+00:00","scope":null},
			{"kind":"weekly_scoped","percent":100,"percent_precise":100,"resets_at":"2026-12-22T09:00:00+00:00",
			 "scope":{"model":{"id":null,"display_name":"Fable"},"surface":null}},
			{"kind":"monthly_new","percent_precise":5}]}`))
	}))
	defer srv.Close()
	usageURL = srv.URL

	l, err := Usage("login")
	if err != nil || len(l.Windows) != 3 || !l.AtLimit {
		t.Fatalf("Usage: %+v %v", l, err)
	}
	for i, want := range []struct {
		name string
		used float64
	}{{"5h", 0.093}, {"week", 0.182}, {"Fable", 1}} {
		if w := l.Windows[i]; w.Name != want.name || math.Abs(w.Used-want.used) > 1e-9 || w.Reset.IsZero() {
			t.Errorf("window %d: %+v, want %s %v", i, w, want.name, want.used)
		}
	}
	if _, err := Usage("setup-token"); err == nil {
		t.Fatal("a refused token must be an error")
	}
}
