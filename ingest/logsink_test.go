package ingest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	otherlodepb "buf.build/gen/go/otherlode/otherlode/protocolbuffers/go/otherlode/v1"

	"github.com/otherlodehq/otherlode-collector/ingest"
)

func TestLogSink_LogsTheTestRunFlagAndAgentVersion(t *testing.T) {
	var buf bytes.Buffer
	sink := ingest.NewLogSink(slog.New(slog.NewJSONHandler(&buf, nil)))
	resource := &otherlodepb.ResourceAttributes{ServiceName: "svc", ServiceInstanceId: "unit-tests", RunId: "run-1", TestRun: true, AgentVersion: "1.2.3"}
	ctx := context.Background()

	if _, err := sink.AcceptDeltaBatch(ctx, &otherlodepb.DeltaBatch{Resource: resource}); err != nil {
		t.Fatalf("accept delta batch: %v", err)
	}
	if _, err := sink.AcceptManifest(ctx, &otherlodepb.ProbeManifest{Resource: resource}); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}
	if _, err := sink.AcceptStaticBaseline(ctx, &otherlodepb.StaticBaseline{Resource: resource}); err != nil {
		t.Fatalf("accept static baseline: %v", err)
	}

	if _, err := sink.AcceptClassListing(ctx, &otherlodepb.ClassListing{Resource: resource}); err != nil {
		t.Fatalf("accept class listing: %v", err)
	}

	lines := bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n"))
	if len(lines) != 4 {
		t.Fatalf("logged %d lines, want 4: %s", len(lines), buf.String())
	}
	for _, line := range lines {
		var record map[string]any
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatalf("decode log line %s: %v", line, err)
		}
		if record["test_run"] != true {
			t.Errorf("log line %s has test_run %v, want true", line, record["test_run"])
		}
		if record["agent_version"] != "1.2.3" {
			t.Errorf("log line %s has agent_version %v, want 1.2.3", line, record["agent_version"])
		}
	}
}

func TestLogSink_LogsTheFrameworkMarkerCount(t *testing.T) {
	var buf bytes.Buffer
	sink := ingest.NewLogSink(slog.New(slog.NewJSONHandler(&buf, nil)))
	manifest := &otherlodepb.ProbeManifest{
		Resource:         &otherlodepb.ResourceAttributes{ServiceName: "checkout"},
		FrameworkMarkers: []*otherlodepb.FrameworkMarker{{Id: "grpc-server"}, {Id: "armeria-server"}},
	}

	if _, err := sink.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("decode log line %q: %v", buf.String(), err)
	}
	if line["framework_markers"] != float64(2) {
		t.Errorf("framework_markers = %v, want 2", line["framework_markers"])
	}
}

func TestLogSink_LogsTheFailedClassCount(t *testing.T) {
	var buf bytes.Buffer
	sink := ingest.NewLogSink(slog.New(slog.NewJSONHandler(&buf, nil)))
	manifest := &otherlodepb.ProbeManifest{
		Resource:      &otherlodepb.ResourceAttributes{ServiceName: "svc", ServiceInstanceId: "i1", RunId: "run-1"},
		FailedClasses: []*otherlodepb.FailedClass{{ClassName: "com.example.A"}, {ClassName: "com.example.B"}},
	}

	if _, err := sink.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record); err != nil {
		t.Fatalf("decode log line %s: %v", buf.String(), err)
	}
	if record["failed_classes"] != float64(2) {
		t.Errorf("log line %s has failed_classes %v, want 2", buf.String(), record["failed_classes"])
	}
}

