package otel

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/version"
)

// ErrUsage marks a configuration error that the caller fixes by changing
// the environment or acs.yaml. `acs otel` exits 2 for it.
var ErrUsage = errors.New("otel configuration")

type usageError string

func (e usageError) Error() string        { return string(e) }
func (e usageError) Is(target error) bool { return target == ErrUsage }

func usagef(format string, args ...any) error {
	return usageError(fmt.Sprintf(format, args...))
}

// Error text of the two refusals.
const (
	noEndpointMessage = "no OTLP endpoint: set OTEL_EXPORTER_OTLP_ENDPOINT, or otel.endpoint in acs.yaml"
	protocolMessage   = "only http/protobuf is supported; set OTEL_EXPORTER_OTLP_PROTOCOL to http/protobuf or leave it unset"
)

// An Endpoint says where the spans go.
type Endpoint struct {
	// URL is the full URL of the traces path, set only when the endpoint
	// comes from acs.yaml. When it is empty, the OTLP exporter reads the
	// OTEL_EXPORTER_OTLP_* variables itself.
	URL string
}

// Configured reports whether getenv or cfg names an OTLP endpoint.
func Configured(getenv func(string) string, cfg board.Config) bool {
	_, err := ResolveEndpoint(getenv, cfg)
	return err == nil
}

// ResolveEndpoint chooses the endpoint: the standard OTLP variables first,
// then otel.endpoint of acs.yaml. It refuses a protocol other than
// http/protobuf.
func ResolveEndpoint(getenv func(string) string, cfg board.Config) (Endpoint, error) {
	for _, name := range []string{"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "OTEL_EXPORTER_OTLP_PROTOCOL"} {
		if v := strings.TrimSpace(getenv(name)); v != "" && v != "http/protobuf" {
			return Endpoint{}, usagef("%s is %q: %s", name, v, protocolMessage)
		}
	}
	for _, name := range []string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_ENDPOINT"} {
		if strings.TrimSpace(getenv(name)) != "" {
			return Endpoint{}, nil
		}
	}
	if cfg.Otel != nil && cfg.Otel.Endpoint != "" {
		u, err := url.Parse(cfg.Otel.Endpoint)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return Endpoint{}, usagef("otel.endpoint in acs.yaml is %q: it must be an http or https URL", cfg.Otel.Endpoint)
		}
		u.Path = strings.TrimSuffix(u.Path, "/") + "/v1/traces"
		return Endpoint{URL: u.String()}, nil
	}
	return Endpoint{}, usagef("%s", noEndpointMessage)
}

// An Exporter sends spans to an OTLP/HTTP endpoint.
type Exporter struct {
	exp sdktrace.SpanExporter
	res *resource.Resource
}

// NewExporter makes the exporter for project p. The resource names the
// project: service.name is its name unless OTEL_SERVICE_NAME sets another,
// and OTEL_RESOURCE_ATTRIBUTES adds to it.
func NewExporter(ctx context.Context, p *board.Project, ep Endpoint) (*Exporter, error) {
	var opts []otlptracehttp.Option
	if ep.URL != "" {
		opts = append(opts, otlptracehttp.WithEndpointURL(ep.URL))
	}
	exp, err := otlptracehttp.New(ctx, opts...)
	if err != nil {
		return nil, err
	}
	res, err := resource.New(ctx,
		resource.WithAttributes(
			attribute.String("service.name", p.Config.Name),
			attribute.String("service.version", version.Version),
			attribute.String("acs.project", p.Config.Name),
			attribute.String("acs.prefix", p.Config.Prefix),
		),
		resource.WithFromEnv(),
	)
	if err != nil {
		return nil, err
	}
	return &Exporter{exp: exp, res: res}, nil
}

// Export sends spans in one request.
func (x *Exporter) Export(ctx context.Context, spans []Span) error {
	if len(spans) == 0 {
		return nil
	}
	stubs := make(tracetest.SpanStubs, len(spans))
	for i, s := range spans {
		stubs[i] = stub(s, x.res)
	}
	return x.exp.ExportSpans(ctx, stubs.Snapshots())
}

// Shutdown releases the exporter.
func (x *Exporter) Shutdown(ctx context.Context) error { return x.exp.Shutdown(ctx) }

func stub(s Span, res *resource.Resource) tracetest.SpanStub {
	ctx := func(t [16]byte, id [8]byte) trace.SpanContext {
		return trace.NewSpanContext(trace.SpanContextConfig{TraceID: t, SpanID: id, TraceFlags: trace.FlagsSampled})
	}
	out := tracetest.SpanStub{
		Name:                 s.Name,
		SpanContext:          ctx(s.TraceID, s.SpanID),
		SpanKind:             trace.SpanKindInternal,
		StartTime:            s.Start,
		EndTime:              s.End,
		Attributes:           s.Attrs,
		Resource:             res,
		InstrumentationScope: instrumentation.Scope{Name: "acs", Version: version.Version},
	}
	if s.ParentID != ([8]byte{}) {
		out.Parent = ctx(s.TraceID, s.ParentID)
	}
	for _, e := range s.Events {
		out.Events = append(out.Events, sdktrace.Event{Name: e.Name, Time: e.Time, Attributes: e.Attrs})
	}
	for _, l := range s.Links {
		out.Links = append(out.Links, sdktrace.Link{SpanContext: ctx(l.TraceID, l.SpanID), Attributes: l.Attrs})
	}
	return out
}
