package menus

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/mymmrac/telego"

	"github.com/argneshin/roorastbot/internal/database"
)

func Escape(text string) string {
	return html.EscapeString(text)
}

func MainText(botName string, user *database.User) string {
	if strings.TrimSpace(botName) == "" {
		botName = database.DefaultBotDisplayName
	}
	name := user.DisplayName
	if strings.TrimSpace(name) == "" {
		name = user.FirstName
	}
	if strings.TrimSpace(name) == "" {
		name = "کاربر"
	}
	return fmt.Sprintf("<b>%s</b>\n\nسلام <b>%s</b> 👋\nبه ربات چت ناشناس خوش آمدید.\n\nیکی از گزینه‌های زیر را انتخاب کنید:", Escape(botName), Escape(name))
}

func MainKeyboard() *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "🔗 دریافت لینک ناشناس من", CallbackData: "main:link"}},
		{{Text: "💟 پیام به مخاطب خاص", CallbackData: "main:contact"}},
		{{Text: "💬 گفتگوهای من", CallbackData: "main:chats"}},
		{{Text: "⚙️ تنظیمات", CallbackData: "main:settings"}},
		{{Text: "📢 تبلیغات", CallbackData: "main:ads"}},
	}}
}

func RulesKeyboard() *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "✅ تایید قوانین", CallbackData: "rules:accept"}, {Text: "❌ رد", CallbackData: "rules:reject"}},
	}}
}

func JoinKeyboard(channelURL string) *telego.InlineKeyboardMarkup {
	rows := make([][]telego.InlineKeyboardButton, 0, 2)
	if channelURL != "" {
		rows = append(rows, []telego.InlineKeyboardButton{{Text: "🔗 عضویت در کانال", URL: channelURL}})
	}
	rows = append(rows, []telego.InlineKeyboardButton{{Text: "✅ عضو شدم", CallbackData: "join:check"}})
	return &telego.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func CancelKeyboard() *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "❌ انصراف", CallbackData: "cancel"}},
	}}
}

func BackKeyboard(callback string) *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "🔙 بازگشت", CallbackData: callback}},
	}}
}

func PayKeyboard(url string) *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "💳 پرداخت", URL: url}},
		{{Text: "❌ انصراف", CallbackData: "cancel"}},
	}}
}

func LinkKeyboard() *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "💳 خرید لینک اختصاصی", CallbackData: "pay:link"}},
		{{Text: "🔙 بازگشت", CallbackData: "menu:main"}},
	}}
}

func SettingsKeyboard() *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "✍️ تغییر نام نمایشی", CallbackData: "set:name"}},
		{{Text: "🔗 مدیریت لینک‌های من", CallbackData: "set:links"}},
		{{Text: "🔙 بازگشت به منوی اصلی", CallbackData: "menu:main"}},
	}}
}

func LinksKeyboard(links []database.Link) *telego.InlineKeyboardMarkup {
	rows := make([][]telego.InlineKeyboardButton, 0, len(links)+1)
	for _, link := range links {
		if !link.IsActive {
			continue
		}
		label := fmt.Sprintf("🗑 غیرفعال کردن %s", link.LinkCode)
		rows = append(rows, []telego.InlineKeyboardButton{{Text: label, CallbackData: "link:off:" + strconv.FormatInt(link.ID, 10)}})
	}
	rows = append(rows, []telego.InlineKeyboardButton{{Text: "🔙 بازگشت", CallbackData: "main:settings"}})
	return &telego.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func AdsKeyboard() *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "💳 ثبت تبلیغ", CallbackData: "ads:pay"}},
		{{Text: "🔙 بازگشت", CallbackData: "menu:main"}},
	}}
}

func ActiveAdKeyboard() *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "⏳ تبلیغ فعال", CallbackData: "ads:blocked"}},
		{{Text: "🔙 بازگشت", CallbackData: "menu:main"}},
	}}
}

func ChatsKeyboard(conversations []database.Conversation) *telego.InlineKeyboardMarkup {
	rows := make([][]telego.InlineKeyboardButton, 0, len(conversations)+1)
	for _, conversation := range conversations {
		label := "💬 " + ConversationName(conversation.PeerName, conversation.PeerUsername)
		rows = append(rows, []telego.InlineKeyboardButton{{Text: label, CallbackData: "conv:open:" + strconv.FormatInt(conversation.PeerID, 10)}})
	}
	rows = append(rows, []telego.InlineKeyboardButton{{Text: "🔙 بازگشت", CallbackData: "menu:main"}})
	return &telego.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func ReplyKeyboard(messageID int64) *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "✍️ پاسخ", CallbackData: "reply:msg:" + strconv.FormatInt(messageID, 10)}},
	}}
}

