package commands

import (
	"context"
	"regexp"
	"testing"

	"github.com/go-telegram/bot"
	tgm "github.com/go-telegram/bot/models"

	"github.com/amiwrpremium/shellboto/internal/telegram/deps"
)

const testBotUsername = "ShellBotoTestBot"

// botCommandPrefix mirrors how Telegram marks a leading bot_command
// entity: '/' then [A-Za-z0-9_]+, plus "@username" (3+ such chars) when
// present. Anything else (e.g. '-') ends the entity.
var botCommandPrefix = regexp.MustCompile(`^/[A-Za-z0-9_]+(@[A-Za-z0-9_]{3,})?`)

// textUpdate builds a private-chat message update the way Telegram
// delivers it, including the bot_command entity for a leading command.
func textUpdate(text string) *tgm.Update {
	msg := &tgm.Message{
		ID:   1,
		From: &tgm.User{ID: 42},
		Chat: tgm.Chat{ID: 42, Type: tgm.ChatTypePrivate},
		Text: text,
	}
	if loc := botCommandPrefix.FindStringIndex(text); loc != nil {
		msg.Entities = []tgm.MessageEntity{{
			Type:   tgm.MessageEntityTypeBotCommand,
			Offset: 0,
			Length: loc[1],
		}}
	}
	return &tgm.Update{ID: 1, Message: msg}
}

// newRoutingBot registers the real command table on a real *bot.Bot and
// returns a func that dispatches an update through the library and
// reports which handler ran: a command name, or "default".
func newRoutingBot(t *testing.T, botUsernames ...string) func(*tgm.Update) string {
	t.Helper()
	var got string
	b, err := bot.New("123456:test-token",
		bot.WithSkipGetMe(),
		bot.WithNotAsyncHandlers(),
		bot.WithDefaultHandler(func(context.Context, *bot.Bot, *tgm.Update) { got = "default" }),
	)
	if err != nil {
		t.Fatalf("bot.New: %v", err)
	}
	// Handler factories only build closures, so empty Deps is fine; the
	// handlers themselves are replaced by recorders.
	register(b, botUsernames, commandTable(&deps.Deps{}), func(c command) bot.HandlerFunc {
		return func(context.Context, *bot.Bot, *tgm.Update) { got = c.name }
	})
	return func(u *tgm.Update) string {
		got = ""
		b.ProcessUpdate(context.Background(), u)
		return got
	}
}

// TestCommandNamesAreValidTelegramCommands guards against names Telegram
// can't deliver as one bot_command (e.g. the old "/audit-out").
func TestCommandNamesAreValidTelegramCommands(t *testing.T) {
	valid := regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
	seen := map[string]bool{}
	for _, c := range commandTable(&deps.Deps{}) {
		if !valid.MatchString(c.name) {
			t.Errorf("command %q: Telegram commands must match %s", c.name, valid)
		}
		if seen[c.name] {
			t.Errorf("command %q registered twice", c.name)
		}
		seen[c.name] = true
		if c.handler == nil {
			t.Errorf("command %q has no handler", c.name)
		}
	}
}

// TestEveryCommandRoutesToItsHandler is the regression test for every
// /command falling through to the shell: each registered name, sent the
// way Telegram sends it, must reach its own handler.
func TestEveryCommandRoutesToItsHandler(t *testing.T) {
	dispatch := newRoutingBot(t, testBotUsername)
	for _, c := range commandTable(&deps.Deps{}) {
		for _, text := range []string{
			"/" + c.name,
			"/" + c.name + " some args",
			"/" + c.name + "@" + testBotUsername,
			"/" + c.name + "@shellbototestbot 5", // usernames are case-insensitive
		} {
			if got := dispatch(textUpdate(text)); got != c.name {
				t.Errorf("%q routed to %q, want %q", text, got, c.name)
			}
		}
	}
}

func TestCommandRoutingEdgeCases(t *testing.T) {
	dispatch := newRoutingBot(t, testBotUsername)
	cases := []struct {
		text string
		want string
	}{
		{"/get /etc/hosts", "get"},
		{"/audit 50", "audit"},
		{"/auditme", "auditme"}, // not swallowed by /audit
		{"/audit_out 12", "audit_out"},
		{"/audit_verify", "audit_verify"},

		// Shell text that merely contains or resembles a command.
		{"ls -la", "default"},
		{"echo /kill", "default"},
		{"/killall bash", "default"},
		{"/usr/bin/env", "default"},
		{"/start/x", "default"},

		// Old hyphenated names: Telegram's entity is just "/audit", which
		// must not trigger /audit.
		{"/audit-out 12", "default"},
		{"/audit-verify", "default"},

		// Addressed to a different bot in a group chat.
		{"/status@some_other_bot", "default"},
	}
	for _, tc := range cases {
		if got := dispatch(textUpdate(tc.text)); got != tc.want {
			t.Errorf("%q routed to %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestCommandRoutingNonTextUpdates(t *testing.T) {
	dispatch := newRoutingBot(t, testBotUsername)
	if got := dispatch(&tgm.Update{ID: 1}); got != "default" {
		t.Errorf("empty update routed to %q, want default", got)
	}
	edited := &tgm.Update{ID: 2, EditedMessage: textUpdate("/kill").Message}
	if got := dispatch(edited); got != "default" {
		t.Errorf("edited /kill routed to %q, want default", got)
	}
}

func TestMatchCommandActiveUsernames(t *testing.T) {
	m := MatchCommand("status", testBotUsername, "shellboto_alias")
	for _, text := range []string{"/status@" + testBotUsername, "/status@Shellboto_Alias"} {
		if !m(textUpdate(text)) {
			t.Errorf("%q should match", text)
		}
	}
	if m(textUpdate("/status@someone_else")) {
		t.Error("/status@someone_else must not match")
	}
}

func TestMatchCommandWithoutBotUsername(t *testing.T) {
	m := MatchCommand("status")
	if !m(textUpdate("/status")) {
		t.Error("/status should match")
	}
	if m(textUpdate("/status@anybot")) {
		t.Error("/status@anybot must not match when our username is unknown")
	}
}
