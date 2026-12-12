package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// AccountConfig defines one isolated MTProto userbot inside the shared process.
type AccountConfig struct {
	ID            string        `yaml:"id"`
	Enabled       bool          `yaml:"enabled"`
	APIID         int           `yaml:"api_id"`
	APIHash       string        `yaml:"api_hash"`
	VaultPath     string        `yaml:"vault_path"`
	VaultKey      string        `yaml:"vault_key"`
	SessionName   string        `yaml:"session_name"`
	DC            int           `yaml:"dc"`
	ProxyAddr     string        `yaml:"proxy_addr"`
	ProxySecret   string        `yaml:"proxy_secret"`
	CommandPrefix string        `yaml:"command_prefix"`
	OwnerIDs      []int64       `yaml:"owner_ids"`
	ThrottleBurst int           `yaml:"throttle_burst"`
	ThrottleWin   time.Duration `yaml:"throttle_window"`
}

type AccountsFile struct {
	Accounts []AccountConfig `yaml:"accounts"`
}

type Config struct {
	AppName string
	Env     string
	LogJSON bool

	AccountsPath string
	Accounts     []AccountConfig

	// Default throttling applied per (account_id, user_id)
	ThrottleWindow    time.Duration
	ThrottleBurst     int
	ThrottleCacheSize int

	// Database: memory | postgres | mysql | mongo
	DBDriver    string
	PostgresDSN string
	MySQLDSN    string
	MongoURI    string
	MongoDB     string

	// Cache / distributed throttling: memory | redis
	CacheDriver string
	RedisAddr   string
	RedisPass   string
	RedisDB     int

	// Event broker: noop | kafka
	BrokerDriver  string
	KafkaBrokers  []string
	KafkaTopic    string
	KafkaClientID string

	// Mini App / Ops Control Panel + Prometheus
	HTTPAddr         string
	WebAppBotToken   string
	WebAppPublicURL  string
	WebAppInitMaxAge time.Duration
	EventQueueSize   int
	WorkerCount      int
	ShutdownBudget   time.Duration

	// AI module (isolated OAuth HOME for Codex/AGY + Decisions + Gemini Embeddings)
	AIHomesDir         string
	AIDefaultBackend   string // codex | agy
	CodexBin           string
	CodexModel         string
	CodexEffort        string
	AGYBin             string
	AGYModel           string
	AGYEffort          string
	AIMaxLiveSessions  int
	AITimeout          time.Duration
	AIDecisionProvider string // off | luna | jev | gemini | laya
	OpenAIAPIKey       string
	JevBaseURL         string
	JevAPIKey          string
	JevKillSwitch      string
	LayaBaseURL        string
	LayaModel          string
	LayaAPIKey         string
	GeminiAPIKey       string
	GeminiModel        string
	GeminiEmbedModel   string
	GeminiEmbedDim     int
}

