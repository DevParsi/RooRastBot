package handlers

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/mymmrac/telego"

	"github.com/argneshin/roorastbot/internal/database"
	"github.com/argneshin/roorastbot/internal/isenv"
	"github.com/argneshin/roorastbot/internal/menus"
	"github.com/argneshin/roorastbot/internal/payment"
)

const codeAlphabet = "abcdefghijkmnpqrstuvwxyz23456789"

type Bot struct {
	tg       *telego.Bot
	store    *database.Store
	pay      *payment.Client
	states   *States
	env      isenv.Env
	username string
}

func New(tg *telego.Bot, store *database.Store, pay *payment.Client, env isenv.Env, username string) *Bot {
	return &Bot{tg: tg, store: store, pay: pay, states: NewStates(), env: env, username: username}
}

func (b *Bot) SyncSettings(ctx context.Context) {
	apiKey, err := b.store.Setting(ctx, database.KeyNoaPayAPIKey)
	if err != nil {
		log.Printf("load noapay api key: %v", err)
	}
	secret, err := b.store.Setting(ctx, database.KeyNoaPayWebhookSecret)
	if err != nil {
		log.Printf("load noapay webhook secret: %v", err)
	}
	b.pay.Configure(apiKey, secret)
}

func (b *Bot) Handle(ctx context.Context, update telego.Update) {
	if update.CallbackQuery != nil {
		b.handleCallback(ctx, update.CallbackQuery)
		return
	}
	if update.Message != nil {
		b.handleMessage(ctx, update.Message)
	}
}

func (b *Bot) send(ctx context.Context, chatID int64, text string) bool {
	return b.sendMarkup(ctx, chatID, text, nil)
}

func (b *Bot) sendMarkup(ctx context.Context, chatID int64, text string, keyboard *telego.InlineKeyboardMarkup) bool {
	var markup telego.ReplyMarkup
	if keyboard != nil {
		markup = keyboard
	}
	_, err := b.tg.SendMessage(ctx, &telego.SendMessageParams{
		ChatID:      telego.ChatID{ID: chatID},
		Text:        text,
		ParseMode:   telego.ModeHTML,
		ReplyMarkup: markup,
	})
	if err != nil {
		log.Printf("send message to %d: %v", chatID, err)
		return false
	}
	return true
}

func (b *Bot) edit(ctx context.Context, query *telego.CallbackQuery, text string, keyboard *telego.InlineKeyboardMarkup) {
	if query.Message == nil {
		return
	}
	_, err := b.tg.EditMessageText(ctx, &telego.EditMessageTextParams{
		ChatID:      telego.ChatID{ID: query.Message.GetChat().ID},
		MessageID:   query.Message.GetMessageID(),
		Text:        text,
		ParseMode:   telego.ModeHTML,
		ReplyMarkup: keyboard,
	})
	if err != nil {
		log.Printf("edit message: %v", err)
	}
}

func (b *Bot) answer(ctx context.Context, query *telego.CallbackQuery) {
	if err := b.tg.AnswerCallbackQuery(ctx, &telego.AnswerCallbackQueryParams{CallbackQueryID: query.ID}); err != nil {
		log.Printf("answer callback: %v", err)
	}
}

func (b *Bot) alert(ctx context.Context, query *telego.CallbackQuery, text string) {
	if err := b.tg.AnswerCallbackQuery(ctx, &telego.AnswerCallbackQueryParams{CallbackQueryID: query.ID, Text: text, ShowAlert: true}); err != nil {
		log.Printf("alert callback: %v", err)
	}
}

func (b *Bot) setting(ctx context.Context, key string) string {
	value, err := b.store.Setting(ctx, key)
	if err != nil {
		if err != database.ErrNotFound {
			log.Printf("load setting %s: %v", key, err)
		}
		return ""
	}
	return value
}

