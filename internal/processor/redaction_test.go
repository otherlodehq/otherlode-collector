package processor

import (
	"bytes"
	"context"
	"errors"
	"google.golang.org/protobuf/proto"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	otherlodepb "buf.build/gen/go/otherlode/otherlode/protocolbuffers/go/otherlode/v1"
	"google.golang.org/protobuf/encoding/protowire"

	"go.otherlode.dev/collector/metrics"
)

func part(kind otherlodepb.ConditionPartKind, text string) *otherlodepb.ConditionPart {
	return &otherlodepb.ConditionPart{Kind: kind, Text: text}
}

func code(text string) *otherlodepb.ConditionPart {
	return part(otherlodepb.ConditionPartKind_CODE, text)
}

func literal(text string) *otherlodepb.ConditionPart {
	return part(otherlodepb.ConditionPartKind_STRING_LITERAL, text)
}

func placeholder(text string) *otherlodepb.ConditionPart {
	return part(otherlodepb.ConditionPartKind_PLACEHOLDER, text)
}

func site(condition []*otherlodepb.ConditionPart, caseLabel []*otherlodepb.ConditionPart) *otherlodepb.BranchSite {
	return &otherlodepb.BranchSite{
		Condition: condition,
		Outcomes: []*otherlodepb.BranchOutcome{
			{Role: otherlodepb.BranchRole_CASE, CaseLabel: caseLabel},
			{Role: otherlodepb.BranchRole_DEFAULT},
		},
	}
}

func resourceFor(run string) *otherlodepb.ResourceAttributes {
	return &otherlodepb.ResourceAttributes{ServiceName: "svc", ServiceInstanceId: "i1", RunId: run}
}

func manifestWith(sites ...*otherlodepb.BranchSite) *otherlodepb.ProbeManifest {
	return &otherlodepb.ProbeManifest{
		Resource: resourceFor("run-1"),
		Probes:   []*otherlodepb.ProbeLocation{{ClassName: "com.example.Pricing", MethodName: "price", BranchSites: sites}},
	}
}

func baselineWith(sites ...*otherlodepb.BranchSite) *otherlodepb.StaticBaseline {
	return &otherlodepb.StaticBaseline{
		Resource:   resourceFor("run-1"),
		ScannedAt:  1700000000,
		ChunkCount: 1,
		DeclaredClasses: []*otherlodepb.DeclaredClass{{
			ClassName: "com.example.Pricing",
			Methods:   []*otherlodepb.DeclaredMethod{{MethodName: "price", BranchSites: sites}},
		}},
	}
}

func listingWith(names ...string) *otherlodepb.ClassListing {
	return &otherlodepb.ClassListing{
		Resource:   resourceFor("run-1"),
		ClassNames: names,
		IncludeRules: &otherlodepb.IncludeRules{
			IncludePackages: []string{"com.example"},
			ExcludePackages: []string{"com.example.generated"},
		},
		ListedAt:   1700000000,
		ChunkCount: 1,
	}
}

var testSecret = []byte("0123456789abcdef0123456789abcdef")

func allLiterals() RedactionConfig {
	return RedactionConfig{AllLiterals: true, Secret: testSecret}
}

func blocked(t *testing.T, patterns ...string) RedactionConfig {
	t.Helper()
	cfg := RedactionConfig{Secret: testSecret}
	for _, p := range patterns {
		cfg.BlockedValues = append(cfg.BlockedValues, regexp.MustCompile(p))
	}
	return cfg
}

func texts(parts []*otherlodepb.ConditionPart) []string {
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = p.GetText()
	}
	return out
}

func assertTexts(t *testing.T, what string, parts []*otherlodepb.ConditionPart, want ...string) {
	t.Helper()
	got := texts(parts)
	if len(got) != len(want) {
		t.Fatalf("%s = %q, want %q", what, got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s = %q, want %q", what, got, want)
		}
	}
}

func TestRedaction_BlockedPatternMatchesLiteral_Replaced(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, blocked(t, "LEGACY"), nil)

	manifest := manifestWith(site(
		[]*otherlodepb.ConditionPart{code("System.getenv("), literal("ENABLE_LEGACY_DISCOUNT"), code(") == "), literal("true")},
		nil,
	))
	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := next.manifests[0].GetProbes()[0].GetBranchSites()[0].GetCondition()
	assertTexts(t, "condition", got, "System.getenv(", "…", ") == ", "true")
	if kind := got[1].GetKind(); kind != otherlodepb.ConditionPartKind_STRING_LITERAL {
		t.Fatalf("redacted part kind = %v, want STRING_LITERAL", kind)
	}
}

func TestRedaction_NoPatternMatchesLiteral_Kept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, blocked(t, "^secret$", "password"), nil)

	manifest := manifestWith(site(
		[]*otherlodepb.ConditionPart{code("mode == "), literal("fast")},
		[]*otherlodepb.ConditionPart{literal("slow")},
	))
	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	s := next.manifests[0].GetProbes()[0].GetBranchSites()[0]
	assertTexts(t, "condition", s.GetCondition(), "mode == ", "fast")
	assertTexts(t, "case label", s.GetOutcomes()[0].GetCaseLabel(), "slow")
}

func TestRedaction_CodeAndPlaceholderParts_NeverTouched(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, blocked(t, "token"), nil)

	manifest := manifestWith(site(
		[]*otherlodepb.ConditionPart{code("token.isEmpty() && "), placeholder("token"), code(" == "), literal("token-1")},
		[]*otherlodepb.ConditionPart{code("Token.NONE")},
	))
	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	s := next.manifests[0].GetProbes()[0].GetBranchSites()[0]
	assertTexts(t, "condition", s.GetCondition(), "token.isEmpty() && ", "token", " == ", "…")
	assertTexts(t, "case label", s.GetOutcomes()[0].GetCaseLabel(), "Token.NONE")
}

