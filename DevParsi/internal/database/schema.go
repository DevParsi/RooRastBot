package database

const (
	KeyRulesText            = "rules_text"
	KeyForceJoinChannel     = "force_join_channel"
	KeyBotDisplayName       = "bot_display_name"
	KeyNoaPayAPIKey         = "noapay_api_key"
	KeyNoaPayWebhookSecret  = "noapay_webhook_secret"
	KeyLinkPrice            = "link_price"
	KeyAdPrice              = "ad_price"
	KeyAdDurationDays       = "ad_duration_days"
	DefaultLinkPrice        = 29000
	DefaultAdPrice          = 99000
	DefaultAdDurationDays   = 7
	PaymentTypeLink         = "link"
	PaymentTypeAd           = "ad"
	PaymentStatusPending    = "pending"
	PaymentStatusPaid       = "paid"
	AdStatusPending         = "pending"
	AdStatusActive          = "active"
	AdStatusRejected        = "rejected"
	AdStatusExpired         = "expired"
	DefaultBotDisplayName   = "RooRastBot"
	DefaultForceJoinChannel = ""
)

const DefaultRules = `📜 قوانین و شرایط استفاده از ربات

۱. این ربات برای ارسال و دریافت پیام به صورت ناشناس طراحی شده است.
۲. استفاده از ربات برای توهین، تهدید، مزاحمت، تبلیغات غیرمجاز و هرگونه فعالیت غیرقانونی ممنوع است.
۳. ارسال هرگونه محتوای مجرمانه، خشونت‌آمیز، مستهجن یا نقض‌کننده حریم خصوصی دیگران ممنوع است.
۴. مسئولیت محتوای ارسال‌شده بر عهده فرستنده است.
۵. هویت شما در چت ناشناس نمایش داده نمی‌شود اما اطلاعات فنی برای پیگیری موارد نقض قوانین ذخیره می‌شود.
۶. مدیران ربات حق مسدودسازی کاربران نقض‌کننده قوانین را دارند.
۷. پذیرش این قوانین به معنی موافقت با سیاست حفظ حریم خصوصی ربات است.

برای استفاده از ربات، قوانین را تایید کنید.`

const schema = `
CREATE TABLE IF NOT EXISTS users (
    id BIGINT PRIMARY KEY,
    first_name TEXT NOT NULL DEFAULT '',
    username TEXT NOT NULL DEFAULT '',
    display_name TEXT NOT NULL DEFAULT '',
    anonymous_link TEXT NOT NULL DEFAULT '',
    privacy_accepted BOOLEAN NOT NULL DEFAULT FALSE,
    is_admin BOOLEAN NOT NULL DEFAULT FALSE,
    is_banned BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS messages (
    id BIGSERIAL PRIMARY KEY,
    sender_id BIGINT NOT NULL,
    receiver_id BIGINT NOT NULL,
    text TEXT NOT NULL,
    is_reply BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS messages_sender_idx ON messages (sender_id, created_at DESC);
CREATE INDEX IF NOT EXISTS messages_receiver_idx ON messages (receiver_id, created_at DESC);

CREATE TABLE IF NOT EXISTS links (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    link_code TEXT NOT NULL UNIQUE,
    is_premium BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMPTZ,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS links_user_idx ON links (user_id, is_active);

CREATE TABLE IF NOT EXISTS ads (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    ad_text TEXT NOT NULL DEFAULT '',
    media_id TEXT NOT NULL DEFAULT '',
    media_type TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'pending'
);

CREATE INDEX IF NOT EXISTS ads_status_idx ON ads (status, expires_at DESC);

CREATE TABLE IF NOT EXISTS payments (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    amount BIGINT NOT NULL,
    type TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    invoice_token TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS payments_token_idx ON payments (invoice_token);
CREATE INDEX IF NOT EXISTS payments_user_idx ON payments (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS deliveries (
    delivery_id TEXT PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
`

func defaultSettings() map[string]string {
	return map[string]string{
		KeyRulesText:           DefaultRules,
		KeyForceJoinChannel:    DefaultForceJoinChannel,
		KeyBotDisplayName:      DefaultBotDisplayName,
		KeyNoaPayAPIKey:        "",
		KeyNoaPayWebhookSecret: "",
		KeyLinkPrice:           "29000",
		KeyAdPrice:             "99000",
		KeyAdDurationDays:      "7",
	}
}