func (b *Bot) settingInt(ctx context.Context, key string, fallback int64) int64 {
	value := strings.TrimSpace(b.setting(ctx, key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func (b *Bot) linkURL(code string) string {
	return "https://t.me/" + b.username + "?start=" + code
}

func (b *Bot) handleMessage(ctx context.Context, msg *telego.Message) {
	if msg.From == nil || msg.From.IsBot {
		return
	}
	user, err := b.store.EnsureUser(ctx, msg.From.ID, msg.From.FirstName, msg.From.Username)
	if err != nil {
		log.Printf("ensure user: %v", err)
		return
	}
	chatID := msg.Chat.ID
	if user.IsBanned {
		b.send(ctx, chatID, "🚫 شما از ربات مسدود شده‌اید.")
		return
	}
	text := strings.TrimSpace(msg.Text)
	if strings.HasPrefix(text, "/") {
		b.handleCommand(ctx, msg, user, text)
		return
	}
	if !user.PrivacyAccepted {
		b.showRules(ctx, chatID)
		return
	}
	if !b.forceJoin(ctx, chatID, user.ID) {
		return
	}
	if b.handleState(ctx, msg, user) {
		return
	}
	b.showMain(ctx, chatID, user)
}

func (b *Bot) handleCommand(ctx context.Context, msg *telego.Message, user *database.User, text string) {
	parts := strings.Fields(text)
	command := strings.ToLower(strings.TrimPrefix(parts[0], "/"))
	if index := strings.Index(command, "@"); index >= 0 {
		command = command[:index]
	}
	payload := ""
	if len(parts) > 1 {
		payload = parts[1]
	}
	chatID := msg.Chat.ID

	switch command {
	case "start":
		if !user.PrivacyAccepted {
			b.showRules(ctx, chatID)
			return
		}
		if !b.forceJoin(ctx, chatID, user.ID) {
			return
		}
		if payload == "" {
			b.showMain(ctx, chatID, user)
			return
		}
		b.startDeepLink(ctx, chatID, user, payload)
	case "cancel":
		b.states.Delete(user.ID)
		if !user.PrivacyAccepted {
			b.showRules(ctx, chatID)
			return
		}
		if !b.forceJoin(ctx, chatID, user.ID) {
			return
		}
		b.send(ctx, chatID, "✅ عملیات لغو شد.")
		b.showMain(ctx, chatID, user)
	case "admin":
		if !user.PrivacyAccepted {
			b.showRules(ctx, chatID)
			return
		}
		if !b.forceJoin(ctx, chatID, user.ID) {
			return
		}
		if !user.IsAdmin {
			b.send(ctx, chatID, "⛔ شما دسترسی ادمین ندارید.")
			return
		}
		b.showAdmin(ctx, chatID)
	default:
		if !user.PrivacyAccepted {
			b.showRules(ctx, chatID)
			return
		}
		if !b.forceJoin(ctx, chatID, user.ID) {
			return
		}
		b.showMain(ctx, chatID, user)
	}
}

func (b *Bot) showRules(ctx context.Context, chatID int64) {
	text := strings.TrimSpace(b.setting(ctx, database.KeyRulesText))
	if text == "" {
		text = database.DefaultRules
	}
	b.sendMarkup(ctx, chatID, text, menus.RulesKeyboard())
}

func (b *Bot) showMain(ctx context.Context, chatID int64, user *database.User) {
	if ad, err := b.store.ActiveAd(ctx); err == nil && ad != nil {
		b.sendAdContent(ctx, chatID, ad, menus.AdHeader(ad.AdText), nil)
	}
	b.sendMarkup(ctx, chatID, menus.MainText(b.setting(ctx, database.KeyBotDisplayName), user), menus.MainKeyboard())
}

func (b *Bot) startDeepLink(ctx context.Context, chatID int64, user *database.User, code string) {
	link, err := b.store.LinkByCode(ctx, code)
	if err != nil || link.UserID == user.ID {
		b.showMain(ctx, chatID, user)
		return
	}
	owner, err := b.store.User(ctx, link.UserID)
	if err != nil || owner.IsBanned {
		b.send(ctx, chatID, "⚠️ این لینک دیگر معتبر نیست.")
		b.showMain(ctx, chatID, user)
		return
	}
	b.states.Set(user.ID, State{Kind: StateAnon, PeerID: owner.ID})
	name := menus.ConversationName(owner.DisplayName, owner.Username)
	b.sendMarkup(ctx, chatID, "💟 چت ناشناس با "+menus.Escape(name)+"\n\nپیام خود را بنویسید:", menus.CancelKeyboard())
}

func (b *Bot) handleCallback(ctx context.Context, query *telego.CallbackQuery) {
	if query.Message == nil {
		b.answer(ctx, query)
		return
	}
	user, err := b.store.EnsureUser(ctx, query.From.ID, query.From.FirstName, query.From.Username)
	if err != nil {
		log.Printf("ensure user: %v", err)
		return
	}
	chatID := query.Message.GetChat().ID
	if user.IsBanned {
		b.alert(ctx, query, "شما از ربات مسدود شده‌اید.")
		return
	}

	switch query.Data {
	case "rules:accept":
		b.acceptRules(ctx, query, user)
		return
	case "rules:reject":
		b.answer(ctx, query)
		b.edit(ctx, query, "برای استفاده از ربات باید قوانین را بپذیرید.", nil)
		return
	case "join:check":
		if b.forceJoin(ctx, chatID, user.ID) {
			b.answer(ctx, query)
			b.edit(ctx, query, "✅ عضویت شما تایید شد.", nil)
			b.showMain(ctx, chatID, user)
			return
		}
		b.alert(ctx, query, "شما هنوز عضو کانال نیستید.")
		return
	}

	if !user.PrivacyAccepted {
		b.answer(ctx, query)
		b.edit(ctx, query, "برای استفاده از ربات باید قوانین را بپذیرید.", menus.RulesKeyboard())
		return
	}
	if !b.forceJoin(ctx, chatID, user.ID) {
		b.answer(ctx, query)
		return
	}
	if strings.HasPrefix(query.Data, "admin:") {
		if !user.IsAdmin {
			b.alert(ctx, query, "شما دسترسی ادمین ندارید.")
			return
		}
		b.answer(ctx, query)
		b.handleAdminCallback(ctx, query, user)
		return
	}
	b.answer(ctx, query)
	b.handleMainCallback(ctx, query, user)
}

func (b *Bot) acceptRules(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	b.answer(ctx, query)
	if err := b.store.AcceptPrivacy(ctx, user.ID); err != nil {
		log.Printf("accept privacy: %v", err)
		b.edit(ctx, query, "⚠️ ثبت تایید قوانین انجام نشد. دوباره تلاش کنید.", menus.RulesKeyboard())
		return
	}
	user.PrivacyAccepted = true
	b.edit(ctx, query, "✅ قوانین پذیرفته شد.", nil)
	b.showMain(ctx, query.Message.GetChat().ID, user)
}

func (b *Bot) handleMainCallback(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	data := query.Data
	chatID := query.Message.GetChat().ID

	switch {
	case data == "menu:main":
		b.showMain(ctx, chatID, user)
	case data == "cancel":
		b.states.Delete(user.ID)
		b.edit(ctx, query, "✅ عملیات لغو شد.", nil)
		b.showMain(ctx, chatID, user)
	case data == "main:link":
		b.showLink(ctx, query, user)
	case data == "pay:link":
		b.createLinkPayment(ctx, query, user)
	case data == "main:contact":
		b.states.Set(user.ID, State{Kind: StateContact})
		b.edit(ctx, query, "💟 پیام به مخاطب خاص\n\nشناسه عددی یا یوزرنیم مخاطب را ارسال کنید.", menus.CancelKeyboard())
	case data == "main:chats":
		b.showChats(ctx, query, user)
	case data == "main:settings":
		b.showSettings(ctx, query, user)
	case data == "set:name":
		b.states.Set(user.ID, State{Kind: StateDisplayName})
		b.edit(ctx, query, "✍️ نام نمایشی جدید خود را ارسال کنید (حداکثر ۳۲ کاراکتر).", menus.CancelKeyboard())
	case data == "set:links":
		b.showLinks(ctx, query, user)
	case strings.HasPrefix(data, "link:off:"):
		b.deactivateLink(ctx, query, user)
	case data == "main:ads":
		b.showAds(ctx, query, user)
	case data == "ads:pay":
		b.createAdPayment(ctx, query, user)
	case data == "ads:blocked":
		b.alert(ctx, query, "یک تبلیغ فعال وجود دارد، بعداً مراجعه کنید.")
	case strings.HasPrefix(data, "conv:open:"):
		b.openConversation(ctx, query, user)
	case strings.HasPrefix(data, "conv:reply:"):
		b.startConversationReply(ctx, query, user)
	case strings.HasPrefix(data, "reply:msg:"):
		b.startMessageReply(ctx, query, user)
	default:
		b.edit(ctx, query, "این دکمه دیگر معتبر نیست.", menus.BackKeyboard("menu:main"))
	}
}

func (b *Bot) showLink(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	if premium, err := b.store.ActiveLink(ctx, user.ID, true); err == nil && premium != nil {
		text := "🔗 لینک اختصاصی شما:\n\n" + b.linkURL(premium.LinkCode) + "\n\nهر کسی با این لینک می‌تواند بدون اطلاع از هویت شما برایتان پیام بفرستد."
		b.edit(ctx, query, text, menus.BackKeyboard("menu:main"))
		return
	}

	link, err := b.store.ActiveLink(ctx, user.ID, false)
	if err != nil {
		code := randomCode(7)
		link, err = b.store.CreateLink(ctx, user.ID, code, false)
		if err != nil {
			log.Printf("create link: %v", err)
			b.edit(ctx, query, "⚠️ ساخت لینک انجام نشد.", menus.BackKeyboard("menu:main"))
			return
		}
		if err := b.store.SetAnonymousLink(ctx, user.ID, b.linkURL(code)); err != nil {
			log.Printf("set anonymous link: %v", err)
		}
	}

	text := "🔗 لینک ناشناس شما:\n\n" + b.linkURL(link.LinkCode) + "\n\nبرای دریافت لینک اختصاصی (کوتاه‌تر) روی دکمه خرید کلیک کنید."
	b.edit(ctx, query, text, menus.LinkKeyboard())
}

func (b *Bot) createLinkPayment(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	if premium, err := b.store.ActiveLink(ctx, user.ID, true); err == nil && premium != nil {
		b.alert(ctx, query, "شما در حال حاضر لینک اختصاصی دارید.")
		return
	}
	amount := b.settingInt(ctx, database.KeyLinkPrice, database.DefaultLinkPrice)
	b.startPayment(ctx, query.Message.GetChat().ID, user, database.PaymentTypeLink, amount, "خرید لینک ناشناس اختصاصی")
}

func (b *Bot) createAdPayment(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	if active, err := b.store.ActiveAd(ctx); err == nil && active != nil {
		b.alert(ctx, query, "یک تبلیغ فعال وجود دارد، بعداً مراجعه کنید.")
		return
	}
	amount := b.settingInt(ctx, database.KeyAdPrice, database.DefaultAdPrice)
	b.startPayment(ctx, query.Message.GetChat().ID, user, database.PaymentTypeAd, amount, "ثبت تبلیغ در ربات")
}

func (b *Bot) startPayment(ctx context.Context, chatID int64, user *database.User, kind string, amount int64, description string) {
	if configured, _ := b.pay.Configured(); !configured {
		b.send(ctx, chatID, "⚠️ درگاه پرداخت هنوز تنظیم نشده است. لطفاً بعداً تلاش کنید.")
		return
	}
	record, err := b.store.CreatePayment(ctx, user.ID, amount, kind)
	if err != nil {
		log.Printf("create payment: %v", err)
		b.send(ctx, chatID, "⚠️ ایجاد پرداخت انجام نشد.")
		return
	}
	invoice, err := b.pay.CreateInvoice(ctx, payment.InvoiceRequest{
		Amount:      amount,
		Description: description,
		CallbackURL: b.env.WebhookPublicURL,
		Metadata: map[string]string{
			"payment_id": strconv.FormatInt(record.ID, 10),
			"user_id":    strconv.FormatInt(user.ID, 10),
			"type":       kind,
		},
	})
	if err != nil {
		log.Printf("create invoice: %v", err)
		b.send(ctx, chatID, "⚠️ اتصال به درگاه پرداخت ناموفق بود. لطفاً بعداً تلاش کنید.")
		return
	}
	if err := b.store.SetInvoiceToken(ctx, record.ID, invoice.Token); err != nil {
		log.Printf("set invoice token: %v", err)
	}
	b.sendMarkup(ctx, chatID, fmt.Sprintf("💳 مبلغ %d تومان\nبرای تکمیل پرداخت روی دکمه زیر کلیک کنید.", amount), menus.PayKeyboard(invoice.URL))
}

func (b *Bot) showChats(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	conversations, err := b.store.Conversations(ctx, user.ID)
	if err != nil {
		log.Printf("load conversations: %v", err)
		b.edit(ctx, query, "⚠️ دریافت گفتگوها انجام نشد.", menus.BackKeyboard("menu:main"))
		return
	}
	if len(conversations) == 0 {
		b.edit(ctx, query, "💬 هنوز گفتگویی ندارید.\n\nبا ساخت لینک ناشناس، دیگران می‌توانند به شما پیام بدهند.", menus.ChatsKeyboard(nil))
		return
	}
	b.edit(ctx, query, "💬 گفتگوهای شما\n\nیک گفتگو را انتخاب کنید:", menus.ChatsKeyboard(conversations))
}

func (b *Bot) openConversation(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	peerID, err := parseSuffix(query.Data, "conv:open:")
	if err != nil {
		b.edit(ctx, query, "⚠️ گفتگو نامعتبر است.", menus.BackKeyboard("main:chats"))
		return
	}
	messages, err := b.store.Conversation(ctx, user.ID, peerID)
	if err != nil {
		log.Printf("load conversation: %v", err)
		b.edit(ctx, query, "⚠️ دریافت گفتگو انجام نشد.", menus.BackKeyboard("main:chats"))
		return
	}
	name := "کاربر ناشناس"
	if peer, err := b.store.User(ctx, peerID); err == nil {
		name = menus.ConversationName(peer.DisplayName, peer.Username)
	}
	lines := make([]string, 0, len(messages))
	for _, message := range messages {
		who := menus.Escape(name)
		if message.SenderID == user.ID {
			who = "شما"
		}
		lines = append(lines, "▫️ "+who+": "+menus.Escape(message.Text))
	}
	text := "💬 گفتگو با " + menus.Escape(name)
	if len(lines) == 0 {
		text += "\n\nهنوز پیامی رد و بدل نشده است."
	} else {
		text += "\n\n" + truncateText(strings.Join(lines, "\n\n"), 3500)
	}
	keyboard := &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "✍️ ارسال پاسخ", CallbackData: "conv:reply:" + strconv.FormatInt(peerID, 10)}},
		{{Text: "🔙 بازگشت", CallbackData: "main:chats"}},
	}}
	b.edit(ctx, query, text, keyboard)
}

