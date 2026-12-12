// SPDX-FileCopyrightText: 2026 Paulo Almeida <almeidapaulopt@gmail.com>
// SPDX-License-Identifier: MIT

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

// strPtr returns a pointer to v, simulating an explicitly set http.hostname
// value in the configuration.
func strPtr(v string) *string { return &v }

// TestApplyDockerDefaults_HTTPHostname verifies the behavior matrix for the
// http.hostname key inside and outside Docker. The key is a *string so an
// explicit value (e.g. 127.0.0.1, keeping the dashboard on the container's
// loopback) is distinguishable from an absent key: inside Docker only an
// absent key defaults to 0.0.0.0 (issue #573, second half — same
// unset-vs-explicit defect as adminAllowLocalhost).
//
// NOTE: mutates the inDocker package seam — no t.Parallel().
func TestApplyDockerDefaults_HTTPHostname(t *testing.T) {
	tests := []struct {
		value    *string // nil = key absent from the configuration
		name     string
		inDocker bool
	}{
		{
			name:     "docker with key absent defaults to 0.0.0.0",
			inDocker: true,
			value:    nil,
		},
		{
			name:     "docker with explicit 127.0.0.1 is respected (issue #573)",
			inDocker: true,
			value:    strPtr("127.0.0.1"),
		},
		{
			name:     "docker with explicit localhost is respected",
			inDocker: true,
			value:    strPtr("localhost"),
		},
		{
			name:     "docker with explicit 0.0.0.0 is respected",
			inDocker: true,
			value:    strPtr("0.0.0.0"),
		},
		{
			name:     "outside docker with key absent stays 127.0.0.1",
			inDocker: false,
			value:    nil,
		},
		{
			name:     "outside docker with explicit value is respected",
			inDocker: false,
			value:    strPtr("dashboard.internal"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setInDocker(t, tt.inDocker)

			// An explicit value must win; an absent key falls back to the
			// Docker default inside containers and the conservative
			// default everywhere else.
			want := dockerHTTPHostname
			if !tt.inDocker {
				want = defaultHTTPHostname
			}
			if tt.value != nil {
				want = *tt.value
			}

			cfg := &Data{HTTP: HTTPConfig{Hostname: tt.value, Port: 8080}}
			cfg.applyDockerDefaults(zerolog.Nop())

			if got := cfg.HTTPHostnameOrDefault(); got != want {
				t.Errorf("HTTPHostnameOrDefault() = %q, want %q", got, want)
			}

			// An explicit operator value must be preserved as-is.
			if tt.value != nil {
				if cfg.HTTP.Hostname == nil {
					t.Fatal("explicit value was replaced: pointer is nil after applyDockerDefaults")
				}
				if *cfg.HTTP.Hostname != *tt.value {
					t.Errorf("explicit value changed: got %q, want %q", *cfg.HTTP.Hostname, *tt.value)
				}
			}
		})
	}
}

// TestHTTPHostname_YAMLSetNess proves the *string field tracks key presence
// in the YAML file: present → non-nil pointer, absent → nil.
//
// NOTE: does not mutate globals, but shares the inDocker seam file's helpers
// and belongs to the same behavior cluster.
func TestHTTPHostname_YAMLSetNess(t *testing.T) {
	loadData := func(t *testing.T, yamlContent string) *Data {
		t.Helper()
		path := filepath.Join(t.TempDir(), "tsdproxy.yaml")
		if err := os.WriteFile(path, []byte(yamlContent), 0o600); err != nil {
			t.Fatalf("writing config file: %v", err)
		}
		cfg := &Data{}
		f := NewConfigFile(zerolog.Nop(), path, cfg)
		if err := f.Load(); err != nil {
			t.Fatalf("Load() error: %v", err)
		}
		return cfg
	}

	t.Run("explicit hostname loads as non-nil", func(t *testing.T) {
		cfg := loadData(t, "http:\n  hostname: 127.0.0.1\n  port: 8080\n")
		if cfg.HTTP.Hostname == nil {
			t.Fatal("HTTP.Hostname = nil, want non-nil (key present in file)")
		}
		if *cfg.HTTP.Hostname != "127.0.0.1" {
			t.Errorf("*HTTP.Hostname = %q, want 127.0.0.1", *cfg.HTTP.Hostname)
		}
	})

	t.Run("absent key loads as nil", func(t *testing.T) {
		cfg := loadData(t, "http:\n  port: 9000\n")
		if cfg.HTTP.Hostname != nil {
			t.Errorf("HTTP.Hostname = %q, want nil (key absent from file)", *cfg.HTTP.Hostname)
		}
	})
}

