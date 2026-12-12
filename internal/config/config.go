// SPDX-FileCopyrightText: 2026 Paulo Almeida <almeidapaulopt@gmail.com>
// SPDX-License-Identifier: MIT

package config

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/creasty/defaults"
	"github.com/rs/zerolog"

	"github.com/almeidapaulopt/tsdproxy/internal/core/secretstring"
)

const defaultControlURL = "https://controlplane.tailscale.com"

// Dashboard bind hostname defaults (http.hostname).
const (
	// defaultHTTPHostname is the conservative bind hostname used when
	// the http.hostname key is absent: localhost only, per
	// GHSA-j8rq-87gr-gm9q.
	defaultHTTPHostname = "127.0.0.1"

	// dockerHTTPHostname replaces defaultHTTPHostname inside Docker,
	// where loopback is unreachable via port mapping.
	dockerHTTPHostname = "0.0.0.0"
)

// ValidateKeyFilePath resolves symlinks and verifies the path points to a
// regular file, preventing reads through symlinks, FIFOs, or device files.
func ValidateKeyFilePath(path string) (string, error) {
	cleaned := filepath.Clean(path)

	absPath, err := filepath.Abs(cleaned)
	if err != nil {
		return "", fmt.Errorf("error resolving absolute path: %w", err)
	}

	resolved, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		return "", fmt.Errorf("error resolving symlinks: %w", err)
	}

	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("error checking file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("path %q is not a regular file", resolved)
	}

	return resolved, nil
}