func (b *Bot) startConversationReply(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	peerID, err := parseSuffix(query.Data, "conv:reply:")
	if err != nil {
		b.edit(ctx, query, "⚠️ گفتگو نامعتبر است.", menus.BackKeyboard("main:chats"))
		return
	}
	b.states.Set(user.ID, State{Kind: StateReply, PeerID: peerID})
	b.edit(ctx, query, "✍️ متن پاسخ خود را ارسال کنید.", menus.CancelKeyboard())
}

func (b *Bot) startMessageReply(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	messageID, err := parseSuffix(query.Data, "reply:msg:")
	if err != nil {
		b.alert(ctx, query, "این دکمه معتبر نیست.")
		return
	}
	message, err := b.store.Message(ctx, messageID)
	if err != nil {
		b.alert(ctx, query, "پیام یافت نشد.")
		return
	}
	if message.ReceiverID != user.ID {
		b.alert(ctx, query, "این پیام برای شما نیست.")
		return
	}
	sender, err := b.store.User(ctx, message.SenderID)
	if err != nil {
		b.alert(ctx, query, "فرستنده پیام در دسترس نیست.")
		return
	}
	b.states.Set(user.ID, State{Kind: StateReply, PeerID: message.SenderID, RefID: message.ID})
	b.edit(ctx, query, menus.IncomingText(sender, message.Text), nil)
	b.sendMarkup(ctx, query.Message.GetChat().ID, "✍️ پاسخ خود را بنویسید:", menus.CancelKeyboard())
}

