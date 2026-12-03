package handlers

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/mymmrac/telego"

	"github.com/argneshin/roorastbot/internal/database"
	"github.com/argneshin/roorastbot/internal/menus"
)

func (b *Bot) showAdmin(ctx context.Context, chatID int64) {
	b.sendMarkup(ctx, chatID, "🛠 پنل مدیریت\n\nیکی از بخش‌ها را انتخاب کنید:", menus.AdminKeyboard())
}

func (b *Bot) handleAdminCallback(ctx context.Context, query *telego.CallbackQuery, user *database.User) {
	data := query.Data

	switch {
	case data == "admin:home":
		b.edit(ctx, query, "🛠 پنل مدیریت\n\nیکی از بخش‌ها را انتخاب کنید:", menus.AdminKeyboard())
	case data == "admin:stats":
		b.showAdminStats(ctx, query)
	case data == "admin:settings":
		b.showAdminSettings(ctx, query)
	case data == "admin:set:rules":
		b.states.Set(user.ID, State{Kind: StateAdminRules})
		b.edit(ctx, query, "📜 متن جدید قوانین را ارسال کنید.", menus.CancelKeyboard())
	case data == "admin:set:channel":
		b.states.Set(user.ID, State{Kind: StateAdminChannel})
		b.edit(ctx, query, "🔗 لینک یا یوزرنیم کانال جوین اجباری را ارسال کنید (مثال @channel).\nبرای حذف جوین اجباری «-» ارسال کنید.", menus.CancelKeyboard())
	case data == "admin:set:name":
		b.states.Set(user.ID, State{Kind: StateAdminName})
		b.edit(ctx, query, "✍️ نام نمایشی جدید ربات را ارسال کنید.", menus.CancelKeyboard())
	case data == "admin:gateway":
		b.showGateway(ctx, query)
	case data == "admin:set:key":
		b.states.Set(user.ID, State{Kind: StateAdminKey})
		b.edit(ctx, query, "🔑 مقدار جدید API_KEY درگاه نوآپی را ارسال کنید.", menus.CancelKeyboard())
	case data == "admin:set:secret":
		b.states.Set(user.ID, State{Kind: StateAdminSecret})
		b.edit(ctx, query, "🔐 مقدار جدید WEBHOOK_SECRET را ارسال کنید.", menus.CancelKeyboard())
	case data == "admin:ads":
		b.showAdminAds(ctx, query)
	case strings.HasPrefix(data, "admin:ad:ok:"):
		b.reviewAd(ctx, query, true)
	case strings.HasPrefix(data, "admin:ad:no:"):
		b.reviewAd(ctx, query, false)
	case data == "admin:users":
		b.states.Set(user.ID, State{Kind: StateAdminSearch})
		b.edit(ctx, query, "👥 شناسه عددی یا یوزرنیم کاربر را ارسال کنید.", menus.CancelKeyboard())
	case strings.HasPrefix(data, "admin:user:open:"):
		b.openUserCard(ctx, query)
	case strings.HasPrefix(data, "admin:user:ban:"):
		b.setUserBan(ctx, query, true)
	case strings.HasPrefix(data, "admin:user:unban:"):
		b.setUserBan(ctx, query, false)
	case strings.HasPrefix(data, "admin:user:grant:"):
		b.grantAdmin(ctx, query)
	default:
		b.edit(ctx, query, "این دکمه دیگر معتبر نیست.", menus.AdminKeyboardWith("admin:home"))
	}
}

func (b *Bot) showAdminStats(ctx context.Context, query *telego.CallbackQuery) {
	stats, err := b.store.Stats(ctx)
	if err != nil {
		log.Printf("load stats: %v", err)
		b.edit(ctx, query, "⚠️ دریافت آمار انجام نشد.", menus.AdminKeyboardWith("admin:home"))
		return
	}
	text := fmt.Sprintf("📊 آمار ربات\n\n👥 کاربران: %d\n🔗 لینک‌های فعال: %d\n📢 تبلیغات فعال: %d\n💰 درآمد کل: %d تومان", stats.Users, stats.Links, stats.Ads, stats.Revenue)
	b.edit(ctx, query, text, menus.AdminKeyboardWith("admin:home"))
}