func TestRedaction_NonCodeKinds_TreatedAsLiterals(t *testing.T) {
	const unknownKind otherlodepb.ConditionPartKind = 7
	configs := map[string]RedactionConfig{
		"AllLiterals":   allLiterals(),
		"BlockedValues": blocked(t, "secret"),
	}
	for name, cfg := range configs {
		t.Run(name, func(t *testing.T) {
			next := &recordingSink{}
			r := NewRedaction(next, cfg, nil)

			manifest := manifestWith(site(
				[]*otherlodepb.ConditionPart{
					part(unknownKind, "secret-a"),
					part(otherlodepb.ConditionPartKind_CONDITION_PART_KIND_UNSPECIFIED, "secret-b"),
					code("secret-c"),
					placeholder("secret-d"),
				},
				[]*otherlodepb.ConditionPart{part(unknownKind, "secret-e")},
			))
			if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			s := next.manifests[0].GetProbes()[0].GetBranchSites()[0]
			cond := s.GetCondition()
			assertTexts(t, "condition", cond, "…", "…", "secret-c", "secret-d")
			if k := cond[0].GetKind(); k != unknownKind {
				t.Errorf("redacted unknown part kind = %v, want 7", k)
			}
			if k := cond[1].GetKind(); k != otherlodepb.ConditionPartKind_CONDITION_PART_KIND_UNSPECIFIED {
				t.Errorf("redacted unspecified part kind = %v, want UNSPECIFIED", k)
			}
			assertTexts(t, "case label", s.GetOutcomes()[0].GetCaseLabel(), "…")
		})
	}
}

func TestRedaction_BlockedPatternMatchesUnanchored(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, blocked(t, "[0-9]{4}"), nil)

	baseline := baselineWith(site([]*otherlodepb.ConditionPart{literal("card 4111 1111")}, nil))
	if _, err := r.AcceptStaticBaseline(context.Background(), baseline); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := next.baselines[0].GetDeclaredClasses()[0].GetMethods()[0].GetBranchSites()[0].GetCondition()
	assertTexts(t, "condition", got, "…")
}

func TestRedaction_AllLiterals_ManifestConditionsAndCaseLabelsReplaced(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	manifest := manifestWith(
		site([]*otherlodepb.ConditionPart{code("name == "), literal("alice")}, []*otherlodepb.ConditionPart{literal("bob")}),
		site([]*otherlodepb.ConditionPart{code("x > 0")}, []*otherlodepb.ConditionPart{code("Color.RED")}),
	)
	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	sites := next.manifests[0].GetProbes()[0].GetBranchSites()
	assertTexts(t, "first condition", sites[0].GetCondition(), "name == ", "…")
	assertTexts(t, "first case label", sites[0].GetOutcomes()[0].GetCaseLabel(), "…")
	assertTexts(t, "second condition", sites[1].GetCondition(), "x > 0")
	assertTexts(t, "second case label", sites[1].GetOutcomes()[0].GetCaseLabel(), "Color.RED")
}

func TestRedaction_AllLiterals_StaticBaselineConditionsAndCaseLabelsReplaced(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	baseline := baselineWith(site(
		[]*otherlodepb.ConditionPart{code("System.getenv("), literal("MODE"), code(")")},
		[]*otherlodepb.ConditionPart{literal("legacy")},
	))
	if _, err := r.AcceptStaticBaseline(context.Background(), baseline); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	s := next.baselines[0].GetDeclaredClasses()[0].GetMethods()[0].GetBranchSites()[0]
	assertTexts(t, "condition", s.GetCondition(), "System.getenv(", "…", ")")
	assertTexts(t, "case label", s.GetOutcomes()[0].GetCaseLabel(), "…")
}

func TestRedaction_Counter_CountsReplacedPartsPerPayload(t *testing.T) {
	beforeManifest := metrics.RedactedLiterals.Value("manifest")
	beforeBaseline := metrics.RedactedLiterals.Value("static_baseline")

	next := &recordingSink{}
	r := NewRedaction(next, blocked(t, "secret"), nil)

	manifest := manifestWith(site(
		[]*otherlodepb.ConditionPart{literal("secret-a"), code(" + "), literal("secret-b"), literal("public")},
		[]*otherlodepb.ConditionPart{literal("top-secret")},
	))
	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	baseline := baselineWith(site([]*otherlodepb.ConditionPart{literal("secret-c"), code("secret")}, nil))
	if _, err := r.AcceptStaticBaseline(context.Background(), baseline); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := metrics.RedactedLiterals.Value("manifest") - beforeManifest; got != 3 {
		t.Fatalf("manifest counter increased by %d, want 3", got)
	}
	if got := metrics.RedactedLiterals.Value("static_baseline") - beforeBaseline; got != 1 {
		t.Fatalf("static_baseline counter increased by %d, want 1", got)
	}
}

func unknownBytes() []byte {
	b := protowire.AppendTag(nil, 9999, protowire.BytesType)
	return protowire.AppendString(b, "a newer literal")
}

func TestRedaction_On_UnknownFieldsDroppedFromManifest(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, blocked(t, "never-matches"), nil)

	s := site([]*otherlodepb.ConditionPart{code("ok")}, []*otherlodepb.ConditionPart{literal("x")})
	s.ProtoReflect().SetUnknown(unknownBytes())
	s.GetOutcomes()[0].GetCaseLabel()[0].ProtoReflect().SetUnknown(unknownBytes())
	manifest := manifestWith(s)
	manifest.ProtoReflect().SetUnknown(unknownBytes())

	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := next.manifests[0]
	if n := len(got.ProtoReflect().GetUnknown()); n != 0 {
		t.Fatalf("manifest still has %d unknown bytes", n)
	}
	gotSite := got.GetProbes()[0].GetBranchSites()[0]
	if n := len(gotSite.ProtoReflect().GetUnknown()); n != 0 {
		t.Fatalf("branch site still has %d unknown bytes", n)
	}
	if n := len(gotSite.GetOutcomes()[0].GetCaseLabel()[0].ProtoReflect().GetUnknown()); n != 0 {
		t.Fatalf("case label part still has %d unknown bytes", n)
	}
}

func TestRedaction_On_UnknownFieldsDroppedFromStaticBaseline(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	s := site([]*otherlodepb.ConditionPart{code("ok")}, nil)
	s.ProtoReflect().SetUnknown(unknownBytes())
	baseline := baselineWith(s)
	baseline.ProtoReflect().SetUnknown(unknownBytes())

	if _, err := r.AcceptStaticBaseline(context.Background(), baseline); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := next.baselines[0]
	if n := len(got.ProtoReflect().GetUnknown()); n != 0 {
		t.Fatalf("baseline still has %d unknown bytes", n)
	}
	gotSite := got.GetDeclaredClasses()[0].GetMethods()[0].GetBranchSites()[0]
	if n := len(gotSite.ProtoReflect().GetUnknown()); n != 0 {
		t.Fatalf("branch site still has %d unknown bytes", n)
	}
}

