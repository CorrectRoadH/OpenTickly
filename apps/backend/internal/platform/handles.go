package platform

import (
	"context"
	"net/http"
	"strings"

	"opentoggl/backend/apps/backend/internal/monitoring"
	platformconfig "opentoggl/backend/apps/backend/internal/platform/config"
	"opentoggl/backend/apps/backend/internal/platform/safehttp"
	"opentoggl/backend/apps/backend/internal/secretbox"

	"github.com/jackc/pgx/v5/pgxpool"
)

// defaultWebMaxConns is the connection-pool floor for web workloads. pgx
// defaults MaxConns to max(4, runtime.NumCPU()), which caps a small (1-2 vCPU)
// self-hosted container at 4 while request handlers hold a connection across
// several sequential queries (session resolve, workspace authorization, work),
// serializing concurrent requests on acquisition. Operators can still pin an
// explicit ceiling via the DSN (?pool_max_conns=N).
const defaultWebMaxConns = 10

// Services is a small compile-time boundary marker for the composition root.
// apps/backend only needs to know it received platform services, not how later
// slices implement the underlying adapters.
type Services interface {
	services()
}

type Handles struct {
	Database  DatabaseHandle
	Redis     RedisHandle
	Cache     *RedisClient
	FileStore FileStoreHandle
	Jobs      *JobRunner
	Webhook   WebhookHandle
	OIDC      OIDCHandle
}

func NewHandles(cfg platformconfig.StartupConfig) *Handles {
	database, err := NewDatabaseHandle(cfg.Database.PrimaryDSN)
	if err != nil {
		panic(err)
	}

	cache, err := NewRedisClient(cfg.Redis.Address)
	if err != nil {
		panic(err)
	}

	return &Handles{
		Database: database,
		Redis: RedisHandle{
			address: cfg.Redis.Address,
		},
		Cache: cache,
		FileStore: FileStoreHandle{
			namespace: cfg.FileStore.Namespace,
		},
		Jobs: &JobRunner{
			queueName: cfg.Jobs.QueueName,
			jobs:      make(map[string]JobDefinition),
		},
		Webhook: WebhookHandle{
			client: safehttp.NewClient(safehttp.Options{
				AllowPrivateTargets: cfg.Webhook.AllowPrivateTargets,
			}),
			allowPrivateTargets: cfg.Webhook.AllowPrivateTargets,
		},
		OIDC: OIDCHandle{
			AutoLinkIssuer: cfg.OIDC.AutoLinkIssuer, AutoLinkClientID: cfg.OIDC.AutoLinkClientID,
			client: safehttp.NewClient(safehttp.Options{
				AllowPrivateTargets: cfg.OIDC.AllowPrivateTargets,
			}),
		},
	}
}

func (*Handles) services() {}

type DatabaseHandle struct {
	primaryDSN string
	pool       *pgxpool.Pool
}

func NewDatabaseHandle(primaryDSN string) (DatabaseHandle, error) {
	poolCfg, err := pgxpool.ParseConfig(primaryDSN)
	if err != nil {
		return DatabaseHandle{}, err
	}

	// Only raise the floor: respect an operator-pinned pool_max_conns and any
	// larger CPU-derived default; bump only the small-container case.
	if !strings.Contains(strings.ToLower(primaryDSN), "pool_max_conns") && poolCfg.MaxConns < defaultWebMaxConns {
		poolCfg.MaxConns = defaultWebMaxConns
	}

	poolCfg.ConnConfig.Tracer = monitoring.QueryTracer{}
	pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
	if err != nil {
		return DatabaseHandle{}, err
	}

	return DatabaseHandle{
		primaryDSN: primaryDSN,
		pool:       pool,
	}, nil
}

func (db DatabaseHandle) PrimaryDSN() string {
	return db.primaryDSN
}

func (db DatabaseHandle) Pool() *pgxpool.Pool {
	return db.pool
}

func (db DatabaseHandle) Close() {
	if db.pool != nil {
		db.pool.Close()
	}
}

type RedisHandle struct {
	address string
}

func (redis RedisHandle) Address() string {
	return redis.address
}

// FileStoreHandle exposes the configured filestore namespace to the
// composition root without fabricating an in-memory content store as the
// default production path.
type FileStoreHandle struct {
	namespace string
}

func (store FileStoreHandle) Namespace() string {
	return store.namespace
}

// WebhookHandle exposes the SSRF-hardened HTTP client used for all outbound
// requests to user-supplied webhook callback URLs. The client's Transport
// refuses loopback, RFC1918, link-local, and cloud-metadata ranges unless the
// operator explicitly opted in via OPENTOGGL_WEBHOOK_ALLOW_PRIVATE_TARGETS.
type WebhookHandle struct {
	client              *http.Client
	allowPrivateTargets bool
}

func (h WebhookHandle) HTTPClient() *http.Client {
	return h.client
}

func (h WebhookHandle) AllowPrivateTargets() bool {
	return h.allowPrivateTargets
}

// OIDCHandle carries what the instance OpenID Connect provider integration
// needs from the platform: the SSRF-hardened HTTP client for discovery, the
// token exchange and JWKS (private targets only with the operator opt-in
// OPENTOGGL_OIDC_ALLOW_PRIVATE_TARGETS), and the cipher for the client secret,
// which is nil when OPENTOGGL_OIDC_ENCRYPTION_KEY is not set.
type OIDCHandle struct {
	AutoLinkIssuer, AutoLinkClientID string
	client                           *http.Client
	SecretBox                        *secretbox.Box
}

func (h OIDCHandle) HTTPClient() *http.Client {
	return h.client
}