func TestLogSink_LogsCountsPendingSinceOnlyWhenSet(t *testing.T) {
	resource := &otherlodepb.ResourceAttributes{ServiceName: "svc", ServiceInstanceId: "i1", RunId: "run-1"}
	ctx := context.Background()
	const since = int64(1700000000000)

	record := func(t *testing.T, accept func(*ingest.LogSink) ([]ingest.Notice, error)) map[string]any {
		t.Helper()
		var buf bytes.Buffer
		sink := ingest.NewLogSink(slog.New(slog.NewJSONHandler(&buf, nil)))
		if _, err := accept(sink); err != nil {
			t.Fatalf("accept: %v", err)
		}
		var rec map[string]any
		if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &rec); err != nil {
			t.Fatalf("decode log line %s: %v", buf.String(), err)
		}
		return rec
	}

	cases := []struct {
		name   string
		accept func(pending int64) func(*ingest.LogSink) ([]ingest.Notice, error)
	}{
		{"delta batch", func(pending int64) func(*ingest.LogSink) ([]ingest.Notice, error) {
			return func(s *ingest.LogSink) ([]ingest.Notice, error) {
				return s.AcceptDeltaBatch(ctx, &otherlodepb.DeltaBatch{Resource: resource, CountsPendingSince: pending})
			}
		}},
		{"manifest", func(pending int64) func(*ingest.LogSink) ([]ingest.Notice, error) {
			return func(s *ingest.LogSink) ([]ingest.Notice, error) {
				return s.AcceptManifest(ctx, &otherlodepb.ProbeManifest{Resource: resource, CountsPendingSince: pending})
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := record(t, c.accept(since))["counts_pending_since"]; got != float64(since) {
				t.Errorf("counts_pending_since = %v, want %d", got, since)
			}
			if got, ok := record(t, c.accept(0))["counts_pending_since"]; ok {
				t.Errorf("counts_pending_since = %v on a payload with no pending counts, want it absent", got)
			}
		})
	}
}

func TestLogSink_ClassListing_LogsIdentityChunkAndNameCount(t *testing.T) {
	var buf bytes.Buffer
	sink := ingest.NewLogSink(slog.New(slog.NewJSONHandler(&buf, nil)))
	resource := &otherlodepb.ResourceAttributes{ServiceName: "svc", ServiceInstanceId: "i1", RunId: "run-1"}
	resource.SetServiceNamespace("shop")
	listing := &otherlodepb.ClassListing{
		Resource:   resource,
		ClassNames: []string{"com.example.A", "com.example.B", "com.example.B$Inner"},
		ListedAt:   1700000000,
		ChunkIndex: 1,
		ChunkCount: 3,
	}

	if _, err := sink.AcceptClassListing(context.Background(), listing); err != nil {
		t.Fatalf("accept class listing: %v", err)
	}

	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record); err != nil {
		t.Fatalf("decode log line %s: %v", buf.String(), err)
	}
	want := map[string]any{
		"msg":         "received class listing",
		"namespace":   "shop",
		"service":     "svc",
		"instance":    "i1",
		"run":         "run-1",
		"listed_at":   float64(1700000000),
		"chunk":       float64(1),
		"chunk_count": float64(3),
		"class_names": float64(3),
	}
	for key, value := range want {
		if record[key] != value {
			t.Errorf("log line %s has %s %v, want %v", buf.String(), key, record[key], value)
		}
	}
}

func TestLogSink_LogsTheSbomStateAndComponentCount(t *testing.T) {
	var buf bytes.Buffer
	sink := ingest.NewLogSink(slog.New(slog.NewJSONHandler(&buf, nil)))
	manifest := &otherlodepb.ProbeManifest{
		Resource: &otherlodepb.ResourceAttributes{ServiceName: "svc", ServiceInstanceId: "i1", RunId: "run-1"},
		Sbom: &otherlodepb.SbomReport{
			State:      otherlodepb.SbomState_SBOM_FOUND,
			Components: []*otherlodepb.SbomComponent{{Ref: "a"}, {Ref: "b"}, {Ref: "c"}},
		},
	}

	if _, err := sink.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record); err != nil {
		t.Fatalf("decode log line %s: %v", buf.String(), err)
	}
	if record["sbom"] != "found" {
		t.Errorf("log line %s has sbom %v, want found", buf.String(), record["sbom"])
	}
	if record["sbom_components"] != float64(3) {
		t.Errorf("log line %s has sbom_components %v, want 3", buf.String(), record["sbom_components"])
	}
}

