package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/mymmrac/telego"

	"github.com/argneshin/roorastbot/internal/database"
	"github.com/argneshin/roorastbot/internal/handlers"
	"github.com/argneshin/roorastbot/internal/isenv"
	"github.com/argneshin/roorastbot/internal/payment"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("roorastbot: %v", err)
	}
}

func run() error {
	env := isenv.Load()
	if env.BotToken == "" {
		return errors.New("BOT_TOKEN is required")
	}
	if env.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	store, err := database.New(ctx, env.DatabaseURL)
	if err != nil {
		return err
	}
	defer store.Close()

	if err := store.SeedAdmins(ctx, env.AdminIDs); err != nil {
		return err
	}

	tg, err := telego.NewBot(env.BotToken, telego.WithDefaultDebugLogger())
	if err != nil {
		return err
	}
	me, err := tg.GetMe(ctx)
	if err != nil {
		return err
	}

	pay := payment.New(env.NoaPayBaseURL)
	bot := handlers.New(tg, store, pay, env, me.Username)
	bot.SyncSettings(ctx)

	server := &http.Server{Addr: env.WebhookAddr, Handler: bot.WebhookHandler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("webhook server: %v", err)
		}
	}()

	updates, err := tg.UpdatesViaLongPolling(ctx, &telego.GetUpdatesParams{
		Timeout:        30,
		AllowedUpdates: []string{"message", "callback_query"},
	})
	if err != nil {
		return err
	}

	for update := range updates {
		bot.Handle(ctx, update)
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown webhook server: %v", err)
	}
	return nil
}