func TestRedaction_On_UnknownFieldsDroppedFromDeltaBatch(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	delta := &otherlodepb.ProbeDelta{ClassId: 7, HitsTotal: 3}
	delta.ProtoReflect().SetUnknown(unknownBytes())
	batch := &otherlodepb.DeltaBatch{Resource: resourceFor("run-1"), Deltas: []*otherlodepb.ProbeDelta{delta}}
	batch.GetResource().ProtoReflect().SetUnknown(unknownBytes())
	batch.ProtoReflect().SetUnknown(unknownBytes())

	if _, err := r.AcceptDeltaBatch(context.Background(), batch); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := next.deltaBatches[0]
	if n := len(got.ProtoReflect().GetUnknown()); n != 0 {
		t.Fatalf("batch still has %d unknown bytes", n)
	}
	if n := len(got.GetResource().ProtoReflect().GetUnknown()); n != 0 {
		t.Fatalf("resource still has %d unknown bytes", n)
	}
	if n := len(got.GetDeltas()[0].ProtoReflect().GetUnknown()); n != 0 {
		t.Fatalf("delta still has %d unknown bytes", n)
	}
	if got.GetDeltas()[0].GetHitsTotal() != 3 {
		t.Fatalf("known field lost: hits_total = %d, want 3", got.GetDeltas()[0].GetHitsTotal())
	}
}

func TestRedaction_NextError_Returned(t *testing.T) {
	wantErr := errors.New("sink unavailable")
	next := &recordingSink{err: wantErr}
	r := NewRedaction(next, allLiterals(), nil)

	if _, err := r.AcceptManifest(context.Background(), manifestWith()); !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
}

func TestRedactionConfig_Enabled(t *testing.T) {
	if (RedactionConfig{}).Enabled() {
		t.Fatal("zero config reports enabled, want off")
	}
	if !(RedactionConfig{AllLiterals: true}).Enabled() {
		t.Fatal("AllLiterals config reports off, want enabled")
	}
	if !blocked(t, "x").Enabled() {
		t.Fatal("config with a blocked pattern reports off, want enabled")
	}
}

type strippedCase struct {
	name    string
	payload string
	send    func(t *testing.T, r *Redaction, run string, withUnknown, flagged bool) *otherlodepb.ResourceAttributes
}

func strippedCases() []strippedCase {
	prep := func(run string, flagged bool) *otherlodepb.ResourceAttributes {
		res := resourceFor(run)
		res.SetAgentVersion("1.2.3")
		res.SetFieldsStripped(flagged)
		return res
	}
	return []strippedCase{
		{"delta batch", "deltas", func(t *testing.T, r *Redaction, run string, withUnknown, flagged bool) *otherlodepb.ResourceAttributes {
			delta := &otherlodepb.ProbeDelta{ClassId: 7, HitsTotal: 3}
			if withUnknown {
				delta.ProtoReflect().SetUnknown(unknownBytes())
			}
			next := r.next.(*recordingSink)
			batch := &otherlodepb.DeltaBatch{Resource: prep(run, flagged), Deltas: []*otherlodepb.ProbeDelta{delta}}
			if _, err := r.AcceptDeltaBatch(context.Background(), batch); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			return next.deltaBatches[len(next.deltaBatches)-1].GetResource()
		}},
		{"manifest", "manifest", func(t *testing.T, r *Redaction, run string, withUnknown, flagged bool) *otherlodepb.ResourceAttributes {
			m := manifestWith()
			m.Resource = prep(run, flagged)
			if withUnknown {
				m.GetProbes()[0].ProtoReflect().SetUnknown(unknownBytes())
			}
			next := r.next.(*recordingSink)
			if _, err := r.AcceptManifest(context.Background(), m); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			return next.manifests[len(next.manifests)-1].GetResource()
		}},
		{"static baseline", "static_baseline", func(t *testing.T, r *Redaction, run string, withUnknown, flagged bool) *otherlodepb.ResourceAttributes {
			b := baselineWith()
			b.Resource = prep(run, flagged)
			if withUnknown {
				b.GetDeclaredClasses()[0].GetMethods()[0].ProtoReflect().SetUnknown(unknownBytes())
			}
			next := r.next.(*recordingSink)
			if _, err := r.AcceptStaticBaseline(context.Background(), b); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			return next.baselines[len(next.baselines)-1].GetResource()
		}},
		{"class listing", "class_listing", func(t *testing.T, r *Redaction, run string, withUnknown, flagged bool) *otherlodepb.ResourceAttributes {
			l := listingWith("com.example.Pricing")
			l.Resource = prep(run, flagged)
			if withUnknown {
				l.GetIncludeRules().ProtoReflect().SetUnknown(unknownBytes())
			}
			next := r.next.(*recordingSink)
			if _, err := r.AcceptClassListing(context.Background(), l); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			return next.listings[len(next.listings)-1].GetResource()
		}},
	}
}

func TestRedaction_UnknownFieldStripped_SetsFieldsStripped(t *testing.T) {
	for _, c := range strippedCases() {
		t.Run(c.name, func(t *testing.T) {
			r := NewRedaction(&recordingSink{}, allLiterals(), nil)
			res := c.send(t, r, "run-1", true, false)
			if !res.GetFieldsStripped() {
				t.Fatal("fields_stripped not set on a payload that lost a field")
			}
		})
	}
}

func TestRedaction_NoUnknownField_LeavesFieldsStrippedUnset(t *testing.T) {
	for _, c := range strippedCases() {
		t.Run(c.name, func(t *testing.T) {
			r := NewRedaction(&recordingSink{}, allLiterals(), nil)
			res := c.send(t, r, "run-1", false, false)
			if res.GetFieldsStripped() {
				t.Fatal("fields_stripped set on a payload that lost nothing")
			}
		})
	}
}

func TestRedaction_AlreadyFlaggedPayload_StaysFlagged(t *testing.T) {
	for _, c := range strippedCases() {
		t.Run(c.name, func(t *testing.T) {
			r := NewRedaction(&recordingSink{}, allLiterals(), nil)
			res := c.send(t, r, "run-1", false, true)
			if !res.GetFieldsStripped() {
				t.Fatal("fields_stripped cleared on an already flagged payload")
			}
		})
	}
}

func TestRedaction_UnknownFieldAndNilResource_PassesWithoutPanic(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)
	batch := &otherlodepb.DeltaBatch{}
	batch.ProtoReflect().SetUnknown(unknownBytes())
	if _, err := r.AcceptDeltaBatch(context.Background(), batch); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if batch.GetResource() != nil {
		t.Fatal("a resource was created for a payload that had none")
	}
}

