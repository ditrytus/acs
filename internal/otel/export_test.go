package otel

import (
	"errors"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

func TestResolveEndpoint(t *testing.T) {
	yaml := board.Config{Otel: &board.OtelConfig{Endpoint: "https://otlp.example.com/base/"}}
	tests := []struct {
		name     string
		env      map[string]string
		cfg      board.Config
		wantURL  string
		wantLogs string
		wantErr  string
	}{
		{name: "the environment names the endpoint", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://a:4318"}},
		{name: "the traces endpoint names it", env: map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://a:4318/x"}},
		{name: "the environment wins over acs.yaml", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://a:4318"}, cfg: yaml},
		{name: "acs.yaml is the fallback", cfg: yaml, wantURL: "https://otlp.example.com/base/v1/traces", wantLogs: "https://otlp.example.com/base/v1/logs"},
		{name: "no endpoint", wantErr: "OTEL_EXPORTER_OTLP_ENDPOINT, or otel.endpoint in acs.yaml"},
		{name: "grpc is refused", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://a", "OTEL_EXPORTER_OTLP_PROTOCOL": "grpc"}, wantErr: "only http/protobuf is supported"},
		{name: "the traces protocol is checked too", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://a", "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL": "http/json"}, wantErr: "only http/protobuf is supported"},
		{name: "http/protobuf is fine", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://a", "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf"}},
		{name: "a logs variable wins over acs.yaml for logs", env: map[string]string{"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "http://l:4318"}, cfg: yaml, wantURL: "https://otlp.example.com/base/v1/traces"},
		{name: "a file endpoint that is no URL", cfg: board.Config{Otel: &board.OtelConfig{Endpoint: "localhost:4318"}}, wantErr: "must be an http or https URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveEndpoint(func(k string) string { return tt.env[k] }, tt.cfg)
			if tt.wantErr != "" {
				if !errors.Is(err, ErrUsage) || !strings.Contains(err.Error(), tt.wantErr) || strings.Contains(err.Error(), "\n") {
					t.Fatalf("err = %v, want one usage line with %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || got.URL != tt.wantURL || got.LogsURL != tt.wantLogs {
				t.Errorf("endpoint = %+v, %v; want URL %q and logs URL %q", got, err, tt.wantURL, tt.wantLogs)
			}
		})
	}
}

func TestConfiguredIsTrueOnlyForAUsableEndpoint(t *testing.T) {
	none := func(string) string { return "" }
	if Configured(none, board.Config{}) {
		t.Error("nothing is set, yet Configured is true")
	}
	if !Configured(none, board.Config{Otel: &board.OtelConfig{Endpoint: "http://a"}}) {
		t.Error("acs.yaml names an endpoint, yet Configured is false")
	}
}

func TestCheckLogs(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		ep      Endpoint
		wantErr bool
	}{
		{name: "acs.yaml gave a logs address", ep: Endpoint{URL: "http://a/v1/traces", LogsURL: "http://a/v1/logs"}},
		{name: "the generic variable", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://a"}},
		{name: "the logs variable", env: map[string]string{"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "http://a/v1/logs"}},
		{name: "only the traces variable", env: map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://a/v1/traces"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckLogs(func(k string) string { return tt.env[k] }, tt.ep)
			if tt.wantErr != (err != nil) || (err != nil && !errors.Is(err, ErrUsage)) {
				t.Errorf("CheckLogs = %v, want error %v (a usage error)", err, tt.wantErr)
			}
		})
	}
}