func (b *Bot) showSettings(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	name := strings.TrimSpace(user.DisplayName)
	if name == "" {
		name = "تنظیم نشده"
	}
	text := "⚙️ تنظیمات\n\n👤 نام نمایشی: " + menus.Escape(name)
	b.edit(ctx, query, text, menus.SettingsKeyboard())
}

func (b *Bot) showLinks(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	links, err := b.store.LinksOfUser(ctx, user.ID)
	if err != nil {
		log.Printf("load links: %v", err)
		b.edit(ctx, query, "⚠️ دریافت لینک‌ها انجام نشد.", menus.SettingsKeyboard())
		return
	}
	lines := make([]string, 0, len(links))
	for _, link := range links {
		kind := "عادی"
		if link.IsPremium {
			kind = "اختصاصی"
		}
		status := "فعال"
		if !link.IsActive {
			status = "غیرفعال"
		}
		lines = append(lines, fmt.Sprintf("• <code>%s</code> — %s — %s", menus.Escape(link.LinkCode), kind, status))
	}
	text := "🔗 لینک‌های من\n\n"
	if len(lines) == 0 {
		text += "هنوز لینکی نساخته‌اید."
	} else {
		text += strings.Join(lines, "\n")
	}
	b.edit(ctx, query, text, menus.LinksKeyboard(links))
}