type (
	// Data stores complete configuration.
	//
	Data struct {
		Lists                map[string]*ListTargetProviderConfig    `validate:"dive,required" yaml:"lists"`
		TLSProviders         map[string]*TLSProviderConfig           `yaml:"tlsProviders"`
		Docker               map[string]*DockerTargetProviderConfig  `validate:"dive,required" yaml:"docker"`
		Incus                map[string]*IncusTargetProviderConfig   `validate:"dive,required" yaml:"incus"`
		Proxmox              map[string]*ProxmoxTargetProviderConfig `validate:"dive,required" yaml:"proxmox"`
		DNSProviders         map[string]*DNSProviderConfig           `yaml:"dnsProviders"`
		Icons                IconsConfig                             `yaml:"icons"`
		Tailscale            TailscaleProxyProviderConfig            `yaml:"tailscale"`
		DefaultProxyProvider string                                  `validate:"required" default:"default" yaml:"defaultProxyProvider"`
		APIKey               secretstring.SecretString               `yaml:"apiKey,omitempty"`
		DefaultTLSProvider   string                                  `yaml:"defaultTLSProvider"`
		DefaultDNSProvider   string                                  `yaml:"defaultDNSProvider"`
		APIKeyFile           string                                  `yaml:"apiKeyFile,omitempty"`
		Log                  LogConfig                               `yaml:"log"`
		HTTP                 HTTPConfig                              `yaml:"http"`
		Telemetry            TelemetryConfig                         `yaml:"telemetry"`
		Admins               []string                                `yaml:"admins,omitempty"`
		// AdminAllowLocalhost is a *bool so an explicit false is
		// distinguishable from unset. It has no validate tag: the
		// validator rejects nil pointers for any non-omitempty tag, and
		// type safety is enforced by YAML decoding at the config edge.
		AdminAllowLocalhost  *bool           `yaml:"adminAllowLocalhost,omitempty"`
		Webhooks             []WebhookConfig `yaml:"webhooks"`
		ShutdownDrainSeconds int             `validate:"numeric,min=0,max=300" default:"0" yaml:"shutdownDrainSeconds"`
		ProxyAccessLog       bool            `validate:"boolean" default:"true" yaml:"proxyAccessLog"`
		CleanupDNS           bool            `default:"true" yaml:"cleanupDNS"`
		CleanupTLS           bool            `default:"true" yaml:"cleanupTLS"`
	}

	WebhookConfig struct {
		Headers             map[string]string `yaml:"headers,omitempty"`
		URL                 string            `yaml:"url"`
		Type                string            `yaml:"type"`
		Template            string            `yaml:"template,omitempty"`
		TemplateContentType string            `yaml:"templateContentType,omitempty"`
		Events              []string          `yaml:"events,omitempty"`
	}

	// LogConfig stores logging configuration.
	LogConfig struct {
		Level string `validate:"required,oneof=debug info warn error fatal panic trace" default:"info" yaml:"level"`
		JSON  bool   `validate:"boolean" default:"false" yaml:"json"`
	}

	// TelemetryConfig stores OpenTelemetry configuration.
	TelemetryConfig struct {
		Endpoint string `default:"localhost:4317" yaml:"endpoint"`
		Enabled  bool   `default:"false" yaml:"enabled"`
		Insecure bool   `default:"false" yaml:"insecure"`
	}

	// HTTPConfig stores HTTP configuration.
	HTTPConfig struct {
		// Hostname is a *string so an explicit value (e.g. 127.0.0.1 to
		// keep the dashboard on the container's loopback) is
		// distinguishable from an absent key. It has no default tag:
		// creasty/defaults cannot express "absent" on a value type,
		// which is what let applyDockerDefaults clobber an explicit
		// loopback value (issue #573). No non-omitempty validate tag:
		// validator v10 rejects nil pointers for those (see
		// AdminAllowLocalhost).
		Hostname *string `validate:"omitempty,ip|hostname" yaml:"hostname,omitempty"`
		Port     uint16  `validate:"numeric,min=1,max=65535,required" default:"8080" yaml:"port"`
	}

	// IconsConfig stores icon configuration.
	IconsConfig struct {
		Dir        string `yaml:"dir,omitempty"`
		DefaultSet string `yaml:"defaultSet" default:"sh"`
		Download   bool   `yaml:"download" default:"true"`
	}

	// DockerTargetProviderConfig struct stores Docker target provider configuration.
	DockerTargetProviderConfig struct {
		SSHPrivateKeyFile        string `validate:"omitempty,file" yaml:"sshPrivateKeyFile,omitempty"`
		TargetHostname           string `validate:"ip|hostname" default:"172.31.0.1" yaml:"targetHostname"`
		DefaultProxyProvider     string `validate:"omitempty" yaml:"defaultProxyProvider,omitempty"`
		SSHAgentSocket           string `validate:"omitempty" yaml:"sshAgentSocket,omitempty"`
		SSHKnownHostsFile        string `validate:"omitempty,file" yaml:"sshKnownHostsFile,omitempty"`
		SSHPrivateKeyPassphrase  string `yaml:"sshPrivateKeyPassphrase,omitempty"`
		Host                     string `validate:"required,uri" default:"unix:///var/run/docker.sock" yaml:"host"`
		HealthCheckCooldown      int    `validate:"numeric,min=0,max=86400" default:"0" yaml:"healthCheckCooldown"`
		HealthCheckInterval      int    `validate:"numeric,min=1,max=86400" default:"30" yaml:"healthCheckInterval"`
		HealthCheckFailures      int    `validate:"numeric,min=1,max=100" default:"3" yaml:"healthCheckFailures"`
		RateLimitRPS             int    `validate:"numeric,min=1" default:"100" yaml:"rateLimitRps"`
		RateLimitBurst           int    `validate:"numeric,min=1" default:"200" yaml:"rateLimitBurst"`
		HealthCheckEnabled       bool   `validate:"boolean" default:"true" yaml:"healthCheckEnabled"`
		AutoRestart              bool   `validate:"boolean" default:"true" yaml:"autoRestart"`
		SSHInsecureSkipHostCheck bool   `validate:"boolean" default:"false" yaml:"sshInsecureSkipHostCheck"`
		TryDockerInternalNetwork bool   `validate:"boolean" default:"false" yaml:"tryDockerInternalNetwork"`
		RateLimitEnabled         bool   `validate:"boolean" default:"true" yaml:"rateLimitEnabled"`
		AllowContainerFunnel     bool   `validate:"boolean" default:"false" yaml:"allowContainerFunnel"`
		AllowTLSValidateDisable  bool   `validate:"boolean" default:"false" yaml:"allowTlsValidateDisable"`
	}

	// IncusTargetProviderConfig struct stores Incus target provider configuration.
	// Connection is either local (Socket) or remote HTTPS (URL); when both are
	// empty the Incus SDK auto-detects the local unix socket. Socket and URL
	// are mutually exclusive.
	IncusTargetProviderConfig struct {
		Socket                  string `validate:"omitempty" yaml:"socket,omitempty"`
		URL                     string `validate:"omitempty,uri" yaml:"url,omitempty"`
		TLSClientCertFile       string `validate:"omitempty,file" yaml:"tlsClientCertFile,omitempty"`
		TLSClientKeyFile        string `validate:"omitempty,file" yaml:"tlsClientKeyFile,omitempty"`
		TLSServerCertFile       string `validate:"omitempty,file" yaml:"tlsServerCertFile,omitempty"`
		Project                 string `validate:"omitempty" default:"default" yaml:"project"`
		TargetHostname          string `validate:"omitempty,ip|hostname" yaml:"targetHostname,omitempty"`
		DefaultProxyProvider    string `validate:"omitempty" yaml:"defaultProxyProvider,omitempty"`
		HealthCheckCooldown     int    `validate:"numeric,min=0,max=86400" default:"0" yaml:"healthCheckCooldown"`
		HealthCheckInterval     int    `validate:"numeric,min=1,max=86400" default:"30" yaml:"healthCheckInterval"`
		HealthCheckFailures     int    `validate:"numeric,min=1,max=100" default:"3" yaml:"healthCheckFailures"`
		RateLimitRPS            int    `validate:"numeric,min=1" default:"100" yaml:"rateLimitRps"`
		RateLimitBurst          int    `validate:"numeric,min=1" default:"200" yaml:"rateLimitBurst"`
		TLSIdenticalCertificate bool   `validate:"boolean" default:"false" yaml:"tlsIdenticalCertificate"`
		TLSInsecureSkipVerify   bool   `validate:"boolean" default:"false" yaml:"tlsInsecureSkipVerify"`
		HealthCheckEnabled      bool   `validate:"boolean" default:"true" yaml:"healthCheckEnabled"`
		AutoRestart             bool   `validate:"boolean" default:"true" yaml:"autoRestart"`
		RateLimitEnabled        bool   `validate:"boolean" default:"true" yaml:"rateLimitEnabled"`
		AllowInstanceFunnel     bool   `validate:"boolean" default:"false" yaml:"allowInstanceFunnel"`
		AllowTLSValidateDisable bool   `validate:"boolean" default:"false" yaml:"allowTlsValidateDisable"`
	}

	// ProxmoxTargetProviderConfig struct stores Proxmox target provider
	// configuration. Connection is always remote HTTPS (URL) authenticated
	// with an API token in the format "<user>@<realm>!<tokenid>=<secret>".
	ProxmoxTargetProviderConfig struct {
		URL                     string                    `validate:"required,uri" yaml:"url"`
		APIToken                secretstring.SecretString `yaml:"apiToken,omitempty"`
		APITokenFile            string                    `validate:"omitempty,file" yaml:"apiTokenFile,omitempty"`
		TLSCACertFile           string                    `validate:"omitempty,file" yaml:"tlsCaCertFile,omitempty"`
		Node                    string                    `validate:"omitempty,hostname" yaml:"node,omitempty"`
		TargetHostname          string                    `validate:"omitempty,ip|hostname" yaml:"targetHostname,omitempty"`
		DefaultProxyProvider    string                    `validate:"omitempty" yaml:"defaultProxyProvider,omitempty"`
		PollIntervalSeconds     int                       `validate:"numeric,min=1,max=3600" default:"10" yaml:"pollIntervalSeconds"`
		HealthCheckCooldown     int                       `validate:"numeric,min=0,max=86400" default:"0" yaml:"healthCheckCooldown"`
		HealthCheckInterval     int                       `validate:"numeric,min=1,max=86400" default:"30" yaml:"healthCheckInterval"`
		HealthCheckFailures     int                       `validate:"numeric,min=1,max=100" default:"3" yaml:"healthCheckFailures"`
		RateLimitRPS            int                       `validate:"numeric,min=1" default:"100" yaml:"rateLimitRps"`
		RateLimitBurst          int                       `validate:"numeric,min=1" default:"200" yaml:"rateLimitBurst"`
		TLSInsecureSkipVerify   bool                      `validate:"boolean" default:"false" yaml:"tlsInsecureSkipVerify"`
		HealthCheckEnabled      bool                      `validate:"boolean" default:"true" yaml:"healthCheckEnabled"`
		AutoRestart             bool                      `validate:"boolean" default:"true" yaml:"autoRestart"`
		RateLimitEnabled        bool                      `validate:"boolean" default:"true" yaml:"rateLimitEnabled"`
		AllowGuestFunnel        bool                      `validate:"boolean" default:"false" yaml:"allowGuestFunnel"`
		AllowTLSValidateDisable bool                      `validate:"boolean" default:"false" yaml:"allowTlsValidateDisable"`
	}

	// TailscaleProxyProviderConfig struct stores Tailscale ProxyProvider configuration
	TailscaleProxyProviderConfig struct {
		Providers map[string]*TailscaleServerConfig `validate:"dive,required" yaml:"providers"`
		DataDir   string                            `validate:"dir" default:"/data/" yaml:"dataDir"`
	}

	// AuthRetryConfig stores the authentication retry policy configuration.
	AuthRetryConfig struct {
		InitialBackoff string `default:"2s" yaml:"initialBackoff"`
		MaxBackoff     string `default:"30s" yaml:"maxBackoff"`
		MaxAttempts    int    `default:"3" validate:"min=1,max=10" yaml:"maxAttempts"`
		Enabled        bool   `default:"true" yaml:"enabled"`
	}

	// TailscaleServerConfig struct stores Tailscale Server configuration
	TailscaleServerConfig struct {
		Hostname            string                    `default:"" validate:"omitempty" yaml:"hostname,omitempty"`
		ClientID            string                    `default:"" validate:"omitempty" yaml:"clientId,omitempty"`
		ReconcileInterval   string                    `default:"0" yaml:"reconcileInterval"`
		ClientSecret        secretstring.SecretString `default:"" validate:"omitempty" yaml:"clientSecret,omitempty"`
		ClientSecretFile    string                    `default:"" validate:"omitempty" yaml:"clientSecretFile,omitempty"`
		Tags                string                    `default:"" validate:"omitempty" yaml:"tags,omitempty"`
		AuthKeyFile         string                    `default:"" validate:"omitempty" yaml:"authKeyFile,omitempty"`
		ControlURL          string                    `default:"https://controlplane.tailscale.com" validate:"uri" yaml:"controlUrl"`
		AuthKey             secretstring.SecretString `default:"" validate:"omitempty" yaml:"authKey,omitempty"`
		AuthRetry           AuthRetryConfig           `yaml:"authRetry"`
		MaxCertConcurrency  int64                     `default:"2" validate:"min=1,max=100" yaml:"maxCertConcurrency"`
		PreventDuplicates   bool                      `default:"false" yaml:"preventDuplicates"`
		Shared              bool                      `default:"false" yaml:"shared"`
		Services            bool                      `default:"false" yaml:"services"`
		AutoApproveDevices  bool                      `default:"false" yaml:"autoApproveDevices"`
		AutoRemoveConflicts bool                      `default:"false" yaml:"autoRemoveConflicts"`
		AutoProvisionACL    bool                      `default:"false" yaml:"autoProvisionAcl"`
	}

	// ListTargetProviderConfig struct stores a proxy list target provider configuration.
	ListTargetProviderConfig struct {
		Filename              string `validate:"required,file" yaml:"filename"`
		DefaultProxyProvider  string `validate:"omitempty" yaml:"defaultProxyProvider,omitempty"`
		HealthCheckInterval   int    `validate:"numeric,min=1,max=86400" default:"30" yaml:"healthCheckInterval"`
		HealthCheckFailures   int    `validate:"numeric,min=1,max=100" default:"3" yaml:"healthCheckFailures"`
		HealthCheckCooldown   int    `validate:"numeric,min=0,max=86400" default:"0" yaml:"healthCheckCooldown"`
		RateLimitRPS          int    `validate:"numeric,min=1" default:"100" yaml:"rateLimitRps"`
		RateLimitBurst        int    `validate:"numeric,min=1" default:"200" yaml:"rateLimitBurst"`
		DefaultProxyAccessLog bool   `default:"true" validate:"boolean" yaml:"defaultProxyAccessLog"`
		AutoRestart           bool   `validate:"boolean" default:"true" yaml:"autoRestart"`
		HealthCheckEnabled    bool   `validate:"boolean" default:"true" yaml:"healthCheckEnabled"`
		RateLimitEnabled      bool   `validate:"boolean" default:"true" yaml:"rateLimitEnabled"`
	}

	DNSProviderConfig struct {
		Provider     string                    `validate:"required,oneof=cloudflare magicdns" yaml:"provider"`
		APIToken     secretstring.SecretString `yaml:"apiToken,omitempty"`
		APITokenFile string                    `yaml:"apiTokenFile,omitempty"`
	}

	TLSProviderConfig struct {
		Provider    string `validate:"required,oneof=tailscale acme" yaml:"provider"`
		Email       string `yaml:"email,omitempty"`
		CA          string `default:"https://acme-v02.api.letsencrypt.org/directory" yaml:"ca,omitempty"`
		CertStorage string `yaml:"certStorage,omitempty"`
	}
)

