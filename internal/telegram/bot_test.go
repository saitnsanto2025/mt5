
package telegram

import (
	"testing"
)

func TestNewBot(t *testing.T) {
	// Test with empty token
	bot, err := NewBot("", 0)
	if err != nil {
		t.Fatalf("expected no error for empty token, got %v", err)
	}
	if bot.enabled {
		t.Fatal("expected bot to be disabled for empty token")
	}

	// Test with dummy token (will fail to create a real bot, but we can check the error)
	_, err = NewBot("dummy_token", 12345)
	if err == nil {
		t.Fatal("expected an error for a dummy token")
	}
}