// TestHTTPHostname_SaveRoundTrip verifies the generated config file omits
// the key when unset and writes the explicit value when set.
//
// NOTE: does not mutate globals, but shares the inDocker seam file's helpers
// and belongs to the same behavior cluster.
func TestHTTPHostname_SaveRoundTrip(t *testing.T) {
	save := func(t *testing.T, cfg *Data) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "tsdproxy.yaml")
		f := NewConfigFile(zerolog.Nop(), path, cfg)
		if err := f.Save(); err != nil {
			t.Fatalf("Save() error: %v", err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading saved config: %v", err)
		}
		return string(data)
	}

	t.Run("nil pointer omits key", func(t *testing.T) {
		content := save(t, &Data{})
		if strings.Contains(content, "hostname") {
			t.Errorf("saved config contains hostname, want omitted:\n%s", content)
		}
	})

	t.Run("explicit value is written to file", func(t *testing.T) {
		content := save(t, &Data{HTTP: HTTPConfig{Hostname: strPtr("127.0.0.1")}})
		if !strings.Contains(content, "hostname: 127.0.0.1") {
			t.Errorf("saved config missing \"hostname: 127.0.0.1\":\n%s", content)
		}
	})
}

// TestHTTPHostname_Accessor proves the accessor falls back to the
// conservative default for absent and empty values without mutating the
// underlying field.
//
// NOTE: does not mutate globals, but shares the inDocker seam file's helpers
// and belongs to the same behavior cluster.
func TestHTTPHostname_Accessor(t *testing.T) {
	t.Run("nil returns default", func(t *testing.T) {
		cfg := &Data{}
		if got := cfg.HTTPHostnameOrDefault(); got != defaultHTTPHostname {
			t.Errorf("HTTPHostnameOrDefault() = %q, want %q", got, defaultHTTPHostname)
		}
		if cfg.HTTP.Hostname != nil {
			t.Error("accessor mutated field: want nil after call")
		}
	})

	t.Run("empty string returns default", func(t *testing.T) {
		cfg := &Data{HTTP: HTTPConfig{Hostname: strPtr("")}}
		if got := cfg.HTTPHostnameOrDefault(); got != defaultHTTPHostname {
			t.Errorf("HTTPHostnameOrDefault() = %q, want %q", got, defaultHTTPHostname)
		}
	})

	t.Run("explicit value returned as-is", func(t *testing.T) {
		cfg := &Data{HTTP: HTTPConfig{Hostname: strPtr("localhost")}}
		if got := cfg.HTTPHostnameOrDefault(); got != "localhost" {
			t.Errorf("HTTPHostnameOrDefault() = %q, want localhost", got)
		}
	})
}

// TestHTTPHostname_Validation proves the omitempty validate tag accepts nil
// and rejects malformed explicit values, guarding against both regression
// directions of the #574 validate-tag lesson: a non-omitempty tag fails nil
// pointers, while no tag at all would accept garbage.
//
// NOTE: does not mutate globals, but shares the inDocker seam file's helpers
// and belongs to the same behavior cluster.
func TestHTTPHostname_Validation(t *testing.T) {
	newValidData := func(hostname *string) *Data {
		return &Data{
			DefaultProxyProvider: "default",
			Tailscale: TailscaleProxyProviderConfig{
				DataDir: t.TempDir(),
				Providers: map[string]*TailscaleServerConfig{
					"default": {
						ControlURL:         defaultControlURL,
						MaxCertConcurrency: 2,
						AuthRetry:          AuthRetryConfig{MaxAttempts: 3},
					},
				},
			},
			Docker:               map[string]*DockerTargetProviderConfig{},
			Lists:                map[string]*ListTargetProviderConfig{},
			Incus:                map[string]*IncusTargetProviderConfig{},
			Proxmox:              map[string]*ProxmoxTargetProviderConfig{},
			Log:                  LogConfig{Level: "info"},
			HTTP:                 HTTPConfig{Hostname: hostname, Port: 8080},
			ShutdownDrainSeconds: 0,
			ProxyAccessLog:       true,
			CleanupDNS:           true,
			CleanupTLS:           true,
		}
	}

	for name, tc := range map[string]struct {
		hostname *string
		wantErr  bool
	}{
		"unset (nil) is valid":      {hostname: nil, wantErr: false},
		"empty string is invalid":   {hostname: strPtr(""), wantErr: true},
		"loopback IP is valid":      {hostname: strPtr("127.0.0.1"), wantErr: false},
		"localhost is valid":        {hostname: strPtr("localhost"), wantErr: false},
		"wildcard IP is valid":      {hostname: strPtr("0.0.0.0"), wantErr: false},
		"garbage string is invalid": {hostname: strPtr("not a hostname!"), wantErr: true},
		"empty spaces are invalid":  {hostname: strPtr("   "), wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			err := testValidate.Struct(newValidData(tc.hostname))
			if (err != nil) != tc.wantErr {
				t.Errorf("validate.Struct() with hostname %v error = %v, wantErr %v", tc.hostname, err, tc.wantErr)
			}
		})
	}
}