func TestRedaction_StrippedPayloads_WarnOncePerRun(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	r := NewRedaction(&recordingSink{}, allLiterals(), logger)
	cases := strippedCases()

	cases[0].send(t, r, "run-a", true, false)
	cases[1].send(t, r, "run-a", true, false)
	if got := strings.Count(buf.String(), "level=WARN"); got != 1 {
		t.Fatalf("%d warnings for two stripped payloads of one run, want 1:\n%s", got, buf.String())
	}
	out := buf.String()
	for _, want := range []string{"run-a", "svc", "i1", "agent_version=1.2.3"} {
		if !strings.Contains(out, want) {
			t.Errorf("warning lacks %q:\n%s", want, out)
		}
	}

	cases[2].send(t, r, "run-b", true, false)
	if got := strings.Count(buf.String(), "level=WARN"); got != 2 {
		t.Fatalf("%d warnings after a second run, want 2:\n%s", got, buf.String())
	}

	cases[0].send(t, r, "run-c", false, false)
	if got := strings.Count(buf.String(), "level=WARN"); got != 2 {
		t.Fatalf("an unstripped payload logged a warning:\n%s", buf.String())
	}
}

func TestRedaction_WarnedRuns_BoundedAndCleared(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	r := NewRedaction(&recordingSink{}, allLiterals(), logger)
	c := strippedCases()[0]
	for i := 0; i < maxWarnedRuns+1; i++ {
		c.send(t, r, "run-"+strconv.Itoa(i), true, false)
	}
	r.mu.Lock()
	n := len(r.warnedRuns)
	r.mu.Unlock()
	if n > maxWarnedRuns {
		t.Fatalf("warned set holds %d entries, bound is %d", n, maxWarnedRuns)
	}
}

func TestRedaction_StrippedPayloads_CounterIncrementsPerPayload(t *testing.T) {
	before := map[string]int64{}
	for _, c := range strippedCases() {
		before[c.payload] = metrics.FieldsStripped.Value(c.payload)
	}
	r := NewRedaction(&recordingSink{}, allLiterals(), nil)
	for _, c := range strippedCases() {
		c.send(t, r, "run-1", true, false)
		c.send(t, r, "run-1", true, false)
		c.send(t, r, "run-1", false, false)
	}
	for _, c := range strippedCases() {
		if got := metrics.FieldsStripped.Value(c.payload) - before[c.payload]; got != 2 {
			t.Errorf("%s counter increased by %d, want 2", c.payload, got)
		}
	}
}

func TestRedaction_On_OutsideCallerAndFailedClassesKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	manifest := manifestWith()
	manifest.GetProbes()[0].OutsideCaller = &otherlodepb.OutsideCaller{
		Kind:     otherlodepb.OutsideCallerKind_CALLBACK_ANNOTATION,
		TypeName: "org.springframework.context.event.EventListener",
	}
	manifest.FailedClasses = []*otherlodepb.FailedClass{{ClassName: "com.example.Broken", WithheldAt: 1700000000000}}

	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Fatal("fields_stripped set on a payload whose fields the bindings know")
	}
	caller := got.GetProbes()[0].GetOutsideCaller()
	if caller.GetKind() != otherlodepb.OutsideCallerKind_CALLBACK_ANNOTATION ||
		caller.GetTypeName() != "org.springframework.context.event.EventListener" {
		t.Fatalf("outside caller = %v, want the callback annotation", caller)
	}
	if failed := got.GetFailedClasses(); len(failed) != 1 || failed[0].GetClassName() != "com.example.Broken" {
		t.Fatalf("failed classes = %v, want com.example.Broken", failed)
	}
}

func TestRedaction_On_RegexTemplateKindKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	manifest := manifestWith()
	manifest.Endpoints = []*otherlodepb.EndpointLocation{
		{EndpointId: 1, Verb: "GET", RouteTemplate: "^/items/(\\d+)$", VerbatimTemplate: "^/items/(\\d+)$", TemplateKind: otherlodepb.EndpointTemplateKind_REGEX},
	}

	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a manifest whose fields the bindings know")
	}
	endpoints := got.GetEndpoints()
	if len(endpoints) != 1 || endpoints[0].GetTemplateKind() != otherlodepb.EndpointTemplateKind_REGEX {
		t.Errorf("endpoints = %v, want one of kind REGEX", endpoints)
	}
}

func TestRedaction_On_ServletPatternTemplateKindKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	manifest := manifestWith()
	manifest.Endpoints = []*otherlodepb.EndpointLocation{
		{EndpointId: 1, Verb: "GET", RouteTemplate: "*.do", VerbatimTemplate: "*.do", TemplateKind: otherlodepb.EndpointTemplateKind_SERVLET_PATTERN},
	}

	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a manifest whose fields the bindings know")
	}
	endpoints := got.GetEndpoints()
	if len(endpoints) != 1 ||
		endpoints[0].GetTemplateKind() != otherlodepb.EndpointTemplateKind_SERVLET_PATTERN ||
		endpoints[0].GetRouteTemplate() != "*.do" {
		t.Errorf("endpoints = %v, want one *.do of kind SERVLET_PATTERN", endpoints)
	}
}

func TestRedaction_On_FrameworkMarkersKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	manifest := manifestWith()
	manifest.FrameworkMarkers = []*otherlodepb.FrameworkMarker{
		{Id: "grpc-server", Classes: []string{"io.grpc.internal.ServerImpl$ServerListenerImpl"}, SeenAt: 42},
	}

	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a manifest whose fields the bindings know")
	}
	markers := got.GetFrameworkMarkers()
	if len(markers) != 1 ||
		markers[0].GetId() != "grpc-server" ||
		len(markers[0].GetClasses()) != 1 ||
		markers[0].GetClasses()[0] != "io.grpc.internal.ServerImpl$ServerListenerImpl" ||
		markers[0].GetSeenAt() != 42 {
		t.Errorf("framework markers = %v, want one grpc-server with its class and time", markers)
	}
}

func TestRedaction_On_RoutesNotCountedModuleKindKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	manifest := manifestWith()
	manifest.DisabledEndpointModules = []*otherlodepb.DisabledEndpointModule{
		{Module: "micronaut", Reason: "no dispatch point", Kind: otherlodepb.DisabledEndpointModuleKind_ROUTES_NOT_COUNTED},
	}

	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a manifest whose fields the bindings know")
	}
	modules := got.GetDisabledEndpointModules()
	if len(modules) != 1 ||
		modules[0].GetKind() != otherlodepb.DisabledEndpointModuleKind_ROUTES_NOT_COUNTED ||
		modules[0].GetModule() != "micronaut" ||
		modules[0].GetReason() != "no dispatch point" {
		t.Errorf("disabled modules = %v, want one micronaut of kind ROUTES_NOT_COUNTED with its reason", modules)
	}
}

