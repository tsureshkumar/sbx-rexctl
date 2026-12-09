package tunnel

import "testing"

func TestResolveEndpoint(t *testing.T) {
	tests := []struct {
		name         string
		raw          string
		wantEndpoint string
		wantPort     int
		wantErr      bool
	}{
		{
			name:         "numeric port",
			raw:          "11434",
			wantEndpoint: "http://127.0.0.1:11434/v1",
			wantPort:     11434,
		},
		{
			name:         "localhost without path",
			raw:          "http://localhost:1234",
			wantEndpoint: "http://127.0.0.1:1234/v1",
			wantPort:     1234,
		},
		{
			name:         "loopback with custom path",
			raw:          "http://127.0.0.1:8080/openai/v1",
			wantEndpoint: "http://127.0.0.1:8080/openai/v1",
			wantPort:     8080,
		},
		{
			name:         "host.docker.internal skips tunnel",
			raw:          "http://host.docker.internal:11434/v1",
			wantEndpoint: "http://host.docker.internal:11434/v1",
			wantPort:     0,
		},
		{
			name:    "invalid port",
			raw:     "99999",
			wantErr: true,
		},
		{
			name:    "loopback missing port",
			raw:     "http://localhost/v1",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ep, port, err := ResolveEndpoint(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got ep=%q port=%d", ep, port)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ep != tc.wantEndpoint || port != tc.wantPort {
				t.Fatalf("got (%q, %d), want (%q, %d)", ep, port, tc.wantEndpoint, tc.wantPort)
			}
		})
	}
}
