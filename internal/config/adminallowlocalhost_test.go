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

// boolPtr returns a pointer to v, simulating an explicitly set
// adminAllowLocalhost value in the configuration.
func boolPtr(v bool) *bool { return &v }

// setInDocker overrides the inDocker test seam for the duration of the test.
func setInDocker(t *testing.T, running bool) {
	t.Helper()
	orig := inDocker
	inDocker = func() bool { return running }
	t.Cleanup(func() { inDocker = orig })
}

// TestApplyDockerDefaults_AdminAllowLocalhost verifies the behavior matrix
// for the adminAllowLocalhost key inside and outside Docker. The key is a
// *bool so "unset" (nil) is distinguishable from an explicit false: inside
// Docker only an absent key enables the localhost bypass (issue #573).
//
// NOTE: mutates the inDocker package seam — no t.Parallel().
func TestApplyDockerDefaults_AdminAllowLocalhost(t *testing.T) {
	tests := []struct {
		value       *bool // nil = key absent from the configuration
		name        string
		inDocker    bool
		wantEnabled bool
	}{
		{
			name:        "docker with key absent enables bypass",
			inDocker:    true,
			value:       nil,
			wantEnabled: true,
		},
		{
			name:        "docker with explicit false stays disabled (issue #573)",
			inDocker:    true,
			value:       boolPtr(false),
			wantEnabled: false,
		},
		{
			name:        "docker with explicit true stays enabled",
			inDocker:    true,
			value:       boolPtr(true),
			wantEnabled: true,
		},
		{
			name:        "outside docker with key absent stays disabled",
			inDocker:    false,
			value:       nil,
			wantEnabled: false,
		},
		{
			name:        "outside docker with explicit false stays disabled",
			inDocker:    false,
			value:       boolPtr(false),
			wantEnabled: false,
		},
		{
			name:        "outside docker with explicit true stays enabled",
			inDocker:    false,
			value:       boolPtr(true),
			wantEnabled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setInDocker(t, tt.inDocker)

			cfg := &Data{AdminAllowLocalhost: tt.value}
			cfg.applyDockerDefaults(zerolog.Nop())

			if got := cfg.AdminAllowLocalhostEnabled(); got != tt.wantEnabled {
				t.Errorf("AdminAllowLocalhostEnabled() = %v, want %v", got, tt.wantEnabled)
			}

			// An explicit operator value must be preserved as-is.
			if tt.value != nil {
				if cfg.AdminAllowLocalhost == nil {
					t.Fatal("explicit value was replaced: pointer is nil after applyDockerDefaults")
				}
				if *cfg.AdminAllowLocalhost != *tt.value {
					t.Errorf("explicit value changed: got %v, want %v", *cfg.AdminAllowLocalhost, *tt.value)
				}
			}
		})
	}
}

// TestAdminAllowLocalhost_YAMLSetNess proves the *bool field tracks key
// presence in the YAML file: present → non-nil pointer, absent → nil.
//
// NOTE: does not mutate globals, but shares the inDocker seam file's helpers
// and belongs to the same behavior cluster.
func TestAdminAllowLocalhost_YAMLSetNess(t *testing.T) {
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

	t.Run("explicit false loads as non-nil false", func(t *testing.T) {
		cfg := loadData(t, "adminAllowLocalhost: false\n")
		if cfg.AdminAllowLocalhost == nil {
			t.Fatal("AdminAllowLocalhost = nil, want non-nil (key present in file)")
		}
		if *cfg.AdminAllowLocalhost {
			t.Error("*AdminAllowLocalhost = true, want false")
		}
	})

	t.Run("explicit true loads as non-nil true", func(t *testing.T) {
		cfg := loadData(t, "adminAllowLocalhost: true\n")
		if cfg.AdminAllowLocalhost == nil {
			t.Fatal("AdminAllowLocalhost = nil, want non-nil (key present in file)")
		}
		if !*cfg.AdminAllowLocalhost {
			t.Error("*AdminAllowLocalhost = false, want true")
		}
	})

	t.Run("absent key loads as nil", func(t *testing.T) {
		cfg := loadData(t, "proxyAccessLog: true\n")
		if cfg.AdminAllowLocalhost != nil {
			t.Errorf("AdminAllowLocalhost = %v, want nil (key absent from file)", *cfg.AdminAllowLocalhost)
		}
	})
}

// TestAdminAllowLocalhost_SaveRoundTrip verifies the generated config file
// omits the key when unset and writes the explicit value when set.
//
// NOTE: does not mutate globals, but shares the inDocker seam file's helpers
// and belongs to the same behavior cluster.
func TestAdminAllowLocalhost_SaveRoundTrip(t *testing.T) {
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
		if strings.Contains(content, "adminAllowLocalhost") {
			t.Errorf("saved config contains adminAllowLocalhost, want omitted:\n%s", content)
		}
	})

	t.Run("explicit false is written to file", func(t *testing.T) {
		content := save(t, &Data{AdminAllowLocalhost: boolPtr(false)})
		if !strings.Contains(content, "adminAllowLocalhost: false") {
			t.Errorf("saved config missing \"adminAllowLocalhost: false\":\n%s", content)
		}
	})

	t.Run("explicit true is written to file", func(t *testing.T) {
		content := save(t, &Data{AdminAllowLocalhost: boolPtr(true)})
		if !strings.Contains(content, "adminAllowLocalhost: true") {
			t.Errorf("saved config missing \"adminAllowLocalhost: true\":\n%s", content)
		}
	})
}

// TestAdminAllowLocalhost_ValidationAcceptsNil proves a configuration
// without the adminAllowLocalhost key passes struct validation. This
// guards against re-adding a validate tag that rejects nil pointers:
// validator v10 runs non-omitempty tags on nil *bool fields and fails
// them (proven on v10.30.5), so the field must stay tag-free.
//
// NOTE: does not mutate globals, but shares the inDocker seam file's helpers
// and belongs to the same behavior cluster.
func TestAdminAllowLocalhost_ValidationAcceptsNil(t *testing.T) {
	newValidData := func(adminAllowLocalhost *bool) *Data {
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
			Docker:              map[string]*DockerTargetProviderConfig{},
			Lists:               map[string]*ListTargetProviderConfig{},
			Incus:               map[string]*IncusTargetProviderConfig{},
			Proxmox:             map[string]*ProxmoxTargetProviderConfig{},
			Log:                 LogConfig{Level: "info"},
			HTTP:                HTTPConfig{Hostname: strPtr("127.0.0.1"), Port: 8080},
			AdminAllowLocalhost: adminAllowLocalhost,
		}
	}

	for name, value := range map[string]*bool{
		"unset (nil)":    nil,
		"explicit false": boolPtr(false),
		"explicit true":  boolPtr(true),
	} {
		t.Run(name, func(t *testing.T) {
			if err := testValidate.Struct(newValidData(value)); err != nil {
				t.Errorf("validate.Struct() with AdminAllowLocalhost %s error: %v", name, err)
			}
		})
	}
}