func (b *Bot) showAdminSettings(ctx context.Context, query *telego.CallbackQuery) {
	rules := b.setting(ctx, database.KeyRulesText)
	channel := b.setting(ctx, database.KeyForceJoinChannel)
	name := b.setting(ctx, database.KeyBotDisplayName)
	if strings.TrimSpace(channel) == "" {
		channel = "تنظیم نشده"
	}
	if strings.TrimSpace(name) == "" {
		name = database.DefaultBotDisplayName
	}
	text := fmt.Sprintf("⚙️ تنظیمات ربات\n\n📜 قوانین: %s\n🔗 کانال جوین اجباری: %s\n✍️ نام نمایشی ربات: %s",
		menus.Escape(truncateText(strings.TrimSpace(rules), 80)), menus.Escape(channel), menus.Escape(name))
	b.edit(ctx, query, text, menus.AdminSettingsKeyboard())
}

func (b *Bot) showGateway(ctx context.Context, query *telego.CallbackQuery) {
	apiKey := credentialState(b.setting(ctx, database.KeyNoaPayAPIKey))
	secret := credentialState(b.setting(ctx, database.KeyNoaPayWebhookSecret))
	text := fmt.Sprintf("💳 تنظیمات درگاه نوآپی\n\n🔑 API_KEY: %s\n🔐 WEBHOOK_SECRET: %s", apiKey, secret)
	b.edit(ctx, query, text, menus.AdminGatewayKeyboard())
}

func (b *Bot) showAdminAds(ctx context.Context, query *telego.CallbackQuery) {
	ads, err := b.store.PendingAds(ctx)
	if err != nil {
		log.Printf("load pending ads: %v", err)
		b.edit(ctx, query, "⚠️ دریافت تبلیغات انجام نشد.", menus.AdminKeyboardWith("admin:home"))
		return
	}
	if len(ads) == 0 {
		b.edit(ctx, query, "📢 تبلیغ در انتظار تایید وجود ندارد.", menus.AdminKeyboardWith("admin:home"))
		return
	}
	chatID := query.Message.GetChat().ID
	b.edit(ctx, query, fmt.Sprintf("📢 %d تبلیغ در انتظار تایید:", len(ads)), menus.AdminKeyboardWith("admin:home"))
	for index := range ads {
		ad := ads[index]
		author := ""
		if user, err := b.store.User(ctx, ad.UserID); err == nil {
			author = menus.ConversationName(user.DisplayName, user.Username)
		}
		text := fmt.Sprintf("📢 تبلیغ #%d\n👤 %s (%d)\n🕒 %s\n\n%s", ad.ID, menus.Escape(author), ad.UserID, ad.CreatedAt.Format("2006-01-02 15:04"), menus.Escape(truncateText(ad.AdText, 700)))
		b.sendAdContent(ctx, chatID, &ad, text, menus.AdReviewKeyboard(ad.ID))
	}
}

func (b *Bot) reviewAd(ctx context.Context, query *telego.CallbackQuery, approve bool) {
	prefix := "admin:ad:no:"
	if approve {
		prefix = "admin:ad:ok:"
	}
	adID, err := parseSuffix(query.Data, prefix)
	if err != nil {
		b.edit(ctx, query, "⚠️ تبلیغ نامعتبر است.", menus.AdminKeyboardWith("admin:home"))
		return
	}
	ad, err := b.store.Ad(ctx, adID)
	if err != nil {
		b.edit(ctx, query, "⚠️ تبلیغ یافت نشد.", menus.AdminKeyboardWith("admin:home"))
		return
	}
	if approve {
		days := b.settingInt(ctx, database.KeyAdDurationDays, database.DefaultAdDurationDays)
		if err := b.store.ApproveAd(ctx, ad.ID, time.Now().AddDate(0, 0, int(days))); err != nil {
			log.Printf("approve ad: %v", err)
			b.edit(ctx, query, "⚠️ تایید تبلیغ انجام نشد.", menus.AdminKeyboardWith("admin:home"))
			return
		}
		b.edit(ctx, query, fmt.Sprintf("✅ تبلیغ #%d تایید شد و به مدت %d روز فعال است.", ad.ID, days), nil)
		b.send(ctx, ad.UserID, fmt.Sprintf("✅ تبلیغ شما تایید شد و به مدت %d روز در ابتدای منوی همه کاربران نمایش داده می‌شود.", days))
		return
	}
	if err := b.store.SetAdStatus(ctx, ad.ID, database.AdStatusRejected); err != nil {
		log.Printf("reject ad: %v", err)
		b.edit(ctx, query, "⚠️ رد تبلیغ انجام نشد.", menus.AdminKeyboardWith("admin:home"))
		return
	}
	b.edit(ctx, query, fmt.Sprintf("❌ تبلیغ #%d رد شد.", ad.ID), nil)
	b.send(ctx, ad.UserID, "❌ تبلیغ شما توسط ادمین رد شد.")
}