func TestLogSink_NamesEachSbomState(t *testing.T) {
	cases := map[otherlodepb.SbomState]string{
		otherlodepb.SbomState_SBOM_FOUND:             "found",
		otherlodepb.SbomState_SBOM_NOT_FOUND:         "not_found",
		otherlodepb.SbomState_SBOM_UNREADABLE:        "unreadable",
		otherlodepb.SbomState_SBOM_STATE_UNSPECIFIED: "unspecified",
		otherlodepb.SbomState(99):                    "unspecified",
	}
	for state, want := range cases {
		var buf bytes.Buffer
		sink := ingest.NewLogSink(slog.New(slog.NewJSONHandler(&buf, nil)))
		manifest := &otherlodepb.ProbeManifest{Sbom: &otherlodepb.SbomReport{State: state}}
		if _, err := sink.AcceptManifest(context.Background(), manifest); err != nil {
			t.Fatalf("accept manifest: %v", err)
		}
		var record map[string]any
		if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record); err != nil {
			t.Fatalf("decode log line %s: %v", buf.String(), err)
		}
		if record["sbom"] != want {
			t.Errorf("state %v logged sbom %v, want %s", state, record["sbom"], want)
		}
	}
}

func TestLogSink_LogsNoSbomAttributesWithoutAReport(t *testing.T) {
	var buf bytes.Buffer
	sink := ingest.NewLogSink(slog.New(slog.NewJSONHandler(&buf, nil)))
	manifest := &otherlodepb.ProbeManifest{Resource: &otherlodepb.ResourceAttributes{ServiceName: "svc"}}

	if _, err := sink.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record); err != nil {
		t.Fatalf("decode log line %s: %v", buf.String(), err)
	}
	for _, key := range []string{"sbom", "sbom_components"} {
		if _, ok := record[key]; ok {
			t.Errorf("log line %s has %s, want none", buf.String(), key)
		}
	}
}

func TestLogSink_LogsTheNothingToProbeClassCount(t *testing.T) {
	var buf bytes.Buffer
	sink := ingest.NewLogSink(slog.New(slog.NewJSONHandler(&buf, nil)))
	manifest := &otherlodepb.ProbeManifest{
		Resource:              &otherlodepb.ResourceAttributes{ServiceName: "svc", ServiceInstanceId: "i1", RunId: "run-1"},
		NothingToProbeClasses: []*otherlodepb.NothingToProbeClass{{ClassName: "a.A"}, {ClassName: "a.B"}},
	}

	if _, err := sink.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record); err != nil {
		t.Fatalf("decode log line %s: %v", buf.String(), err)
	}
	if record["nothing_to_probe_classes"] != float64(2) {
		t.Errorf("log line %s has nothing_to_probe_classes %v, want 2", buf.String(), record["nothing_to_probe_classes"])
	}
}

func TestLogSink_LogsWhetherABaselineRecordedUnprobedReferences(t *testing.T) {
	var buf bytes.Buffer
	sink := ingest.NewLogSink(slog.New(slog.NewJSONHandler(&buf, nil)))
	baseline := &otherlodepb.StaticBaseline{
		Resource:                   &otherlodepb.ResourceAttributes{ServiceName: "svc", ServiceInstanceId: "i1", RunId: "run-1"},
		UnprobedReferencesRecorded: true,
	}

	if _, err := sink.AcceptStaticBaseline(context.Background(), baseline); err != nil {
		t.Fatalf("accept baseline: %v", err)
	}

	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record); err != nil {
		t.Fatalf("decode log line %s: %v", buf.String(), err)
	}
	if record["unprobed_references_recorded"] != true {
		t.Errorf("log line %s has unprobed_references_recorded %v, want true", buf.String(), record["unprobed_references_recorded"])
	}
}