func (b *Bot) deactivateLink(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	linkID, err := parseSuffix(query.Data, "link:off:")
	if err != nil {
		b.edit(ctx, query, "⚠️ لینک نامعتبر است.", menus.SettingsKeyboard())
		return
	}
	if err := b.store.DeactivateLink(ctx, linkID, user.ID); err != nil {
		log.Printf("deactivate link: %v", err)
	}
	b.showLinks(ctx, query, user)
}

func (b *Bot) showAds(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	if active, err := b.store.ActiveAd(ctx); err == nil && active != nil {
		b.edit(ctx, query, "📢 یک تبلیغ فعال وجود دارد، بعداً مراجعه کنید.", menus.ActiveAdKeyboard())
		return
	}
	if pending, err := b.store.PendingAdOfUser(ctx, user.ID); err == nil && pending != nil {
		b.edit(ctx, query, "📢 تبلیغ شما ثبت شده و در انتظار تایید ادمین است.", menus.BackKeyboard("menu:main"))
		return
	}
	days := b.settingInt(ctx, database.KeyAdDurationDays, database.DefaultAdDurationDays)
	amount := b.settingInt(ctx, database.KeyAdPrice, database.DefaultAdPrice)
	text := fmt.Sprintf("📢 تبلیغات\n\nتبلیغ شما به مدت %d روز در ابتدای منوی همه کاربران نمایش داده می‌شود.\n\n💰 هزینه ثبت: %d تومان", days, amount)
	b.edit(ctx, query, text, menus.AdsKeyboard())
}

