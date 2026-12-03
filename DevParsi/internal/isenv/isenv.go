package isenv

import (
	"os"
	"strconv"
	"strings"
)

type Env struct {
	BotToken         string
	DatabaseURL      string
	AdminIDs         []int64
	WebhookAddr      string
	WebhookPublicURL string
	NoaPayBaseURL    string
}

func Load() Env {
	return Env{
		BotToken:         strings.TrimSpace(os.Getenv("BOT_TOKEN")),
		DatabaseURL:      strings.TrimSpace(os.Getenv("DATABASE_URL")),
		AdminIDs:         parseIDs(os.Getenv("ADMIN_IDS")),
		WebhookAddr:      envOr("WEBHOOK_ADDR", ":8080"),
		WebhookPublicURL: strings.TrimSpace(os.Getenv("WEBHOOK_PUBLIC_URL")),
		NoaPayBaseURL:    envOr("NOAPAY_BASE_URL", "https://api.noapay.ir"),
	}
}

func envOr(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func parseIDs(raw string) []int64 {
	ids := make([]int64, 0)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}
