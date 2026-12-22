package processor

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"

	otherlodepb "buf.build/gen/go/otherlode/otherlode/protocolbuffers/go/otherlode/v1"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	marker        = "marker-7d3e"
	unknownMarker = "unknown-1b6a"
)

func unknownField() []byte {
	return protowire.AppendString(protowire.AppendTag(nil, 999, protowire.BytesType), unknownMarker)
}

func sensitivePaths(md protoreflect.MessageDescriptor, above []protoreflect.MessageDescriptor) [][]protoreflect.FieldDescriptor {
	if md == (&otherlodepb.ConditionPart{}).ProtoReflect().Descriptor() {
		return [][]protoreflect.FieldDescriptor{{}}
	}
	if slices.Contains(above, md) {
		return nil
	}
	above = append(above, md)
	var paths [][]protoreflect.FieldDescriptor
	for i := 0; i < md.Fields().Len(); i++ {
		fd := md.Fields().Get(i)
		child := fd.Message()
		if fd.IsMap() {
			child = fd.MapValue().Message()
		}
		if child != nil {
			for _, rest := range sensitivePaths(child, above) {
				paths = append(paths, append([]protoreflect.FieldDescriptor{fd}, rest...))
			}
		} else if fd.Kind() == protoreflect.StringKind && strings.HasSuffix(string(fd.Name()), "_key") {
			paths = append(paths, []protoreflect.FieldDescriptor{fd})
		}
	}
	return paths
}

func fillPath(t *testing.T, m protoreflect.Message, path []protoreflect.FieldDescriptor) {
	t.Helper()
	m.SetUnknown(unknownField())
	if len(path) == 0 {
		part, ok := m.Interface().(*otherlodepb.ConditionPart)
		if !ok {
			t.Fatalf("path ends at %s", m.Descriptor().FullName())
		}
		part.SetKind(otherlodepb.ConditionPartKind_STRING_LITERAL)
		part.SetText(marker)
		return
	}
	fd := path[0]
	switch {
	case fd.IsMap():
		t.Fatalf("%s is a map: fill it here", fd.FullName())
	case fd.Message() != nil && fd.IsList():
		list := m.Mutable(fd).List()
		for range 2 {
			element := list.NewElement()
			fillPath(t, element.Message(), path[1:])
			list.Append(element)
		}
	case fd.Message() != nil:
		fillPath(t, m.Mutable(fd).Message(), path[1:])
	case fd.IsList():
		for range 2 {
			m.Mutable(fd).List().Append(protoreflect.ValueOfString(marker))
		}
	default:
		m.Set(fd, protoreflect.ValueOfString(marker))
	}
}

func accept(t *testing.T, r *Redaction, msg proto.Message) {
	t.Helper()
	var err error
	switch m := msg.(type) {
	case *otherlodepb.DeltaBatch:
		_, err = r.AcceptDeltaBatch(context.Background(), m)
	case *otherlodepb.ProbeManifest:
		_, err = r.AcceptManifest(context.Background(), m)
	case *otherlodepb.StaticBaseline:
		_, err = r.AcceptStaticBaseline(context.Background(), m)
	case *otherlodepb.ClassListing:
		_, err = r.AcceptClassListing(context.Background(), m)
	default:
		t.Fatalf("no Accept method for %T", msg)
	}
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
}

func TestRedaction_VisitsEveryConditionPartAndKeyField(t *testing.T) {
	visited := 0
	for _, payload := range []proto.Message{
		&otherlodepb.DeltaBatch{}, &otherlodepb.ProbeManifest{}, &otherlodepb.StaticBaseline{}, &otherlodepb.ClassListing{},
	} {
		for _, path := range sensitivePaths(payload.ProtoReflect().Descriptor(), nil) {
			names := []string{string(payload.ProtoReflect().Descriptor().Name())}
			for _, fd := range path {
				names = append(names, string(fd.Name()))
			}
			name := strings.Join(names, ".")
			msg := payload.ProtoReflect().New()
			fillPath(t, msg, path)
			before, err := proto.Marshal(msg.Interface())
			if err != nil || !bytes.Contains(before, []byte(marker)) {
				t.Fatalf("%s: the marker was not set: %v", name, err)
			}

			accept(t, NewRedaction(&recordingSink{}, allLiterals(), slog.New(slog.DiscardHandler)), msg.Interface())

			after, err := proto.Marshal(msg.Interface())
			if err != nil {
				t.Fatalf("%s: marshal: %v", name, err)
			}
			if bytes.Contains(after, []byte(marker)) {
				t.Errorf("%s passes redaction unchanged", name)
			}
			if bytes.Contains(after, []byte(unknownMarker)) {
				t.Errorf("%s keeps an unknown field", name)
			}
			t.Log(name)
			visited++
		}
	}
	if visited == 0 {
		t.Fatal("the walk found no ConditionPart or key field")
	}
}

func TestDropUnknown_ReachesMapValues(t *testing.T) {
	value := structpb.NewStringValue("known")
	value.ProtoReflect().SetUnknown(protowire.AppendString(protowire.AppendTag(nil, 999, protowire.BytesType), marker))
	msg := &structpb.Struct{Fields: map[string]*structpb.Value{"k": value}}

	if !dropUnknown(msg.ProtoReflect()) {
		t.Error("dropUnknown reported no field dropped")
	}
	if len(value.ProtoReflect().GetUnknown()) != 0 {
		t.Error("the map value kept its unknown field")
	}
}

func TestRedaction_LogsNeverHoldTheRedactedText(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	r := NewRedaction(&recordingSink{}, allLiterals(), logger)
	unknown := protowire.AppendString(protowire.AppendTag(nil, 999, protowire.BytesType), marker)

	parts := func() []*otherlodepb.ConditionPart { return []*otherlodepb.ConditionPart{literal(marker)} }
	const branchKey, siteKey = "original-branch-key-8a21", "original-site-key-3c97"
	keyed := func() *otherlodepb.BranchSite {
		s := site(parts(), parts())
		s.SiteKey = ptr(siteKey)
		return s
	}
	manifest := manifestWith(keyed())
	manifest.Probes[0].BranchKey = ptr(branchKey)
	manifest.ProtoReflect().SetUnknown(unknown)
	baseline := baselineWith(keyed())
	baseline.ProtoReflect().SetUnknown(unknown)
	batch := &otherlodepb.DeltaBatch{Resource: resourceFor("run-2")}
	batch.ProtoReflect().SetUnknown(unknown)
	listing := listingWith("com.example.A")
	listing.ProtoReflect().SetUnknown(unknown)
	for _, msg := range []proto.Message{manifest, baseline, batch, listing} {
		accept(t, r, msg)
	}

	got := logs.String()
	if !strings.Contains(got, "redacted string literals") || !strings.Contains(got, "dropped fields") {
		t.Fatalf("expected the redaction and stripping logs, got:\n%s", got)
	}
	for _, s := range []string{marker, branchKey, siteKey} {
		if strings.Contains(got, s) {
			t.Errorf("the log holds %q:\n%s", s, got)
		}
	}
	if strings.Contains(got, string(testSecret)) {
		t.Errorf("the log holds the secret:\n%s", got)
	}
}
