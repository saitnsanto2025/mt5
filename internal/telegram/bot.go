
package telegram

import (
	"fmt"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Bot wraps the Telegram bot API
type Bot struct {
	api     *tgbotapi.BotAPI
	chatID  int64
	enabled bool
}

// NewBot creates a new Telegram bot instance
func NewBot(token string, chatID int64) (*Bot, error) {
	if token == "" {
		return &Bot{enabled: false}, nil
	}

	api, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		return nil, fmt.Errorf("failed to create Telegram bot: %w", err)
	}

	return &Bot{
		api:     api,
		chatID:  chatID,
		enabled: true,
	}, nil
}

// SendMessage sends a message to the configured chat
func (b *Bot) SendMessage(text string) error {
	if !b.enabled {
		return nil
	}

	msg := tgbotapi.NewMessage(b.chatID, text)
	msg.ParseMode = "Markdown"

	_, err := b.api.Send(msg)
	if err != nil {
		return fmt.Errorf("failed to send Telegram message: %w", err)
	}

	return nil
}

// IsEnabled returns whether the bot is enabled
func (b *Bot) IsEnabled() bool {
	return b.enabled
}
