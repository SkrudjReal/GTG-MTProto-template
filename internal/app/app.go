package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/i-execute/GTG-MTProto-template/internal/ai"
	"github.com/i-execute/GTG-MTProto-template/internal/broker"
	"github.com/i-execute/GTG-MTProto-template/internal/cache"
	"github.com/i-execute/GTG-MTProto-template/internal/config"
	"github.com/i-execute/GTG-MTProto-template/internal/domain"
	"github.com/i-execute/GTG-MTProto-template/internal/middleware"
	"github.com/i-execute/GTG-MTProto-template/internal/modules"
	"github.com/i-execute/GTG-MTProto-template/internal/observability"
	"github.com/i-execute/GTG-MTProto-template/internal/storage"
	"github.com/i-execute/GTG-MTProto-template/internal/supervisor"
	"github.com/i-execute/GTG-MTProto-template/internal/webapp"
)

func Run(ctx context.Context, cfg config.Config) error {
	log := newLogger(cfg)

	repo, err := storage.Open(ctx, cfg)
	if err != nil {
		return fmt.Errorf("app: open storage: %w", err)
	}
	defer func() {
		sCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownBudget)
		defer cancel()
		_ = repo.Close(sCtx)
	}()

	var cacheStore cache.Store
	if cfg.CacheDriver == "redis" {
		cacheStore, err = cache.NewRedis(ctx, cfg.RedisAddr, cfg.RedisPass, cfg.RedisDB)
		if err != nil {
			return fmt.Errorf("app: open redis: %w", err)
		}
	} else {
		cacheStore = cache.NewMemory(cfg.ThrottleCacheSize)
	}
	defer func() { _ = cacheStore.Close() }()

	var pub broker.Publisher = broker.NoopPublisher{}
	if cfg.BrokerDriver == "kafka" {
		pub, err = broker.NewKafka(cfg.KafkaBrokers, cfg.KafkaTopic, cfg.KafkaClientID)
		if err != nil {
			return fmt.Errorf("app: open kafka: %w", err)
		}
	}
	defer func() { _ = pub.Close() }()

	metrics := observability.NewMetrics("gtg_userbot")
	serializer := middleware.NewPerAccountChatSerializer()

	var mgr *supervisor.Manager
	var router *modules.Router

	handler := middleware.Chain(
		func(uCtx context.Context, env *supervisor.Envelope) error {
			return router.Handle(uCtx, env)
		},
		middleware.Recover(log, metrics),
		middleware.Observe(log, metrics),
		middleware.Throttle(cacheStore, cfg.ThrottleBurst, cfg.ThrottleWindow, metrics),
		serializer.Middleware(),
	)

	mgr = supervisor.NewManager(cfg.EventQueueSize, cfg.WorkerCount, log, metrics, handler)
	mgr.SetSchemaLoader(supervisor.NewSchemaLoader(cfg.SchemaMode, cfg.SchemaCacheDir, log))
	mgr.SetChatSyncHook(func(sCtx context.Context, accountID string, chatID, accessHash int64, kind, title, username string) {
		k := domain.ChatKind(kind)
		if k == "" {
			k = domain.ChatGroup
		}
		_ = repo.UpsertChat(sCtx, domain.Chat{
			AccountID:  accountID,
			ChatID:     chatID,
			AccessHash: accessHash,
			Kind:       k,
			Title:      title,
			Username:   username,
			Status:     domain.ChatStatusActive,
		})
	})
	aiRunner := ai.NewAgentRunner(ai.RunnerConfig{
		HomesBaseDir:    cfg.AIHomesDir,
		CodexBin:        cfg.CodexBin,
		CodexModel:      cfg.CodexModel,
		CodexEffort:     cfg.CodexEffort,
		AGYBin:          cfg.AGYBin,
		AGYModel:        cfg.AGYModel,
		AGYEffort:       cfg.AGYEffort,
		MaxLiveSessions: cfg.AIMaxLiveSessions,
		Timeout:         cfg.AITimeout,
	})
	decider := ai.NewDecisionClient(ai.DecisionConfig{
		Provider:      ai.DecisionProvider(cfg.AIDecisionProvider),
		OpenAIAPIKey:  cfg.OpenAIAPIKey,
		JevBaseURL:    cfg.JevBaseURL,
		JevAPIKey:     cfg.JevAPIKey,
		JevKillSwitch: cfg.JevKillSwitch,
		LayaBaseURL:   cfg.LayaBaseURL,
		LayaModel:     cfg.LayaModel,
		LayaAPIKey:    cfg.LayaAPIKey,
		GeminiAPIKey:  cfg.GeminiAPIKey,
		GeminiModel:   cfg.GeminiModel,
	})
	embeddings := ai.NewGeminiEmbeddings(ai.EmbeddingsConfig{
		APIKey:     cfg.GeminiAPIKey,
		Model:      cfg.GeminiEmbedModel,
		Dimensions: cfg.GeminiEmbedDim,
	})
	router = modules.NewRouter(log, repo, pub, mgr, cfg, aiRunner, decider, embeddings)

	for _, acc := range cfg.Accounts {
		mgr.RegisterAccount(acc)
		log.Info("registered userbot account", "account_id", acc.ID, "dc", acc.DC, "prefix", acc.CommandPrefix)
	}

	httpSrv, err := webapp.NewServer(webapp.Dependencies{
		Addr:       cfg.HTTPAddr,
		BotToken:   cfg.WebAppBotToken,
		InitMaxAge: cfg.WebAppInitMaxAge,
		Repo:       repo,
		Cache:      cacheStore,
		Pool:       mgr,
		Metrics:    metrics,
	})
	if err != nil {
		return err
	}
	httpErrCh := make(chan error, 1)
	go func() {
		log.Info("ops mini app & metrics server listening", "addr", cfg.HTTPAddr)
		if err := httpSrv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			httpErrCh <- err
		}
	}()
	defer func() {
		sCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownBudget)
		defer cancel()
		_ = httpSrv.Shutdown(sCtx)
	}()

	poolErrCh := make(chan error, 1)
	go func() { poolErrCh <- mgr.Run(ctx) }()

	select {
	case <-ctx.Done():
		log.Info("shutdown signal received, draining all userbot workers")
		return <-poolErrCh
	case err := <-httpErrCh:
		return err
	case err := <-poolErrCh:
		return err
	}
}

func newLogger(cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	if cfg.Env == "dev" {
		opts.Level = slog.LevelDebug
	}
	if cfg.LogJSON {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}