func TestRedaction_On_ConfiguredOffModuleKindKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	manifest := manifestWith()
	manifest.DisabledEndpointModules = []*otherlodepb.DisabledEndpointModule{
		{Module: "spring-webmvc", Reason: "switched off by configuration", Kind: otherlodepb.DisabledEndpointModuleKind_CONFIGURED_OFF},
	}

	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a manifest whose fields the bindings know")
	}
	modules := got.GetDisabledEndpointModules()
	if len(modules) != 1 ||
		modules[0].GetKind() != otherlodepb.DisabledEndpointModuleKind_CONFIGURED_OFF ||
		modules[0].GetModule() != "spring-webmvc" ||
		modules[0].GetReason() != "switched off by configuration" {
		t.Errorf("disabled modules = %v, want one spring-webmvc of kind CONFIGURED_OFF with its reason", modules)
	}
}

func TestRedaction_On_ModuleKindAndPendingCountsFieldsKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	manifest := manifestWith()
	manifest.DisabledEndpointModules = []*otherlodepb.DisabledEndpointModule{
		{Module: "spring-webmvc", Reason: "advice failed", Kind: otherlodepb.DisabledEndpointModuleKind_ADVICE_FAILED},
	}
	manifest.PayloadSequence = 4
	manifest.CountsPendingSince = 1700000000000
	batch := &otherlodepb.DeltaBatch{
		Resource:           resourceFor("run-1"),
		Deltas:             []*otherlodepb.ProbeDelta{{ClassId: 7, HitsTotal: 3}},
		PayloadSequence:    5,
		CountsPendingSince: 1700000000000,
	}

	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}
	if _, err := r.AcceptDeltaBatch(context.Background(), batch); err != nil {
		t.Fatalf("accept delta batch: %v", err)
	}

	gotManifest := next.manifests[0]
	if gotManifest.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a manifest whose fields the bindings know")
	}
	if modules := gotManifest.GetDisabledEndpointModules(); len(modules) != 1 ||
		modules[0].GetKind() != otherlodepb.DisabledEndpointModuleKind_ADVICE_FAILED {
		t.Errorf("disabled modules = %v, want one of kind ADVICE_FAILED", modules)
	}
	if gotManifest.GetPayloadSequence() != 4 || gotManifest.GetCountsPendingSince() != 1700000000000 {
		t.Errorf("manifest payload_sequence %d, counts_pending_since %d, want 4 and 1700000000000",
			gotManifest.GetPayloadSequence(), gotManifest.GetCountsPendingSince())
	}

	gotBatch := next.deltaBatches[0]
	if gotBatch.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a delta batch whose fields the bindings know")
	}
	if gotBatch.GetPayloadSequence() != 5 || gotBatch.GetCountsPendingSince() != 1700000000000 {
		t.Errorf("batch payload_sequence %d, counts_pending_since %d, want 5 and 1700000000000",
			gotBatch.GetPayloadSequence(), gotBatch.GetCountsPendingSince())
	}
}

func TestRedaction_On_FlushCompleteKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	batch := &otherlodepb.DeltaBatch{
		Resource:      resourceFor("run-1"),
		Deltas:        []*otherlodepb.ProbeDelta{{ClassId: 7, HitsTotal: 3}},
		FinalFlush:    true,
		FlushComplete: true,
	}

	if _, err := r.AcceptDeltaBatch(context.Background(), batch); err != nil {
		t.Fatalf("accept delta batch: %v", err)
	}

	got := next.deltaBatches[0]
	if got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a delta batch whose fields the bindings know")
	}
	if !got.GetFlushComplete() || !got.GetFinalFlush() {
		t.Errorf("flush_complete %v, final_flush %v, want both true", got.GetFlushComplete(), got.GetFinalFlush())
	}
}

func TestRedaction_On_ManifestConfirmedKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	resource := resourceFor("run-1")
	resource.ManifestConfirmed = true
	sent := &otherlodepb.ProbeManifest{
		Resource: resource,
		Probes:   []*otherlodepb.ProbeLocation{{ClassName: "com.example.Wrapped", MethodName: "describe"}},
	}
	wire, err := proto.Marshal(sent)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	manifest := &otherlodepb.ProbeManifest{}
	if err := proto.Unmarshal(wire, manifest); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if _, err := r.AcceptManifest(context.Background(), manifest); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a manifest whose fields the bindings know")
	}
	if !got.GetResource().GetManifestConfirmed() {
		t.Error("manifest_confirmed lost")
	}
}

func TestRedaction_On_PlatformAndGoKindKept(t *testing.T) {
	roundTrip := func(t *testing.T, m proto.Message) proto.Message {
		t.Helper()
		wire, err := proto.Marshal(m)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		into := m.ProtoReflect().New().Interface()
		if err := proto.Unmarshal(wire, into); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return into
	}
	for _, platform := range []otherlodepb.Platform{otherlodepb.Platform_GO, otherlodepb.Platform(7)} {
		t.Run(platform.String(), func(t *testing.T) {
			next := &recordingSink{}
			r := NewRedaction(next, allLiterals(), nil)
			ctx := context.Background()
			resource := func() *otherlodepb.ResourceAttributes {
				res := resourceFor("run-1")
				res.Platform = platform
				return res
			}
			manifest := &otherlodepb.ProbeManifest{
				Resource: resource(),
				ClassLocations: []*otherlodepb.ClassLocation{
					{ClassId: 1, GoKind: otherlodepb.GoKind_GO_TYPE},
					{ClassId: 2, GoKind: otherlodepb.GoKind_GO_FILE},
					{ClassId: 3, GoKind: otherlodepb.GoKind(7)},
				},
			}
			baseline := baselineWith()
			baseline.Resource = resource()
			listing := listingWith("com.example.A")
			listing.Resource = resource()
			batch := &otherlodepb.DeltaBatch{Resource: resource(), Deltas: []*otherlodepb.ProbeDelta{{ClassId: 7, HitsTotal: 3}}}

			if _, err := r.AcceptManifest(ctx, roundTrip(t, manifest).(*otherlodepb.ProbeManifest)); err != nil {
				t.Fatalf("accept manifest: %v", err)
			}
			if _, err := r.AcceptStaticBaseline(ctx, roundTrip(t, baseline).(*otherlodepb.StaticBaseline)); err != nil {
				t.Fatalf("accept baseline: %v", err)
			}
			if _, err := r.AcceptClassListing(ctx, roundTrip(t, listing).(*otherlodepb.ClassListing)); err != nil {
				t.Fatalf("accept listing: %v", err)
			}
			if _, err := r.AcceptDeltaBatch(ctx, roundTrip(t, batch).(*otherlodepb.DeltaBatch)); err != nil {
				t.Fatalf("accept delta batch: %v", err)
			}

			for name, got := range map[string]*otherlodepb.ResourceAttributes{
				"manifest":    next.manifests[0].GetResource(),
				"baseline":    next.baselines[0].GetResource(),
				"listing":     next.listings[0].GetResource(),
				"delta batch": next.deltaBatches[0].GetResource(),
			} {
				if got.GetFieldsStripped() {
					t.Errorf("%s: fields_stripped set on a payload whose fields the bindings know", name)
				}
				if got.GetPlatform() != platform {
					t.Errorf("%s: platform = %v, want %v", name, got.GetPlatform(), platform)
				}
			}
			var kinds []otherlodepb.GoKind
			for _, l := range next.manifests[0].GetClassLocations() {
				kinds = append(kinds, l.GetGoKind())
			}
			if !slices.Equal(kinds, []otherlodepb.GoKind{otherlodepb.GoKind_GO_TYPE, otherlodepb.GoKind_GO_FILE, otherlodepb.GoKind(7)}) {
				t.Errorf("go kinds = %v", kinds)
			}
		})
	}
}