func Load() (Config, error) {
	cfg := Config{
		AppName:            envStr("APP_NAME", "gtg-mtproto-userbot-pool"),
		Env:                envStr("APP_ENV", "dev"),
		LogJSON:            envBool("LOG_JSON", false),
		AccountsPath:       envStr("ACCOUNTS_FILE", "./accounts.yaml"),
		ThrottleWindow:     envDuration("THROTTLE_WINDOW", 1500*time.Millisecond),
		ThrottleBurst:      envInt("THROTTLE_BURST", 4),
		ThrottleCacheSize:  envInt("THROTTLE_CACHE_SIZE", 20000),
		DBDriver:           strings.ToLower(envStr("DB_DRIVER", "memory")),
		PostgresDSN:        strings.TrimSpace(os.Getenv("POSTGRES_DSN")),
		MySQLDSN:           strings.TrimSpace(os.Getenv("MYSQL_DSN")),
		MongoURI:           strings.TrimSpace(os.Getenv("MONGO_URI")),
		MongoDB:            envStr("MONGO_DB", "gtg_userbot"),
		CacheDriver:        strings.ToLower(envStr("CACHE_DRIVER", "memory")),
		RedisAddr:          envStr("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPass:          os.Getenv("REDIS_PASSWORD"),
		RedisDB:            envInt("REDIS_DB", 0),
		BrokerDriver:       strings.ToLower(envStr("BROKER_DRIVER", "noop")),
		KafkaBrokers:       splitCSV(envStr("KAFKA_BROKERS", "127.0.0.1:9092")),
		KafkaTopic:         envStr("KAFKA_TOPIC", "tg.userbot.events"),
		KafkaClientID:      envStr("KAFKA_CLIENT_ID", "gtg-mtproto-template"),
		HTTPAddr:           envStr("HTTP_ADDR", ":8081"),
		WebAppBotToken:     strings.TrimSpace(os.Getenv("WEBAPP_BOT_TOKEN")),
		WebAppPublicURL:    envStr("WEBAPP_PUBLIC_URL", "https://example.com/webapp"),
		WebAppInitMaxAge:   envDuration("WEBAPP_INIT_MAX_AGE", 24*time.Hour),
		EventQueueSize:     envInt("EVENT_QUEUE_SIZE", 4096),
		WorkerCount:        envInt("EVENT_WORKERS", 8),
		ShutdownBudget:     envDuration("SHUTDOWN_BUDGET", 10*time.Second),
		AIHomesDir:         envStr("AI_HOMES_DIR", "./data/ai-homes"),
		AIDefaultBackend:   strings.ToLower(envStr("AI_DEFAULT_BACKEND", "codex")),
		CodexBin:           envStr("CODEX_BIN", "codex"),
		CodexModel:         envStr("CODEX_MODEL", "gpt-6-luna"),
		CodexEffort:        envStr("CODEX_REASONING_EFFORT", "medium"),
		AGYBin:             envStr("AGY_BIN", "agy"),
		AGYModel:           envStr("AGY_MODEL", "gemini-4-hydrogen-medium"),
		AGYEffort:          envStr("AGY_REASONING_EFFORT", "medium"),
		AIMaxLiveSessions:  envInt("AI_MAX_LIVE_SESSIONS", 4),
		AITimeout:          envDuration("AI_TIMEOUT", 180*time.Second),
		AIDecisionProvider: strings.ToLower(envStr("AI_DECISION_PROVIDER", "off")),
		OpenAIAPIKey:       strings.TrimSpace(os.Getenv("OPENAI_API_KEY")),
		JevBaseURL:         envStr("JEV_BASE_URL", "http://127.0.0.1:4319"),
		JevAPIKey:          strings.TrimSpace(os.Getenv("JEV_API_KEY")),
		JevKillSwitch:      strings.TrimSpace(os.Getenv("JEV_KILL_SWITCH")),
		LayaBaseURL:        envStr("LAYA_BASE_URL", "http://127.0.0.1:8000"),
		LayaModel:          envStr("LAYA_MODEL", "multilingual"),
		LayaAPIKey:         strings.TrimSpace(os.Getenv("LAYA_API_KEY")),
		GeminiAPIKey:       strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		GeminiModel:        envStr("GEMINI_DECISION_MODEL", "gemini-2.5-flash"),
		GeminiEmbedModel:   envStr("GEMINI_EMBED_MODEL", "gemini-embedding-001"),
		GeminiEmbedDim:     envInt("GEMINI_EMBED_DIM", 768),
	}

	raw, err := os.ReadFile(cfg.AccountsPath)
	if err != nil {
		return Config{}, fmt.Errorf("config: read %s: %w", cfg.AccountsPath, err)
	}
	var af AccountsFile
	if err := yaml.Unmarshal(raw, &af); err != nil {
		return Config{}, fmt.Errorf("config: parse %s: %w", cfg.AccountsPath, err)
	}

	seen := make(map[string]struct{})
	for _, acc := range af.Accounts {
		if !acc.Enabled {
			continue
		}
		if acc.ID == "" {
			return Config{}, errors.New("config: enabled account missing id")
		}
		if _, dup := seen[acc.ID]; dup {
			return Config{}, fmt.Errorf("config: duplicate account id %q", acc.ID)
		}
		seen[acc.ID] = struct{}{}
		if acc.APIID <= 0 || acc.APIHash == "" || acc.VaultPath == "" {
			return Config{}, fmt.Errorf("config: account %q requires api_id, api_hash, and vault_path", acc.ID)
		}
		if acc.SessionName == "" {
			acc.SessionName = acc.ID
		}
		if acc.DC <= 0 {
			acc.DC = 2
		}
		if acc.CommandPrefix == "" {
			acc.CommandPrefix = "."
		}
		if acc.ThrottleBurst <= 0 {
			acc.ThrottleBurst = cfg.ThrottleBurst
		}
		if acc.ThrottleWin <= 0 {
			acc.ThrottleWin = cfg.ThrottleWindow
		}
		cfg.Accounts = append(cfg.Accounts, acc)
	}
	if len(cfg.Accounts) == 0 {
		return Config{}, errors.New("config: at least one enabled account is required in accounts.yaml")
	}
	return cfg, nil
}

func envStr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return v
}

func envBool(key string, def bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return def
	}
	return v
}

func envDuration(key string, def time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		return def
	}
	return v
}

func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