func (b *Bot) handleState(ctx context.Context, msg *telego.Message, user *database.User) bool {
	state, ok := b.states.Get(user.ID)
	if !ok {
		return false
	}
	text := strings.TrimSpace(msg.Text)
	caption := strings.TrimSpace(msg.Caption)
	chatID := msg.Chat.ID

	switch state.Kind {
	case StateContact:
		target, err := b.findUser(ctx, text)
		if err != nil {
			b.sendMarkup(ctx, chatID, "⚠️ کاربری با این مشخصات یافت نشد. شناسه عددی یا یوزرنیم مخاطب را دوباره ارسال کنید.", menus.CancelKeyboard())
			return true
		}
		if target.ID == user.ID {
			b.sendMarkup(ctx, chatID, "⚠️ نمی‌توانید به خودتان پیام ارسال کنید. مخاطب دیگری را وارد کنید.", menus.CancelKeyboard())
			return true
		}
		if target.IsBanned {
			b.sendMarkup(ctx, chatID, "⚠️ این کاربر مسدود شده است. مخاطب دیگری را وارد کنید.", menus.CancelKeyboard())
			return true
		}
		b.states.Set(user.ID, State{Kind: StateMessage, PeerID: target.ID})
		b.sendMarkup(ctx, chatID, "✍️ متن پیام خود را ارسال کنید.", menus.CancelKeyboard())
	case StateMessage, StateAnon:
		if text == "" {
			b.sendMarkup(ctx, chatID, "⚠️ پیام متنی ارسال کنید.", menus.CancelKeyboard())
			return true
		}
		b.deliverMessage(ctx, chatID, user, state.PeerID, text, false)
	case StateReply:
		if text == "" {
			b.sendMarkup(ctx, chatID, "⚠️ پاسخ متنی ارسال کنید.", menus.CancelKeyboard())
			return true
		}
		b.deliverMessage(ctx, chatID, user, state.PeerID, text, true)
	case StateDisplayName:
		name := truncateText(text, 32)
		if name == "" {
			b.sendMarkup(ctx, chatID, "⚠️ نام نمایشی نمی‌تواند خالی باشد.", menus.CancelKeyboard())
			return true
		}
		if err := b.store.SetDisplayName(ctx, user.ID, name); err != nil {
			log.Printf("set display name: %v", err)
			b.send(ctx, chatID, "⚠️ ذخیره نام نمایشی انجام نشد.")
			return true
		}
		b.states.Delete(user.ID)
		user.DisplayName = name
		b.send(ctx, chatID, "✅ نام نمایشی شما به «"+name+"» تغییر کرد.")
		b.showMain(ctx, chatID, user)
	case StateAdContent:
		adText := text
		mediaID, mediaType := "", ""
		if len(msg.Photo) > 0 {
			mediaID = msg.Photo[len(msg.Photo)-1].FileID
			mediaType = "photo"
			if adText == "" {
				adText = caption
			}
		} else if msg.Video != nil {
			mediaID = msg.Video.FileID
			mediaType = "video"
			if adText == "" {
				adText = caption
			}
		}
		if adText == "" {
			b.sendMarkup(ctx, chatID, "⚠️ متن تبلیغ را همراه با عکس یا ویدیو ارسال کنید.", menus.CancelKeyboard())
			return true
		}
		ad, err := b.store.CreateAd(ctx, user.ID, truncateText(adText, 1024), mediaID, mediaType)
		if err != nil {
			log.Printf("create ad: %v", err)
			b.send(ctx, chatID, "⚠️ ثبت تبلیغ انجام نشد.")
			return true
		}
		b.states.Delete(user.ID)
		b.send(ctx, chatID, "✅ تبلیغ شما ثبت شد و پس از تایید ادمین به مدت تعیین‌شده فعال می‌شود.")
		b.notifyAdmins(ctx, ad, user)
	default:
		return b.handleAdminState(ctx, msg, user, state)
	}
	return true
}