// InitializeConfig loads, validates and returns configuration.
// Returns (*Data, error) on success so callers can inject the
// config into their constructors. The logger is used for config
// loading diagnostics (the configured logger doesn't exist yet).
func InitializeConfig(log zerolog.Logger) (*Data, error) {
	cfg := &Data{}
	cfg.Tailscale.Providers = make(map[string]*TailscaleServerConfig)
	cfg.Docker = make(map[string]*DockerTargetProviderConfig)
	cfg.Lists = make(map[string]*ListTargetProviderConfig)
	cfg.Incus = make(map[string]*IncusTargetProviderConfig)
	cfg.Proxmox = make(map[string]*ProxmoxTargetProviderConfig)
	cfg.DNSProviders = make(map[string]*DNSProviderConfig)
	cfg.TLSProviders = make(map[string]*TLSProviderConfig)

	file := flag.String("config", "/config/tsdproxy.yaml", "loag configuration from file")
	flag.Parse()

	fileConfig := NewConfigFile(log, *file, cfg)

	log.Info().Str("file", *file).Msg("loading configuration")

	if err := cfg.loadConfigFile(fileConfig, *file, log); err != nil {
		return nil, err
	}

	// Load default values.
	// Make sure to set default values after loading from file
	// unless defaults of map type are not loaded.
	if err := defaults.Set(cfg); err != nil {
		log.Error().Err(err).Msg("error loading defaults")
	}

	cfg.applyDockerDefaults(log)

	if err := cfg.loadSecretsFromFiles(); err != nil {
		return nil, err
	}

	// Load auth key from env var (TSDPROXY_AUTHKEY) for all providers.
	cfg.loadTailscaleAuthKeyEnvOverrides()

	// Load env var overrides before validation so that TSDPROXY_TAILSCALE_*_CLIENTID
	// and TSDPROXY_TAILSCALE_*_CLIENTSECRET are available to the validator (e.g.
	// services mode requires clientId for the VIP Services API).
	cfg.LoadTailscaleEnvOverrides()

	if err := cfg.validate(log); err != nil {
		return nil, err
	}

	return cfg, nil
}

