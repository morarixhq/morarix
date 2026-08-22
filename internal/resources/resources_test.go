package resources

import (
	"context"
	"testing"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

type fakeResourcer struct {
	depType graph.DependencyType
	calls   []string
	err     error
}

func (f *fakeResourcer) Type() graph.DependencyType { return f.depType }

func (f *fakeResourcer) Create(ctx context.Context, b provisioning.Binding, servicePath string) error {
	f.calls = append(f.calls, b.DependencyID)
	return f.err
}

func TestEngineCreateSkipsBindingsWithoutResource(t *testing.T) {
	s3 := &fakeResourcer{depType: graph.TypeS3}
	e := NewEngine()
	e.Register(s3)

	plan := &provisioning.Plan{Bindings: []provisioning.Binding{
		{DependencyID: "db", Type: graph.TypePostgres},
		{DependencyID: "uploads", Type: graph.TypeS3, Resource: &graph.Resource{BucketName: "uploads"}},
	}}

	if err := e.Create(context.Background(), "/tmp/svc", plan); err != nil {
		t.Fatalf("Create() error = %v, want nil", err)
	}
	if len(s3.calls) != 1 || s3.calls[0] != "uploads" {
		t.Fatalf("s3 resourcer calls = %v, want exactly [\"uploads\"]", s3.calls)
	}
}

func TestEngineCreateErrorsForUnregisteredType(t *testing.T) {
	e := NewEngine()
	plan := &provisioning.Plan{Bindings: []provisioning.Binding{
		{DependencyID: "uploads", Type: graph.TypeS3, Resource: &graph.Resource{BucketName: "uploads"}},
	}}

	if err := e.Create(context.Background(), "/tmp/svc", plan); err == nil {
		t.Fatal("Create() error = nil, want error for a type with no registered Resourcer")
	}
}

func TestEngineCreatePropagatesResourcerError(t *testing.T) {
	failing := &fakeResourcer{depType: graph.TypeS3, err: errBoom}
	e := NewEngine()
	e.Register(failing)

	plan := &provisioning.Plan{Bindings: []provisioning.Binding{
		{DependencyID: "uploads", Type: graph.TypeS3, Resource: &graph.Resource{BucketName: "uploads"}},
	}}

	if err := e.Create(context.Background(), "/tmp/svc", plan); err == nil {
		t.Fatal("Create() error = nil, want the underlying Resourcer error wrapped")
	}
}

var errBoom = errTest("boom")

type errTest string

func (e errTest) Error() string { return string(e) }
