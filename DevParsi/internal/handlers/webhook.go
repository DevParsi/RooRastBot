package handlers

import (
	"context"
	"io"
	"log"
	"net/http"

	"github.com/argneshin/roorastbot/internal/database"
	"github.com/argneshin/roorastbot/internal/payment"
)

func (b *Bot) WebhookHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte("ok"))
	})
	mux.HandleFunc("/noapay/webhook", b.handleNoaPayWebhook)
	return mux
}

func (b *Bot) handleNoaPayWebhook(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, 1<<20))
	if err != nil {
		http.Error(writer, "bad request", http.StatusBadRequest)
		return
	}
	if err := b.pay.Verify(body, request.Header.Get("X-Starbot-Signature-V2"), request.Header.Get("X-Starbot-Timestamp")); err != nil {
		log.Printf("noapay webhook signature: %v", err)
		http.Error(writer, "unauthorized", http.StatusUnauthorized)
		return
	}
	event, err := b.pay.ParseEvent(body)
	if err != nil {
		http.Error(writer, "bad request", http.StatusBadRequest)
		return
	}

	deliveryID := request.Header.Get("X-Starbot-Delivery")
	if deliveryID == "" {
		deliveryID = event.DeliveryID
	}
	ctx := request.Context()

	if deliveryID != "" {
		seen, err := b.store.DeliveryExists(ctx, deliveryID)
		if err != nil {
			log.Printf("check delivery: %v", err)
			http.Error(writer, "internal error", http.StatusInternalServerError)
			return
		}
		if seen {
			writer.WriteHeader(http.StatusOK)
			_, _ = writer.Write([]byte("ok"))
			return
		}
	}

	if payment.IsPaidEvent(event.Name) {
		b.completePayment(ctx, event)
	}

	if deliveryID != "" {
		if err := b.store.AddDelivery(ctx, deliveryID); err != nil {
			log.Printf("store delivery: %v", err)
		}
	}

	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write([]byte("ok"))
}

func (b *Bot) completePayment(ctx context.Context, event *payment.Event) {
	var record *database.Payment
	var err error
	if event.Token != "" {
		record, err = b.store.PaymentByToken(ctx, event.Token)
	}
	if record == nil && event.PaymentID != 0 {
		record, err = b.store.Payment(ctx, event.PaymentID)
	}
	if err != nil || record == nil {
		log.Printf("payment not found: token=%q id=%d", event.Token, event.PaymentID)
		return
	}
	changed, err := b.store.MarkPaid(ctx, record.ID)
	if err != nil {
		log.Printf("mark payment paid: %v", err)
		return
	}
	if !changed {
		return
	}
	b.grantPayment(ctx, record)
}

func (b *Bot) grantPayment(ctx context.Context, record *database.Payment) {
	switch record.Type {
	case database.PaymentTypeLink:
		link, err := b.store.ReplacePremiumLink(ctx, record.UserID, randomCode(7))
		if err != nil {
			log.Printf("activate premium link: %v", err)
			return
		}
		url := b.linkURL(link.LinkCode)
		if err := b.store.SetAnonymousLink(ctx, record.UserID, url); err != nil {
			log.Printf("set anonymous link: %v", err)
		}
		b.send(ctx, record.UserID, "✅ پرداخت شما تایید شد.\n\n🔗 لینک اختصاصی شما:\n"+url+"\n\nاز این لینک برای دریافت پیام ناشناس استفاده کنید.")
	case database.PaymentTypeAd:
		b.states.Set(record.UserID, State{Kind: StateAdContent, RefID: record.ID})
		b.send(ctx, record.UserID, "✅ پرداخت شما تایید شد.\n\n📢 متن تبلیغ خود را همراه با عکس یا ویدیو ارسال کنید.")
	}
}
