package storage

import "time"

// TelegramBotRow stores non-secret metadata for a managed Telegram Bot.
// Plaintext credentials (bot_token, webhook_secret, proxy_url) are stored
// exclusively in Secret Vault referenced by SecretRef.
type TelegramBotRow struct {
	ID                         string    `gorm:"column:id;primaryKey;size:64"`
	Name                       string    `gorm:"column:name;not null;size:190"`
	Enabled                    bool      `gorm:"column:enabled;not null"`
	Mode                       string    `gorm:"column:mode;not null;size:16;default:'polling'"`
	APIBaseURL                 string    `gorm:"column:api_base_url;not null;size:512;default:'https://api.telegram.org'"`
	WebhookBaseURL             string    `gorm:"column:webhook_base_url;not null;default:'';size:512"`
	ProxySummary               string    `gorm:"column:proxy_summary;not null;default:'';size:255"`
	UnauthorizedReply          bool      `gorm:"column:unauthorized_reply;not null;default:false"`
	SecretRef                  string    `gorm:"column:secret_ref;not null;default:'';size:128"`
	ConfiguredSecretFieldsJSON string    `gorm:"column:configured_secret_fields_json;type:text;not null;default:'[]'"`
	BotUserID                  int64     `gorm:"column:bot_user_id;not null;default:0"`
	BotUsername                string    `gorm:"column:bot_username;not null;default:'';size:190"`
	BotDisplayName             string    `gorm:"column:bot_display_name;not null;default:'';size:190"`
	IssuerID                   string    `gorm:"column:issuer_id;not null;default:'';size:64"`
	LastOffset                 int64     `gorm:"column:last_offset;not null;default:0"`
	CreatedAt                  time.Time `gorm:"column:created_at;not null"`
	UpdatedAt                  time.Time `gorm:"column:updated_at;not null"`
}

func (TelegramBotRow) TableName() string { return "telegram_bots" }

// TelegramBotBindingRow defines an authorized chat/group whitelist entry and
// its role + resource group boundary for a specific Telegram Bot.
type TelegramBotBindingRow struct {
	ID                 string    `gorm:"column:id;primaryKey;size:64"`
	BotID              string    `gorm:"column:bot_id;not null;size:64;index:idx_tg_bindings_bot;uniqueIndex:idx_tg_bindings_bot_chat,priority:1"`
	ChatID             string    `gorm:"column:chat_id;not null;size:64;uniqueIndex:idx_tg_bindings_bot_chat,priority:2"`
	ChatType           string    `gorm:"column:chat_type;not null;size:32;default:'private'"`
	ChatTitle          string    `gorm:"column:chat_title;not null;default:'';size:255"`
	AllowedUserIDsJSON string    `gorm:"column:allowed_user_ids_json;type:text;not null;default:'[]'"`
	Role               string    `gorm:"column:role;not null;size:32;default:'readonly'"`
	ResourceGroupsJSON string    `gorm:"column:resource_groups_json;type:text;not null;default:'[]'"`
	IssuerID           string    `gorm:"column:issuer_id;not null;default:'';size:64"`
	Enabled            bool      `gorm:"column:enabled;not null"`
	CreatedAt          time.Time `gorm:"column:created_at;not null"`
	UpdatedAt          time.Time `gorm:"column:updated_at;not null"`
}

func (TelegramBotBindingRow) TableName() string { return "telegram_bot_bindings" }

// TelegramPairingCodeRow tracks short-lived, single-use pairing codes created
// in the panel and claimed via /bind <code> in Telegram.
type TelegramPairingCodeRow struct {
	Code             string     `gorm:"column:code;primaryKey;size:32"`
	BotID            string     `gorm:"column:bot_id;not null;size:64;index:idx_tg_pairing_bot_status,priority:1"`
	IssuerID         string     `gorm:"column:issuer_id;not null;default:'';size:64"`
	Status           string     `gorm:"column:status;not null;size:32;default:'pending';index:idx_tg_pairing_bot_status,priority:2"`
	ClaimedChatID    string     `gorm:"column:claimed_chat_id;not null;default:'';size:64"`
	ClaimedChatType  string     `gorm:"column:claimed_chat_type;not null;default:'';size:32"`
	ClaimedChatTitle string     `gorm:"column:claimed_chat_title;not null;default:'';size:255"`
	ClaimedUserID    string     `gorm:"column:claimed_user_id;not null;default:'';size:64"`
	ClaimedUsername  string     `gorm:"column:claimed_username;not null;default:'';size:190"`
	ExpiresAt        time.Time  `gorm:"column:expires_at;not null;index:idx_tg_pairing_expires"`
	ClaimedAt        *time.Time `gorm:"column:claimed_at"`
	CreatedAt        time.Time  `gorm:"column:created_at;not null"`
}

func (TelegramPairingCodeRow) TableName() string { return "telegram_pairing_codes" }

// TelegramPairingClaim carries chat/user metadata recorded when a user sends
// /bind <code> in Telegram.
type TelegramPairingClaim struct {
	ChatID    string
	ChatType  string
	ChatTitle string
	UserID    string
	Username  string
}