func TestRedaction_On_GoPackagesKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)
	packages := []*otherlodepb.GoPackage{
		{ImportPath: "example.com/app", Name: "app"},
		{ImportPath: "gopkg.in/yaml.v3", Name: "yaml"},
		{ImportPath: "math/rand/v2", Name: "rand"},
	}
	wire, err := proto.Marshal(&otherlodepb.ProbeManifest{
		Resource:       resourceFor("run-1"),
		ClassLocations: []*otherlodepb.ClassLocation{{ClassId: 1, GoKind: otherlodepb.GoKind_GO_TYPE, GoPackages: packages}},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var in otherlodepb.ProbeManifest
	if err := proto.Unmarshal(wire, &in); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if _, err := r.AcceptManifest(context.Background(), &in); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a manifest whose fields the bindings know")
	}
	if n := len(got.GetClassLocations()); n != 1 {
		t.Fatalf("class locations = %d, want 1", n)
	}
	gotPackages := got.GetClassLocations()[0].GetGoPackages()
	if len(gotPackages) != len(packages) {
		t.Fatalf("go packages = %d, want %d", len(gotPackages), len(packages))
	}
	for i, p := range gotPackages {
		if !proto.Equal(p, packages[i]) {
			t.Errorf("go package %d = %v, want %v", i, p, packages[i])
		}
	}
}

func TestRedaction_On_ClassListingNamesAndRulesKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	names := []string{"com.example.Pricing", "com.example.Pricing$Inner", "com.example.web.Handler"}
	listing := listingWith(names...)

	if _, err := r.AcceptClassListing(context.Background(), listing); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(next.listings) != 1 {
		t.Fatalf("next received %d listings, want 1", len(next.listings))
	}
	got := next.listings[0]
	if got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a listing whose fields the bindings know")
	}
	if gotNames := got.GetClassNames(); !slices.Equal(gotNames, names) {
		t.Errorf("class names = %v, want %v", gotNames, names)
	}
	rules := got.GetIncludeRules()
	if !slices.Equal(rules.GetIncludePackages(), []string{"com.example"}) || !slices.Equal(rules.GetExcludePackages(), []string{"com.example.generated"}) {
		t.Errorf("include rules = %v, want the rules the agent sent", rules)
	}
	if got.GetListedAt() != 1700000000 || got.GetChunkCount() != 1 {
		t.Errorf("listed_at %d, chunk_count %d, want 1700000000 and 1", got.GetListedAt(), got.GetChunkCount())
	}
}

func TestRedaction_On_UnknownFieldsDroppedFromClassListing(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	listing := listingWith("com.example.Pricing")
	listing.ProtoReflect().SetUnknown(unknownBytes())
	listing.GetResource().ProtoReflect().SetUnknown(unknownBytes())
	listing.GetIncludeRules().ProtoReflect().SetUnknown(unknownBytes())

	if _, err := r.AcceptClassListing(context.Background(), listing); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := next.listings[0]
	if n := len(got.ProtoReflect().GetUnknown()); n != 0 {
		t.Errorf("listing still has %d unknown bytes", n)
	}
	if n := len(got.GetResource().ProtoReflect().GetUnknown()); n != 0 {
		t.Errorf("resource still has %d unknown bytes", n)
	}
	if n := len(got.GetIncludeRules().ProtoReflect().GetUnknown()); n != 0 {
		t.Errorf("include rules still have %d unknown bytes", n)
	}
	if !got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped not set on a listing that lost a field")
	}
	if names := got.GetClassNames(); len(names) != 1 || names[0] != "com.example.Pricing" {
		t.Errorf("class names = %v, want the name kept", names)
	}
}

func TestRedaction_On_ClassesFailedToInitializeKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, blocked(t, "never-matches"), nil)
	manifest := &otherlodepb.ProbeManifest{
		Resource: &otherlodepb.ResourceAttributes{RunId: "run-1"},
		Probes: []*otherlodepb.ProbeLocation{
			{ClassName: "com.example.A", MethodName: "<clinit>", Kind: otherlodepb.ProbeKind_INITIALIZER_RETURNED},
			{ClassName: "com.example.A", MethodName: "<clinit>", Kind: otherlodepb.ProbeKind_INITIALIZER_THREW},
		},
		ClassesFailedToInitialize: []*otherlodepb.ClassFailedToInitialize{
			{ClassName: "com.example.A", Reason: otherlodepb.InitializationFailure_STATIC_INITIALIZER_THREW, ObservedAt: 1},
		},
		UnplacedVerificationFailures: 2,
		VerifierRejectionsWatched:    true,
	}
	wire, err := proto.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	decoded := &otherlodepb.ProbeManifest{}
	if err := proto.Unmarshal(wire, decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if _, err := r.AcceptManifest(context.Background(), decoded); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Fatal("fields_stripped set on a manifest that lost nothing")
	}
	if n := len(got.GetClassesFailedToInitialize()); n != 1 {
		t.Fatalf("classes_failed_to_initialize has %d entries, want 1", n)
	}
	if !got.GetVerifierRejectionsWatched() {
		t.Fatal("verifier_rejections_watched lost")
	}
	if got.GetUnplacedVerificationFailures() != 2 {
		t.Fatalf("unplaced_verification_failures = %d, want 2", got.GetUnplacedVerificationFailures())
	}
	if k := got.GetProbes()[1].GetKind(); k != otherlodepb.ProbeKind_INITIALIZER_THREW {
		t.Fatalf("probe kind = %v, want INITIALIZER_THREW", k)
	}
}

