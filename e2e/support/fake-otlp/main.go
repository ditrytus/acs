// Command fake-otlp is the OTLP/HTTP receiver of the end-to-end suite. It
// listens on a free port, accepts `POST /v1/traces` and `POST /v1/logs` with a
// protobuf body, and appends to the file named by --out one JSON line per
// request (its headers), one per span and one per log record. It prints its
// base URL on the first line of stdout.
package main

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	logcollector "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	logpb "go.opentelemetry.io/proto/otlp/logs/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

type line map[string]any

func main() {
	out := flag.String("out", "", "file that receives one JSON line per request and per span")
	flag.Parse()
	if *out == "" {
		log.Fatal("fake-otlp: --out is required")
	}
	f, err := os.OpenFile(*out, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		log.Fatal(err)
	}
	var mu sync.Mutex
	write := func(lines []line) {
		mu.Lock()
		defer mu.Unlock()
		for _, l := range lines {
			b, _ := json.Marshal(l)
			_, _ = f.Write(append(b, '\n'))
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/traces", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req collector.ExportTraceServiceRequest
		if err := proto.Unmarshal(body, &req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		headers := map[string]string{}
		for name, values := range r.Header {
			headers[strings.ToLower(name)] = strings.Join(values, ",")
		}
		lines := []line{{"kind": "request", "headers": headers}}
		for _, rs := range req.ResourceSpans {
			res := attrs(rs.GetResource().GetAttributes())
			for _, ss := range rs.ScopeSpans {
				for _, s := range ss.Spans {
					lines = append(lines, spanLine(s, res))
				}
			}
		}
		write(lines)
		resp, _ := proto.Marshal(&collector.ExportTraceServiceResponse{})
		w.Header().Set("Content-Type", "application/x-protobuf")
		_, _ = w.Write(resp)
	})

	mux.HandleFunc("POST /v1/logs", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req logcollector.ExportLogsServiceRequest
		if err := proto.Unmarshal(body, &req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		headers := map[string]string{}
		for name, values := range r.Header {
			headers[strings.ToLower(name)] = strings.Join(values, ",")
		}
		lines := []line{{"kind": "request", "headers": headers}}
		for _, rl := range req.ResourceLogs {
			res := attrs(rl.GetResource().GetAttributes())
			for _, sl := range rl.ScopeLogs {
				for _, rec := range sl.LogRecords {
					lines = append(lines, logLine(rec, res))
				}
			}
		}
		write(lines)
		resp, _ := proto.Marshal(&logcollector.ExportLogsServiceResponse{})
		w.Header().Set("Content-Type", "application/x-protobuf")
		_, _ = w.Write(resp)
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("http://%s\n", ln.Addr())
	log.Fatal(http.Serve(ln, mux))
}

func spanLine(s *tracepb.Span, resource map[string]any) line {
	l := line{
		"kind":       "span",
		"trace_id":   hex.EncodeToString(s.TraceId),
		"span_id":    hex.EncodeToString(s.SpanId),
		"parent_id":  hex.EncodeToString(s.ParentSpanId),
		"name":       s.Name,
		"start":      time.Unix(0, int64(s.StartTimeUnixNano)).UTC().Format(time.RFC3339Nano),
		"end":        time.Unix(0, int64(s.EndTimeUnixNano)).UTC().Format(time.RFC3339Nano),
		"attributes": attrs(s.Attributes),
		"resource":   resource,
	}
	events := []any{}
	for _, e := range s.GetEvents() {
		events = append(events, map[string]any{
			"name":       e.Name,
			"time":       time.Unix(0, int64(e.TimeUnixNano)).UTC().Format(time.RFC3339Nano),
			"attributes": attrs(e.Attributes),
		})
	}
	links := []any{}
	for _, k := range s.GetLinks() {
		links = append(links, map[string]any{
			"trace_id":   hex.EncodeToString(k.TraceId),
			"span_id":    hex.EncodeToString(k.SpanId),
			"attributes": attrs(k.Attributes),
		})
	}
	l["events"], l["links"] = events, links
	return l
}

func logLine(r *logpb.LogRecord, resource map[string]any) line {
	return line{
		"kind":       "log",
		"trace_id":   hex.EncodeToString(r.TraceId),
		"span_id":    hex.EncodeToString(r.SpanId),
		"time":       time.Unix(0, int64(r.TimeUnixNano)).UTC().Format(time.RFC3339Nano),
		"severity":   r.SeverityText,
		"body":       value(r.Body),
		"attributes": attrs(r.Attributes),
		"resource":   resource,
	}
}

func attrs(kv []*common.KeyValue) map[string]any {
	m := map[string]any{}
	for _, a := range kv {
		m[a.Key] = value(a.Value)
	}
	return m
}

func value(v *common.AnyValue) any {
	switch x := v.GetValue().(type) {
	case *common.AnyValue_StringValue:
		return x.StringValue
	case *common.AnyValue_IntValue:
		return x.IntValue
	case *common.AnyValue_BoolValue:
		return x.BoolValue
	case *common.AnyValue_DoubleValue:
		return x.DoubleValue
	case *common.AnyValue_ArrayValue:
		out := []any{}
		for _, e := range x.ArrayValue.Values {
			out = append(out, value(e))
		}
		return out
	}
	return nil
}