func (b *Bot) deliverMessage(ctx context.Context, chatID int64, sender *database.User, peerID int64, text string, isReply bool) {
	message, err := b.store.AddMessage(ctx, sender.ID, peerID, text, isReply)
	b.states.Delete(sender.ID)
	if err != nil {
		log.Printf("add message: %v", err)
		b.send(ctx, chatID, "⚠️ ارسال پیام انجام نشد.")
		return
	}
	body := menus.IncomingText(sender, text)
	if isReply {
		body = "✍️ پاسخ ناشناس جدید\nاز طرف: " + menus.SenderLabel(sender) + "\n\n" + menus.Escape(text)
	}
	if b.sendMarkup(ctx, peerID, body, menus.ReplyKeyboard(message.ID)) {
		b.send(ctx, chatID, "✅ پیام شما ارسال شد.")
	} else {
		b.send(ctx, chatID, "⚠️ ارسال پیام به مخاطب ممکن نشد.")
	}
	b.showMain(ctx, chatID, sender)
}

func (b *Bot) sendAdContent(ctx context.Context, chatID int64, ad *database.Ad, text string, keyboard *telego.InlineKeyboardMarkup) {
	var markup telego.ReplyMarkup
	if keyboard != nil {
		markup = keyboard
	}
	if ad.MediaID != "" {
		switch ad.MediaType {
		case "photo":
			if _, err := b.tg.SendPhoto(ctx, &telego.SendPhotoParams{
				ChatID:      telego.ChatID{ID: chatID},
				Photo:       telego.InputFile{FileID: ad.MediaID},
				Caption:     text,
				ParseMode:   telego.ModeHTML,
				ReplyMarkup: markup,
			}); err == nil {
				return
			}
		case "video":
			if _, err := b.tg.SendVideo(ctx, &telego.SendVideoParams{
				ChatID:      telego.ChatID{ID: chatID},
				Video:       telego.InputFile{FileID: ad.MediaID},
				Caption:     text,
				ParseMode:   telego.ModeHTML,
				ReplyMarkup: markup,
			}); err == nil {
				return
			}
		}
	}
	b.sendMarkup(ctx, chatID, text, keyboard)
}