// inDocker is a test seam over isRunningInDocker so tests can simulate
// a container environment without touching the filesystem.
var inDocker = isRunningInDocker

// AdminAllowLocalhostEnabled reports whether trusted private-network
// sources may bypass the admin allowlist. Unset means disabled outside
// Docker; applyDockerDefaults enables it inside Docker when unset.
func (c *Data) AdminAllowLocalhostEnabled() bool {
	return c.AdminAllowLocalhost != nil && *c.AdminAllowLocalhost
}

// HTTPHostnameOrDefault returns the dashboard bind hostname. An absent or
// empty http.hostname means the conservative default 127.0.0.1; inside
// Docker applyDockerDefaults replaces an absent key with 0.0.0.0. An
// explicit value is always returned as-is (issue #573).
func (c *Data) HTTPHostnameOrDefault() string {
	if c.HTTP.Hostname == nil || *c.HTTP.Hostname == "" {
		return defaultHTTPHostname
	}
	return *c.HTTP.Hostname
}

// applyDockerDefaults adjusts configuration defaults when running inside a
// Docker container.
//
// Outside Docker the defaults remain conservative (127.0.0.1 hostname,
// adminAllowLocalhost disabled) per GHSA-j8rq-87gr-gm9q. Inside Docker these
// values are impractical: 127.0.0.1 is unreachable via port mapping and
// port-mapped dashboard requests arrive from the Docker bridge gateway
// (private IP) without a Tailscale identity.
//
// http.hostname and adminAllowLocalhost are overridden only when the key
// is absent from the configuration; an explicit value is always respected.
func (c *Data) applyDockerDefaults(log zerolog.Logger) {
	if !inDocker() {
		return
	}
	if c.HTTP.Hostname == nil {
		hostname := dockerHTTPHostname
		c.HTTP.Hostname = &hostname
		log.Info().Msg("running in Docker: defaulting http.hostname to 0.0.0.0")
	}
	if c.AdminAllowLocalhost == nil {
		enabled := true
		c.AdminAllowLocalhost = &enabled
		log.Info().Msg("running in Docker: enabling adminAllowLocalhost (not set in config)")
	}
}