func (b *Bot) openUserCard(ctx context.Context, query *telego.CallbackQuery) {
	userID, err := parseSuffix(query.Data, "admin:user:open:")
	if err != nil {
		b.edit(ctx, query, "⚠️ کاربر نامعتبر است.", menus.AdminKeyboardWith("admin:home"))
		return
	}
	b.renderUserCard(ctx, query, userID)
}

func (b *Bot) renderUserCard(ctx context.Context, query *telego.CallbackQuery, userID int64) {
	target, err := b.store.User(ctx, userID)
	if err != nil {
		b.edit(ctx, query, "⚠️ کاربر یافت نشد.", menus.AdminKeyboardWith("admin:home"))
		return
	}
	b.edit(ctx, query, userCardText(target), menus.UserAdminKeyboard(target))
}

func (b *Bot) setUserBan(ctx context.Context, query *telego.CallbackQuery, banned bool) {
	prefix := "admin:user:unban:"
	if banned {
		prefix = "admin:user:ban:"
	}
	userID, err := parseSuffix(query.Data, prefix)
	if err != nil {
		b.edit(ctx, query, "⚠️ کاربر نامعتبر است.", menus.AdminKeyboardWith("admin:home"))
		return
	}
	if err := b.store.SetBanned(ctx, userID, banned); err != nil {
		log.Printf("set banned: %v", err)
		b.edit(ctx, query, "⚠️ تغییر وضعیت کاربر انجام نشد.", menus.AdminKeyboardWith("admin:home"))
		return
	}
	if banned {
		b.send(ctx, userID, "🚫 شما از ربات مسدود شده‌اید.")
	}
	b.renderUserCard(ctx, query, userID)
}

func (b *Bot) grantAdmin(ctx context.Context, query *telego.CallbackQuery) {
	userID, err := parseSuffix(query.Data, "admin:user:grant:")
	if err != nil {
		b.edit(ctx, query, "⚠️ کاربر نامعتبر است.", menus.AdminKeyboardWith("admin:home"))
		return
	}
	if err := b.store.SetAdmin(ctx, userID, true); err != nil {
		log.Printf("grant admin: %v", err)
		b.edit(ctx, query, "⚠️ اعطای دسترسی ادمین انجام نشد.", menus.AdminKeyboardWith("admin:home"))
		return
	}
	b.send(ctx, userID, "🛠 دسترسی ادمین برای شما فعال شد.")
	b.renderUserCard(ctx, query, userID)
}

