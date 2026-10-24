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
		name    string
		env     map[string]string
		cfg     board.Config
		wantURL string
		wantErr string
	}{
		{name: "the environment names the endpoint", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://a:4318"}},
		{name: "the traces endpoint names it", env: map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://a:4318/x"}},
		{name: "the environment wins over acs.yaml", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://a:4318"}, cfg: yaml},
		{name: "acs.yaml is the fallback", cfg: yaml, wantURL: "https://otlp.example.com/base/v1/traces"},
		{name: "no endpoint", wantErr: "OTEL_EXPORTER_OTLP_ENDPOINT, or otel.endpoint in acs.yaml"},
		{name: "grpc is refused", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://a", "OTEL_EXPORTER_OTLP_PROTOCOL": "grpc"}, wantErr: "only http/protobuf is supported"},
		{name: "the traces protocol is checked too", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://a", "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL": "http/json"}, wantErr: "only http/protobuf is supported"},
		{name: "http/protobuf is fine", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://a", "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf"}},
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
			if err != nil || got.URL != tt.wantURL {
				t.Errorf("endpoint = %+v, %v; want URL %q", got, err, tt.wantURL)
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