// isRunningInDocker returns true if the process is running inside a Docker container.
func isRunningInDocker() bool {
	_, err := os.Stat("/.dockerenv")
	return err == nil
}

func (c *Data) loadConfigFile(fileConfig *File, path string, log zerolog.Logger) error {
	if err := fileConfig.Load(); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		log.Info().Str("file", path).Msg("generating default configuration")

		if err := defaults.Set(c); err != nil {
			log.Error().Err(err).Msg("error loading defaults")
		}

		c.applyDockerDefaults(log)

		if err := c.generateDefaultProviders(); err != nil {
			return err
		}
		if err := fileConfig.Save(); err != nil {
			return err
		}
	}

	return nil
}

func (c *Data) loadSecretsFromFiles() error {
	if err := c.loadTailscaleAuthKeys(); err != nil {
		return err
	}

	if err := c.loadAPIKey(); err != nil {
		return err
	}

	if err := c.loadTailscaleClientSecrets(); err != nil {
		return err
	}

	if err := c.loadDNSProviderTokens(); err != nil {
		return err
	}

	if err := c.loadProxmoxTokens(); err != nil {
		return err
	}

	return nil
}

func (c *Data) loadProxmoxTokens() error {
	for name, p := range c.Proxmox {
		if p == nil || p.APITokenFile == "" {
			continue
		}
		token, err := c.getAuthKeyFromFile(p.APITokenFile)
		if err != nil {
			return fmt.Errorf("error reading Proxmox provider %q API token file: %w", name, err)
		}
		if token == "" {
			return fmt.Errorf("proxmox provider %q API token file %s is empty", name, p.APITokenFile)
		}
		p.APIToken = secretstring.SecretString(token)
	}

	return nil
}