func (b *Bot) handleAdminState(ctx context.Context, msg *telego.Message, user *database.User, state State) bool {
	if !user.IsAdmin {
		return false
	}
	chatID := msg.Chat.ID
	text := strings.TrimSpace(msg.Text)

	switch state.Kind {
	case StateAdminRules:
		if text == "" {
			b.sendMarkup(ctx, chatID, "⚠️ متن قوانین را ارسال کنید.", menus.CancelKeyboard())
			return true
		}
		if err := b.store.SetSetting(ctx, database.KeyRulesText, text); err != nil {
			log.Printf("save rules: %v", err)
			b.send(ctx, chatID, "⚠️ ذخیره قوانین انجام نشد.")
			return true
		}
		b.states.Delete(user.ID)
		b.send(ctx, chatID, "✅ متن قوانین ذخیره شد.")
		b.showAdmin(ctx, chatID)
	case StateAdminChannel:
		value := text
		if value == "-" {
			value = ""
		}
		if value != "" && joinChatID(value) == nil {
			b.sendMarkup(ctx, chatID, "⚠️ مقدار نامعتبر است. یوزرنیم کانال (مثال @channel) یا «-» برای حذف ارسال کنید.", menus.CancelKeyboard())
			return true
		}
		if err := b.store.SetSetting(ctx, database.KeyForceJoinChannel, value); err != nil {
			log.Printf("save channel: %v", err)
			b.send(ctx, chatID, "⚠️ ذخیره کانال انجام نشد.")
			return true
		}
		b.states.Delete(user.ID)
		b.send(ctx, chatID, "✅ لینک کانال جوین اجباری ذخیره شد.")
		b.showAdmin(ctx, chatID)
	case StateAdminName:
		name := truncateText(text, 64)
		if name == "" {
			b.sendMarkup(ctx, chatID, "⚠️ نام نمایشی نمی‌تواند خالی باشد.", menus.CancelKeyboard())
			return true
		}
		if err := b.store.SetSetting(ctx, database.KeyBotDisplayName, name); err != nil {
			log.Printf("save bot name: %v", err)
			b.send(ctx, chatID, "⚠️ ذخیره نام نمایشی انجام نشد.")
			return true
		}
		b.states.Delete(user.ID)
		b.send(ctx, chatID, "✅ نام نمایشی ربات ذخیره شد.")
		b.showAdmin(ctx, chatID)
	case StateAdminKey:
		if text == "" {
			b.sendMarkup(ctx, chatID, "⚠️ مقدار API_KEY را ارسال کنید.", menus.CancelKeyboard())
			return true
		}
		if err := b.store.SetSetting(ctx, database.KeyNoaPayAPIKey, text); err != nil {
			log.Printf("save api key: %v", err)
			b.send(ctx, chatID, "⚠️ ذخیره API_KEY انجام نشد.")
			return true
		}
		b.states.Delete(user.ID)
		b.SyncSettings(ctx)
		b.send(ctx, chatID, "✅ API_KEY درگاه ذخیره شد.")
		b.showAdmin(ctx, chatID)
	case StateAdminSecret:
		if text == "" {
			b.sendMarkup(ctx, chatID, "⚠️ مقدار WEBHOOK_SECRET را ارسال کنید.", menus.CancelKeyboard())
			return true
		}
		if err := b.store.SetSetting(ctx, database.KeyNoaPayWebhookSecret, text); err != nil {
			log.Printf("save secret: %v", err)
			b.send(ctx, chatID, "⚠️ ذخیره WEBHOOK_SECRET انجام نشد.")
			return true
		}
		b.states.Delete(user.ID)
		b.SyncSettings(ctx)
		b.send(ctx, chatID, "✅ WEBHOOK_SECRET درگاه ذخیره شد.")
		b.showAdmin(ctx, chatID)
	case StateAdminSearch:
		if text == "" {
			b.sendMarkup(ctx, chatID, "⚠️ شناسه یا یوزرنیم کاربر را ارسال کنید.", menus.CancelKeyboard())
			return true
		}
		users, err := b.store.SearchUsers(ctx, text)
		if err != nil || len(users) == 0 {
			b.states.Delete(user.ID)
			b.sendMarkup(ctx, chatID, "⚠️ کاربری یافت نشد.", menus.AdminKeyboardWith("admin:home"))
			return true
		}
		b.states.Delete(user.ID)
		if len(users) == 1 {
			b.sendMarkup(ctx, chatID, userCardText(&users[0]), menus.UserAdminKeyboard(&users[0]))
			return true
		}
		lines := make([]string, 0, len(users))
		for _, found := range users {
			lines = append(lines, fmt.Sprintf("👤 %d — %s", found.ID, menus.Escape(menus.ConversationName(found.DisplayName, found.Username))))
		}
		b.sendMarkup(ctx, chatID, "👥 نتایج جستجو:\n\n"+strings.Join(lines, "\n"), menus.UserSearchKeyboard(users))
	default:
		return false
	}
	return true
}

func userCardText(user *database.User) string {
	name := strings.TrimSpace(user.DisplayName)
	if name == "" {
		name = "تنظیم نشده"
	}
	username := "ندارد"
	if strings.TrimSpace(user.Username) != "" {
		username = "@" + user.Username
	}
	banned := "خیر"
	if user.IsBanned {
		banned = "بله"
	}
	admin := "خیر"
	if user.IsAdmin {
		admin = "بله"
	}
	return fmt.Sprintf("👤 کاربر %d\n\nنام: %s\nیوزرنیم: %s\nنام نمایشی: %s\nمسدود: %s\nادمین: %s",
		user.ID, menus.Escape(user.FirstName), menus.Escape(username), menus.Escape(name), banned, admin)
}

func credentialState(value string) string {
	if strings.TrimSpace(value) == "" {
		return "تنظیم نشده"
	}
	return "تنظیم شده"
}