func ConversationName(displayName, username string) string {
	if name := strings.TrimSpace(displayName); name != "" {
		return name
	}
	if name := strings.TrimSpace(username); name != "" {
		return "@" + name
	}
	return "کاربر ناشناس"
}

func SenderLabel(user *database.User) string {
	if name := strings.TrimSpace(user.DisplayName); name != "" {
		return Escape(name)
	}
	return "ناشناس"
}

func IncomingText(sender *database.User, text string) string {
	return fmt.Sprintf("💟 پیام ناشناس جدید\nاز طرف: %s\n\n%s", SenderLabel(sender), Escape(text))
}

func AdHeader(text string) string {
	return "📢 <b>تبلیغ</b>\n\n" + Escape(text)
}

func AdminKeyboard() *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "📊 آمار ربات", CallbackData: "admin:stats"}},
		{{Text: "⚙️ تنظیمات ربات", CallbackData: "admin:settings"}},
		{{Text: "💳 تنظیمات درگاه (نوآپی)", CallbackData: "admin:gateway"}},
		{{Text: "📢 مدیریت تبلیغات", CallbackData: "admin:ads"}},
		{{Text: "👥 مدیریت کاربران", CallbackData: "admin:users"}},
		{{Text: "🔙 منوی اصلی", CallbackData: "menu:main"}},
	}}
}

func AdminKeyboardWith(callback string) *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "🔙 بازگشت به پنل", CallbackData: callback}},
	}}
}

func AdminSettingsKeyboard() *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "📜 ویرایش متن قوانین", CallbackData: "admin:set:rules"}},
		{{Text: "🔗 لینک کانال جوین اجباری", CallbackData: "admin:set:channel"}},
		{{Text: "✍️ نام نمایشی ربات", CallbackData: "admin:set:name"}},
		{{Text: "🔙 بازگشت به پنل", CallbackData: "admin:home"}},
	}}
}

func AdminGatewayKeyboard() *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "🔑 تغییر API_KEY", CallbackData: "admin:set:key"}},
		{{Text: "🔐 تغییر WEBHOOK_SECRET", CallbackData: "admin:set:secret"}},
		{{Text: "🔙 بازگشت به پنل", CallbackData: "admin:home"}},
	}}
}

func AdReviewKeyboard(adID int64) *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{
		{{Text: "✅ تایید", CallbackData: "admin:ad:ok:" + strconv.FormatInt(adID, 10)}, {Text: "❌ رد", CallbackData: "admin:ad:no:" + strconv.FormatInt(adID, 10)}},
	}}
}

func UserAdminKeyboard(user *database.User) *telego.InlineKeyboardMarkup {
	rows := make([][]telego.InlineKeyboardButton, 0, 4)
	if user.IsBanned {
		rows = append(rows, []telego.InlineKeyboardButton{{Text: "♻️ رفع مسدودی", CallbackData: "admin:user:unban:" + strconv.FormatInt(user.ID, 10)}})
	} else {
		rows = append(rows, []telego.InlineKeyboardButton{{Text: "🚫 مسدود کردن", CallbackData: "admin:user:ban:" + strconv.FormatInt(user.ID, 10)}})
	}
	if !user.IsAdmin {
		rows = append(rows, []telego.InlineKeyboardButton{{Text: "🛠 دادن دسترسی ادمین", CallbackData: "admin:user:grant:" + strconv.FormatInt(user.ID, 10)}})
	}
	rows = append(rows, []telego.InlineKeyboardButton{{Text: "🔙 بازگشت به پنل", CallbackData: "admin:home"}})
	return &telego.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func UserSearchKeyboard(users []database.User) *telego.InlineKeyboardMarkup {
	rows := make([][]telego.InlineKeyboardButton, 0, len(users)+1)
	for _, user := range users {
		label := fmt.Sprintf("👤 %d — %s", user.ID, ConversationName(user.DisplayName, user.Username))
		rows = append(rows, []telego.InlineKeyboardButton{{Text: label, CallbackData: "admin:user:open:" + strconv.FormatInt(user.ID, 10)}})
	}
	rows = append(rows, []telego.InlineKeyboardButton{{Text: "🔙 بازگشت به پنل", CallbackData: "admin:home"}})
	return &telego.InlineKeyboardMarkup{InlineKeyboard: rows}
}