func (c *Data) loadTailscaleAuthKeys() error {
	for _, d := range c.Tailscale.Providers {
		if d == nil || (d.ClientSecret != "" && d.ClientID != "") {
			continue
		}

		if d.AuthKeyFile != "" {
			authkey, err := c.getAuthKeyFromFile(d.AuthKeyFile)
			if err != nil {
				return err
			}
			d.AuthKey = secretstring.SecretString(authkey)
		}
	}

	return nil
}

func (c *Data) loadAPIKey() error {
	if c.APIKeyFile == "" {
		return nil
	}

	key, err := c.getAuthKeyFromFile(c.APIKeyFile)
	if err != nil {
		return fmt.Errorf("error reading API key file: %w", err)
	}

	if key == "" {
		return fmt.Errorf("API key file %q is empty", c.APIKeyFile)
	}

	c.APIKey = secretstring.SecretString(key)

	return nil
}

func (c *Data) loadDNSProviderTokens() error {
	for name, d := range c.DNSProviders {
		if d == nil || d.APITokenFile == "" {
			continue
		}
		token, err := c.getAuthKeyFromFile(d.APITokenFile)
		if err != nil {
			return fmt.Errorf("error reading DNS provider %q API token file: %w", name, err)
		}
		d.APIToken = secretstring.SecretString(token)
	}

	return nil
}

