package ingest

import (
	"context"
	"log/slog"

	otherlodepb "buf.build/gen/go/otherlode/otherlode/protocolbuffers/go/otherlode/v1"
)

// LogSink logs each payload's identity and size and stores nothing.
type LogSink struct {
	logger *slog.Logger
}

// NewLogSink returns a LogSink writing to logger, or slog.Default() when
// logger is nil.
func NewLogSink(logger *slog.Logger) *LogSink {
	if logger == nil {
		logger = slog.Default()
	}
	return &LogSink{logger: logger}
}

// AcceptDeltaBatch logs the batch's identity and the size of each list it
// carries. It never fails.
func (s *LogSink) AcceptDeltaBatch(_ context.Context, batch *otherlodepb.DeltaBatch) ([]Notice, error) {
	attrs := []any{
		"namespace", batch.GetResource().GetServiceNamespace(),
		"service", batch.GetResource().GetServiceName(),
		"instance", batch.GetResource().GetServiceInstanceId(),
		"run", batch.GetResource().GetRunId(),
		"environment", batch.GetResource().GetEnvironment(),
		"test_run", batch.GetResource().GetTestRun(),
		"agent_version", batch.GetResource().GetAgentVersion(),
		"deltas", len(batch.GetDeltas()),
		"endpoint_deltas", len(batch.GetEndpointDeltas()),
		"dependency_deltas", len(batch.GetDependencyDeltas()),
	}
	if since := batch.GetCountsPendingSince(); since != 0 {
		attrs = append(attrs, "counts_pending_since", since)
	}
	s.logger.Info("received delta batch", attrs...)
	return nil, nil
}

// AcceptManifest logs the manifest's identity, the size of each list it
// carries and the state of its SBOM report when it has one. It never fails.
func (s *LogSink) AcceptManifest(_ context.Context, manifest *otherlodepb.ProbeManifest) ([]Notice, error) {
	attrs := []any{
		"namespace", manifest.GetResource().GetServiceNamespace(),
		"service", manifest.GetResource().GetServiceName(),
		"instance", manifest.GetResource().GetServiceInstanceId(),
		"run", manifest.GetResource().GetRunId(),
		"environment", manifest.GetResource().GetEnvironment(),
		"test_run", manifest.GetResource().GetTestRun(),
		"agent_version", manifest.GetResource().GetAgentVersion(),
		"probes", len(manifest.GetProbes()),
		"call_edges", callEdgeCount(manifest.GetProbes()),
		"class_locations", len(manifest.GetClassLocations()),
		"skipped_classes", len(manifest.GetSkippedClasses()),
		"failed_classes", len(manifest.GetFailedClasses()),
		"endpoints", len(manifest.GetEndpoints()),
		"disabled_endpoint_modules", len(manifest.GetDisabledEndpointModules()),
		"dependencies", len(manifest.GetDependencies()),
		"referenced_classes", referencedClassCount(manifest.GetProbes()),
		"class_references", len(manifest.GetClassReferences()),
		"external_classes", len(manifest.GetExternalClasses()),
		"references_recorded", manifest.GetReferencesRecorded(),
		"dependencies_listed", manifest.GetDependenciesListed(),
		"framework_markers", len(manifest.GetFrameworkMarkers()),
		"nothing_to_probe_classes", len(manifest.GetNothingToProbeClasses()),
	}
	if since := manifest.GetCountsPendingSince(); since != 0 {
		attrs = append(attrs, "counts_pending_since", since)
	}
	if report := manifest.GetSbom(); report != nil {
		attrs = append(attrs, "sbom", sbomStateName(report.GetState()), "sbom_components", len(report.GetComponents()))
	}
	s.logger.Info("received probe manifest", attrs...)
	return nil, nil
}

// AcceptStaticBaseline logs the baseline's identity, its chunk position
// and the size of each list it carries. It never fails.
func (s *LogSink) AcceptStaticBaseline(_ context.Context, baseline *otherlodepb.StaticBaseline) ([]Notice, error) {
	s.logger.Info("received static baseline",
		"namespace", baseline.GetResource().GetServiceNamespace(),
		"service", baseline.GetResource().GetServiceName(),
		"instance", baseline.GetResource().GetServiceInstanceId(),
		"run", baseline.GetResource().GetRunId(),
		"environment", baseline.GetResource().GetEnvironment(),
		"test_run", baseline.GetResource().GetTestRun(),
		"agent_version", baseline.GetResource().GetAgentVersion(),
		"scanned_at", baseline.GetScannedAt(),
		"chunk", baseline.GetChunkIndex(),
		"chunk_count", baseline.GetChunkCount(),
		"declared_classes", len(baseline.GetDeclaredClasses()),
		"declared_call_edges", declaredCallEdgeCount(baseline.GetDeclaredClasses()),
		"declared_referenced_classes", declaredReferencedClassCount(baseline.GetDeclaredClasses()),
		"unreadable_classes", len(baseline.GetUnreadableClasses()),
		"unprobed_classes", len(baseline.GetUnprobedClasses()),
		"unprobed_references_recorded", baseline.GetUnprobedReferencesRecorded(),
	)
	return nil, nil
}

// AcceptClassListing logs the listing's identity, its chunk position and
// the number of class names it carries. It never fails.
func (s *LogSink) AcceptClassListing(_ context.Context, listing *otherlodepb.ClassListing) ([]Notice, error) {
	s.logger.Info("received class listing",
		"namespace", listing.GetResource().GetServiceNamespace(),
		"service", listing.GetResource().GetServiceName(),
		"instance", listing.GetResource().GetServiceInstanceId(),
		"run", listing.GetResource().GetRunId(),
		"environment", listing.GetResource().GetEnvironment(),
		"test_run", listing.GetResource().GetTestRun(),
		"agent_version", listing.GetResource().GetAgentVersion(),
		"listed_at", listing.GetListedAt(),
		"chunk", listing.GetChunkIndex(),
		"chunk_count", listing.GetChunkCount(),
		"class_names", len(listing.GetClassNames()),
	)
	return nil, nil
}

func callEdgeCount(probes []*otherlodepb.ProbeLocation) int {
	n := 0
	for _, p := range probes {
		n += len(p.GetCalls())
	}
	return n
}

func declaredCallEdgeCount(classes []*otherlodepb.DeclaredClass) int {
	n := 0
	for _, c := range classes {
		for _, m := range c.GetMethods() {
			n += len(m.GetCalls())
		}
	}
	return n
}

func referencedClassCount(probes []*otherlodepb.ProbeLocation) int {
	n := 0
	for _, p := range probes {
		n += len(p.GetReferencedClasses())
	}
	return n
}

func declaredReferencedClassCount(classes []*otherlodepb.DeclaredClass) int {
	n := 0
	for _, c := range classes {
		n += len(c.GetReferencedClasses())
		for _, m := range c.GetMethods() {
			n += len(m.GetReferencedClasses())
		}
	}
	return n
}

func sbomStateName(state otherlodepb.SbomState) string {
	switch state {
	case otherlodepb.SbomState_SBOM_FOUND:
		return "found"
	case otherlodepb.SbomState_SBOM_NOT_FOUND:
		return "not_found"
	case otherlodepb.SbomState_SBOM_UNREADABLE:
		return "unreadable"
	default:
		return "unspecified"
	}
}