func TestRedaction_SbomFields_PassIntactAndAreNotFlagged(t *testing.T) {
	identity := protowire.AppendTag(nil, 2, protowire.BytesType)
	identity = protowire.AppendString(identity, "lib")
	dependency := protowire.AppendTag(nil, 1, protowire.VarintType)
	dependency = protowire.AppendVarint(dependency, 1)
	dependency = protowire.AppendTag(dependency, 2, protowire.BytesType)
	dependency = protowire.AppendBytes(dependency, identity)
	dependency = protowire.AppendTag(dependency, 7, protowire.VarintType)
	dependency = protowire.AppendVarint(dependency, 1)
	dependency = protowire.AppendTag(dependency, 8, protowire.BytesType)
	dependency = protowire.AppendString(dependency, "pkg:maven/com.example/lib@1.0")
	component := protowire.AppendTag(nil, 1, protowire.BytesType)
	component = protowire.AppendString(component, "pkg:maven/com.example/lib@1.0")
	for field, value := range map[protowire.Number]string{2: "com.example", 3: "lib", 4: "1.0"} {
		component = protowire.AppendTag(component, field, protowire.BytesType)
		component = protowire.AppendString(component, value)
	}
	component = protowire.AppendTag(component, 5, protowire.VarintType)
	component = protowire.AppendVarint(component, 2)
	edge := protowire.AppendTag(nil, 1, protowire.BytesType)
	edge = protowire.AppendString(edge, "root")
	edge = protowire.AppendTag(edge, 2, protowire.BytesType)
	edge = protowire.AppendString(edge, "pkg:maven/com.example/lib@1.0")
	report := protowire.AppendTag(nil, 1, protowire.VarintType)
	report = protowire.AppendVarint(report, 1)
	for field, value := range map[protowire.Number]string{2: "", 3: "META-INF/sbom/application.cdx.json", 4: "root"} {
		report = protowire.AppendTag(report, field, protowire.BytesType)
		report = protowire.AppendString(report, value)
	}
	report = protowire.AppendTag(report, 5, protowire.BytesType)
	report = protowire.AppendBytes(report, component)
	report = protowire.AppendTag(report, 6, protowire.BytesType)
	report = protowire.AppendBytes(report, edge)
	b, err := proto.Marshal(manifestWith())
	if err != nil {
		t.Fatal(err)
	}
	b = protowire.AppendTag(b, 10, protowire.BytesType)
	b = protowire.AppendBytes(b, dependency)
	b = protowire.AppendTag(b, 25, protowire.BytesType)
	b = protowire.AppendBytes(b, report)
	m := &otherlodepb.ProbeManifest{}
	if err := proto.Unmarshal(b, m); err != nil {
		t.Fatal(err)
	}
	want := proto.Clone(m)
	next := &recordingSink{}

	if _, err := NewRedaction(next, allLiterals(), nil).AcceptManifest(context.Background(), m); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Fatal("fields_stripped set on a manifest whose fields are all known")
	}
	if got.GetSbom().GetLocation() == "" || len(got.GetSbom().GetDependencies()) != 1 || len(got.GetSbom().GetComponents()) != 1 || got.GetSbom().GetComponents()[0].GetScope() != otherlodepb.SbomScope_SBOM_SCOPE_OPTIONAL {
		t.Fatalf("test setup: the SBOM fields did not decode: %v", got.GetSbom())
	}
	if !proto.Equal(got.GetSbom(), want.(*otherlodepb.ProbeManifest).GetSbom()) || !proto.Equal(got.GetDependencies()[0], want.(*otherlodepb.ProbeManifest).GetDependencies()[0]) {
		t.Errorf("redaction changed the SBOM fields: got %v, want %v", got, want)
	}
}

func TestRedaction_NothingToProbeFields_PassIntactAndAreNotFlagged(t *testing.T) {
	entry := protowire.AppendTag(nil, 1, protowire.BytesType)
	entry = protowire.AppendString(entry, "com.example.OwnerRepository")
	entry = protowire.AppendTag(entry, 2, protowire.BytesType)
	entry = protowire.AppendString(entry, "org.springframework.data.jpa.repository.JpaRepository")
	mb, err := proto.Marshal(manifestWith())
	if err != nil {
		t.Fatal(err)
	}
	mb = protowire.AppendTag(mb, 26, protowire.BytesType)
	mb = protowire.AppendBytes(mb, entry)
	m := &otherlodepb.ProbeManifest{}
	if err := proto.Unmarshal(mb, m); err != nil {
		t.Fatal(err)
	}

	unprobed := protowire.AppendTag(nil, 1, protowire.BytesType)
	unprobed = protowire.AppendString(unprobed, "com.example.Marker")
	unprobed = protowire.AppendTag(unprobed, 2, protowire.BytesType)
	unprobed = protowire.AppendString(unprobed, "no concrete methods to probe")
	unprobed = protowire.AppendTag(unprobed, 3, protowire.BytesType)
	unprobed = protowire.AppendString(unprobed, "org.example.lib.Base")
	bb, err := proto.Marshal(baselineWith())
	if err != nil {
		t.Fatal(err)
	}
	bb = protowire.AppendTag(bb, 6, protowire.BytesType)
	bb = protowire.AppendBytes(bb, unprobed)
	bb = protowire.AppendTag(bb, 11, protowire.VarintType)
	bb = protowire.AppendVarint(bb, 1)
	b := &otherlodepb.StaticBaseline{}
	if err := proto.Unmarshal(bb, b); err != nil {
		t.Fatal(err)
	}
	wantManifest, wantBaseline := proto.Clone(m), proto.Clone(b)
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)

	if _, err := r.AcceptManifest(context.Background(), m); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := r.AcceptStaticBaseline(context.Background(), b); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if next.manifests[0].GetResource().GetFieldsStripped() || next.baselines[0].GetResource().GetFieldsStripped() {
		t.Fatal("fields_stripped set on a payload whose fields are all known")
	}
	if len(next.manifests[0].GetNothingToProbeClasses()) != 1 || !next.baselines[0].GetUnprobedReferencesRecorded() || len(next.baselines[0].GetUnprobedClasses()) != 1 || len(next.baselines[0].GetUnprobedClasses()[0].GetReferencedClasses()) != 1 {
		t.Fatalf("test setup: the nothing-to-probe fields did not decode: %v and %v", next.manifests[0], next.baselines[0])
	}
	if !proto.Equal(next.manifests[0], wantManifest) || !proto.Equal(next.baselines[0], wantBaseline) {
		t.Errorf("redaction changed the nothing-to-probe fields: got %v and %v", next.manifests[0], next.baselines[0])
	}
}

