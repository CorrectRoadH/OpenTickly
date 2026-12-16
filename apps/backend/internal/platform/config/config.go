package config

type SentryConfig struct {
	DSN         string
	Environment string
	Release     string
}

// StartupConfig keeps the composition root explicit while the platform layer is
// still lightweight, so later slices can swap adapters without adding globals.
type StartupConfig struct {
	TOTPEncryptionKey string
	Sentry            SentryConfig
	ServiceName       string
	Server            ServerConfig
	Database          DatabaseConfig
	Redis             RedisConfig
	FileStore         FileStoreConfig
	Jobs              JobsConfig
	Governance        GovernanceConfig
	Telemetry         TelemetryConfig
	BrowserSentry     BrowserSentryConfig
	Webhook           WebhookConfig
	OIDC              OIDCConfig
}

// BrowserSentryConfig contains only explicitly public browser settings.
type BrowserSentryConfig struct {
	DSN         string
	Environment string
}

type ServerConfig struct {
	ListenAddress string
}

type DatabaseConfig struct {
	PrimaryDSN string
}

type RedisConfig struct {
	Address string
}

type FileStoreConfig struct {
	Namespace string
}

type JobsConfig struct {
	QueueName string
}

type GovernanceConfig struct {
	AuditLogRetentionDays int
}

// TelemetryConfig controls the anonymous version-check pinger.
// Enabled by default; set OPENTOGGL_TELEMETRY=off to opt out. The endpoint
// (https://update.opentoggl.com/) is hardcoded — forkers change it in code.
type TelemetryConfig struct {
	Enabled bool
}

// WebhookConfig controls outbound HTTP fetched from user-supplied URLs.
// AllowPrivateTargets=false is the safe default: loopback, RFC1918, link-local
// (including 169.254.169.254), and CGNAT ranges are refused to prevent SSRF
// against the host, the local network, and cloud metadata endpoints. Operators
// on a trusted LAN that genuinely needs to reach intranet webhook receivers can
// set OPENTOGGL_WEBHOOK_ALLOW_PRIVATE_TARGETS=true to opt back in.
type WebhookConfig struct {
	AllowPrivateTargets bool
}

// OIDCConfig controls the outbound requests to the instance OpenID Connect
// provider and the encryption of its client secret. AllowPrivateTargets=false
// is the safe default (see WebhookConfig); a provider on a private network
// needs OPENTOGGL_OIDC_ALLOW_PRIVATE_TARGETS=true. EncryptionKey is the
// OPENTOGGL_OIDC_ENCRYPTION_KEY that seals the client secret at rest.
type OIDCConfig struct {
	AutoLinkIssuer, AutoLinkClientID string
	AllowPrivateTargets              bool
	EncryptionKey                    string
}