func (b *Bot) notifyAdmins(ctx context.Context, ad *database.Ad, author *database.User) {
	ids, err := b.store.AdminIDs(ctx)
	if err != nil {
		log.Printf("load admins: %v", err)
		return
	}
	label := menus.ConversationName(author.DisplayName, author.Username)
	text := fmt.Sprintf("📢 تبلیغ جدید #%d\n👤 %s (%d)\n\n%s", ad.ID, menus.Escape(label), author.ID, menus.Escape(truncateText(ad.AdText, 600)))
	for _, id := range ids {
		b.sendMarkup(ctx, id, text, menus.AdReviewKeyboard(ad.ID))
	}
}

func (b *Bot) forceJoin(ctx context.Context, chatID, userID int64) bool {
	channel := strings.TrimSpace(b.setting(ctx, database.KeyForceJoinChannel))
	if channel == "" {
		return true
	}
	chat := joinChatID(channel)
	if chat == nil {
		return true
	}
	member, err := b.tg.GetChatMember(ctx, &telego.GetChatMemberParams{ChatID: *chat, UserID: userID})
	if err != nil {
		log.Printf("force join check: %v", err)
		return true
	}
	if member.MemberIsMember() {
		return true
	}
	b.sendMarkup(ctx, chatID, "🔐 برای استفاده از ربات ابتدا باید در کانال ما عضو شوید.", menus.JoinKeyboard(joinURL(channel)))
	return false
}

func (b *Bot) findUser(ctx context.Context, raw string) (*database.User, error) {
	value := strings.TrimSpace(raw)
	value = strings.TrimPrefix(value, "@")
	if value == "" {
		return nil, database.ErrNotFound
	}
	if id, err := strconv.ParseInt(value, 10, 64); err == nil {
		return b.store.User(ctx, id)
	}
	return b.store.UserByUsername(ctx, value)
}

func joinChatID(value string) *telego.ChatID {
	if strings.HasPrefix(value, "@") {
		return &telego.ChatID{Username: value}
	}
	if id, err := strconv.ParseInt(value, 10, 64); err == nil {
		return &telego.ChatID{ID: id}
	}
	if name := channelName(value); name != "" {
		return &telego.ChatID{Username: "@" + name}
	}
	return nil
}

func joinURL(value string) string {
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return value
	}
	if name := channelName(value); name != "" {
		return "https://t.me/" + name
	}
	return ""
}

func channelName(value string) string {
	name := strings.TrimSpace(value)
	name = strings.TrimPrefix(name, "https://")
	name = strings.TrimPrefix(name, "http://")
	name = strings.TrimPrefix(name, "t.me/")
	name = strings.TrimPrefix(name, "telegram.me/")
	name = strings.TrimPrefix(name, "@")
	if index := strings.IndexAny(name, "/?#"); index >= 0 {
		name = name[:index]
	}
	return name
}

func parseSuffix(data, prefix string) (int64, error) {
	return strconv.ParseInt(strings.TrimPrefix(data, prefix), 10, 64)
}

func randomCode(length int) string {
	buffer := make([]byte, length)
	if _, err := rand.Read(buffer); err != nil {
		return strings.Repeat("a", length)
	}
	for index := range buffer {
		buffer[index] = codeAlphabet[int(buffer[index])%len(codeAlphabet)]
	}
	return string(buffer)
}

func truncateText(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}