func (c *Data) loadTailscaleClientSecrets() error {
	for name, d := range c.Tailscale.Providers {
		if d == nil || d.ClientSecretFile == "" {
			continue
		}
		secret, err := c.getAuthKeyFromFile(d.ClientSecretFile)
		if err != nil {
			return fmt.Errorf("error reading tailscale provider %q client secret file: %w", name, err)
		}
		if secret == "" {
			return fmt.Errorf("tailscale provider %q client secret file %s is empty", name, d.ClientSecretFile)
		}
		d.ClientSecret = secretstring.SecretString(secret)
	}

	return nil
}

// loadTailscaleEnvOverrides checks for TSDPROXY_TAILSCALE_<NAME>_CLIENTID and
// TSDPROXY_TAILSCALE_<NAME>_CLIENTSECRET environment variables and overrides
// the corresponding config fields if they are empty. This allows users to
// supply OAuth credentials without hardcoding them in the YAML config file.
//
// Env var names are derived from the Tailscale provider name:
//
//	provider "default"  → TSDPROXY_TAILSCALE_DEFAULT_CLIENTID
//	provider "my-eu-prod" → TSDPROXY_TAILSCALE_MY-EU-PROD_CLIENTSECRET
func (c *Data) LoadTailscaleEnvOverrides() {
	for name, d := range c.Tailscale.Providers {
		if d == nil {
			continue
		}
		prefix := "TSDPROXY_TAILSCALE_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))

		if val, ok := os.LookupEnv(prefix + "_CLIENTID"); ok && d.ClientID == "" {
			d.ClientID = val
		}
		if val, ok := os.LookupEnv(prefix + "_CLIENTSECRET"); ok && d.ClientSecret == "" {
			d.ClientSecret = secretstring.SecretString(val)
		}
	}
}

func (c *Data) loadTailscaleAuthKeyEnvOverrides() {
	authKey := os.Getenv("TSDPROXY_AUTHKEY")
	if authKey == "" {
		return
	}
	for _, d := range c.Tailscale.Providers {
		if d != nil && d.AuthKey == "" {
			d.AuthKey = secretstring.SecretString(authKey)
		}
	}
}

func (c *Data) getAuthKeyFromFile(authKeyFile string) (string, error) {
	resolved, err := ValidateKeyFilePath(authKeyFile)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(resolved) //nolint:gosec // G703: path is validated by ValidateKeyFilePath
	if err != nil {
		return "", fmt.Errorf("error reading auth key file %s: %w", authKeyFile, err)
	}
	defer clear(data) // zero secret buffer after use
	return strings.TrimSpace(string(data)), nil
}
