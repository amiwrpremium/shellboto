// Package telegram wires up the bot: one New(deps) returns a ready-to-
// Start *bot.Bot with every command and callback registered.
package telegram

import (
	"context"
	"fmt"
	"time"

	"github.com/go-telegram/bot"

	"github.com/amiwrpremium/shellboto/internal/telegram/callbacks"
	"github.com/amiwrpremium/shellboto/internal/telegram/commands"
	"github.com/amiwrpremium/shellboto/internal/telegram/deps"
)

// getMeTimeout matches go-telegram/bot's own startup getMe timeout.
const getMeTimeout = 5 * time.Second

// New constructs the underlying *bot.Bot and registers every handler.
// The default (fall-through) handler is set via bot.WithDefaultHandler so
// plain text / documents / media land on commands.DefaultHandler.
func New(token string, d *deps.Deps) (*bot.Bot, error) {
	// The library keeps getMe's usernames private, so skip its startup
	// call and make it here: the command matcher needs them for the
	// group-chat "/cmd@botname" form. Still fails fast on a bad token.
	b, err := bot.New(token,
		bot.WithDefaultHandler(commands.DefaultHandler(d)),
		bot.WithSkipGetMe(),
	)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), getMeTimeout)
	defer cancel()
	me, err := b.GetMe(ctx)
	if err != nil {
		return nil, fmt.Errorf("error call getMe, %w", err)
	}
	commands.RegisterAll(b, d, append([]string{me.Username}, me.ActiveUsernames...))
	callbacks.RegisterAll(b, d)
	return b, nil
}

// Start is a thin pass-through so callers don't need to import go-telegram
// just to start the bot.
func Start(ctx context.Context, b *bot.Bot) {
	b.Start(ctx)
}