func TestRedaction_On_LoopBodyAndErrorReturnKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)
	loop := &otherlodepb.BranchSite{
		Condition: []*otherlodepb.ConditionPart{code("range items")},
		Outcomes:  []*otherlodepb.BranchOutcome{{Role: otherlodepb.BranchRole_LOOP_BODY}},
	}
	check := &otherlodepb.BranchSite{
		Condition: []*otherlodepb.ConditionPart{code("err != nil")},
		Outcomes: []*otherlodepb.BranchOutcome{
			{Role: otherlodepb.BranchRole_TAKEN, Origin: &otherlodepb.BranchOutcome_Routine{Routine: otherlodepb.RoutineKind_ERROR_RETURN}},
			{Role: otherlodepb.BranchRole_FALL_THROUGH},
		},
	}
	wire, err := proto.Marshal(manifestWith(loop, check))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var in otherlodepb.ProbeManifest
	if err := proto.Unmarshal(wire, &in); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if _, err := r.AcceptManifest(context.Background(), &in); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a manifest whose fields the bindings know")
	}
	sites := got.GetProbes()[0].GetBranchSites()
	if role := sites[0].GetOutcomes()[0].GetRole(); role != otherlodepb.BranchRole_LOOP_BODY {
		t.Errorf("loop role = %v, want LOOP_BODY", role)
	}
	if routine := sites[1].GetOutcomes()[0].GetRoutine(); routine != otherlodepb.RoutineKind_ERROR_RETURN {
		t.Errorf("routine = %v, want ERROR_RETURN", routine)
	}
}

func TestRedaction_On_GoGeneratedFileMarkKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)
	mark := func() *otherlodepb.ProbeLocation_GeneratedBy {
		return &otherlodepb.ProbeLocation_GeneratedBy{GeneratedBy: otherlodepb.GeneratedBy_GO_GENERATED_FILE}
	}
	method := &otherlodepb.ProbeLocation{ClassName: "example.com/app", MethodName: "Marshal", Kind: otherlodepb.ProbeKind_METHOD, Origin: mark()}
	branch := &otherlodepb.ProbeLocation{
		ClassName:   "example.com/app",
		MethodName:  "Marshal",
		Kind:        otherlodepb.ProbeKind_BRANCH,
		Origin:      mark(),
		BranchSites: []*otherlodepb.BranchSite{{Condition: []*otherlodepb.ConditionPart{code("err != nil")}}},
	}
	wire, err := proto.Marshal(&otherlodepb.ProbeManifest{Resource: resourceFor("run-1"), Probes: []*otherlodepb.ProbeLocation{method, branch}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var in otherlodepb.ProbeManifest
	if err := proto.Unmarshal(wire, &in); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if _, err := r.AcceptManifest(context.Background(), &in); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a manifest whose fields the bindings know")
	}
	if n := len(got.GetProbes()); n != 2 {
		t.Fatalf("probes = %d, want 2", n)
	}
	for i, p := range got.GetProbes() {
		if mark := p.GetGeneratedBy(); mark != otherlodepb.GeneratedBy_GO_GENERATED_FILE {
			t.Errorf("probe %d generated_by = %v, want GO_GENERATED_FILE", i, mark)
		}
	}
}

func TestRedaction_On_GoModuleDependencyKept(t *testing.T) {
	next := &recordingSink{}
	r := NewRedaction(next, allLiterals(), nil)
	dependency := &otherlodepb.DependencyLocation{
		DependencyId:    1,
		Identities:      []*otherlodepb.DependencyIdentity{{ArtifactId: "github.com/google/uuid", Version: "v1.6.0"}},
		IdentitySource:  otherlodepb.DependencyIdentitySource_GO_MODULE,
		Location:        "github.com/google/uuid@v1.6.0",
		DiscoverySource: otherlodepb.DependencyDiscoverySource_BUILD_INFO,
	}
	method := &otherlodepb.ProbeLocation{
		ClassName:         "example.com/app",
		MethodName:        "NewID",
		Kind:              otherlodepb.ProbeKind_METHOD,
		ReferencedClasses: []string{"github.com/google/uuid"},
	}
	external := &otherlodepb.ExternalClass{ClassName: "github.com/google/uuid", DependencyId: proto.Int32(1)}
	wire, err := proto.Marshal(&otherlodepb.ProbeManifest{
		Resource:        resourceFor("run-1"),
		Probes:          []*otherlodepb.ProbeLocation{method},
		Dependencies:    []*otherlodepb.DependencyLocation{dependency},
		ExternalClasses: []*otherlodepb.ExternalClass{external},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var in otherlodepb.ProbeManifest
	if err := proto.Unmarshal(wire, &in); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if _, err := r.AcceptManifest(context.Background(), &in); err != nil {
		t.Fatalf("accept manifest: %v", err)
	}

	got := next.manifests[0]
	if got.GetResource().GetFieldsStripped() {
		t.Error("fields_stripped set on a manifest whose fields the bindings know")
	}
	if n := len(got.GetDependencies()); n != 1 {
		t.Fatalf("dependencies = %d, want 1", n)
	}
	d := got.GetDependencies()[0]
	if d.GetIdentitySource() != otherlodepb.DependencyIdentitySource_GO_MODULE {
		t.Errorf("identity_source = %v, want GO_MODULE", d.GetIdentitySource())
	}
	if d.GetDiscoverySource() != otherlodepb.DependencyDiscoverySource_BUILD_INFO {
		t.Errorf("discovery_source = %v, want BUILD_INFO", d.GetDiscoverySource())
	}
	if !proto.Equal(d, dependency) {
		t.Errorf("dependency = %v, want %v", d, dependency)
	}
	if n := len(got.GetProbes()); n != 1 {
		t.Fatalf("probes = %d, want 1", n)
	}
	if refs := got.GetProbes()[0].GetReferencedClasses(); len(refs) != 1 || refs[0] != "github.com/google/uuid" {
		t.Errorf("referenced_classes = %v, want [github.com/google/uuid]", refs)
	}
	if n := len(got.GetExternalClasses()); n != 1 {
		t.Fatalf("external classes = %d, want 1", n)
	}
	if !proto.Equal(got.GetExternalClasses()[0], external) {
		t.Errorf("external class = %v, want %v", got.GetExternalClasses()[0], external)
	}
}
