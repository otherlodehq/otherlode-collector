package metrics

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func renderOne(c *Counter) string {
	var b strings.Builder
	c.render(&b)
	return b.String()
}

func TestCounter_RendersSeriesSortedWithLabels(t *testing.T) {
	c := newCounter("test_render_total", "Help text.", "payload", "reason")
	c.Inc("manifest", "b")
	c.Add(2, "deltas", "a")

	want := "# HELP test_render_total Help text.\n" +
		"# TYPE test_render_total counter\n" +
		"test_render_total{payload=\"deltas\",reason=\"a\"} 2\n" +
		"test_render_total{payload=\"manifest\",reason=\"b\"} 1\n"
	if got := renderOne(c); got != want {
		t.Fatalf("rendered output:\nwant:\n%s\ngot:\n%s", want, got)
	}
}

func TestCounter_NoLabels_RendersBareName(t *testing.T) {
	c := newCounter("test_bare_total", "Bare.")
	c.Inc()
	if got := renderOne(c); !strings.Contains(got, "test_bare_total 1\n") {
		t.Fatalf("bare counter not rendered:\n%s", got)
	}
}

func TestCounter_NoLabels_RendersZeroBeforeFirstIncrement(t *testing.T) {
	c := newCounter("test_zero_total", "Zero.")
	if got := renderOne(c); !strings.Contains(got, "test_zero_total 0\n") {
		t.Fatalf("label-less counter missing at 0:\n%s", got)
	}
}

func TestCounter_ValueOfUnseenSeries_DoesNotCreateIt(t *testing.T) {
	c := newCounter("test_value_total", "Value.", "k")
	c.Inc("seen")
	before := renderOne(c)
	if got := c.Value("unseen"); got != 0 {
		t.Fatalf("Value of unseen series = %d, want 0", got)
	}
	if after := renderOne(c); after != before {
		t.Fatalf("Value changed the output:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestCounter_EscapesLabelValues(t *testing.T) {
	c := newCounter("test_escape_total", "Escape.", "v")
	c.Inc("a\"b\\c\nd")
	if got := renderOne(c); !strings.Contains(got, `test_escape_total{v="a\"b\\c\nd"} 1`) {
		t.Fatalf("label value not escaped:\n%s", got)
	}
}

func TestCounter_WrongLabelCount_Panics(t *testing.T) {
	c := newCounter("test_arity_total", "Arity.", "one")
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic for the wrong number of label values")
		}
	}()
	c.Inc()
}

func TestNewCounter_DuplicateName_Panics(t *testing.T) {
	name := fmt.Sprintf("test_dup_%d_total", time.Now().UnixNano())
	NewCounter(name, "Dup.")
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic for a duplicate counter name")
		}
	}()
	NewCounter(name, "Dup.")
}

func TestRender_IncludesRegisteredCounters(t *testing.T) {
	name := fmt.Sprintf("test_registered_%d_total", time.Now().UnixNano())
	c := NewCounter(name, "Registered.", "k")
	c.Inc("v")
	if got := Render(); !strings.Contains(got, name+`{k="v"} 1`+"\n") {
		t.Fatalf("registered counter missing from Render output:\n%s", got)
	}
}

func TestHandler_ServesTextFormat(t *testing.T) {
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("content-type = %q, want text/plain", ct)
	}
	if !strings.Contains(rec.Body.String(), "# TYPE otherlode_collector_ingest_accepted_total counter") {
		t.Fatalf("body missing the collector's own counters:\n%s", rec.Body.String())
	}
}

func TestCounterNames(t *testing.T) {
	var got []string
	for line := range strings.Lines(Render()) {
		if rest, ok := strings.CutPrefix(line, "# TYPE otherlode_"); ok {
			got = append(got, "otherlode_"+strings.Fields(rest)[0])
		}
	}
	want := []string{
		"otherlode_collector_auth_rejected_total",
		"otherlode_collector_environment_mismatch_total",
		"otherlode_collector_fields_stripped_total",
		"otherlode_collector_forward_delivered_total",
		"otherlode_collector_forward_failed_total",
		"otherlode_collector_forward_notices_total",
		"otherlode_collector_ingest_accepted_total",
		"otherlode_collector_ingest_rejected_total",
		"otherlode_collector_namespace_mismatch_total",
		"otherlode_collector_rate_limited_total",
		"otherlode_collector_redacted_case_keys_total",
		"otherlode_collector_redacted_literals_total",
		"otherlode_collector_token_reload_failures_total",
	}
	if !slices.Equal(got, want) {
		t.Errorf("counter names = %q, want %q", got, want)
	}
}
