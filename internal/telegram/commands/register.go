package commands

import (
	"strings"

	"github.com/go-telegram/bot"
	tgm "github.com/go-telegram/bot/models"

	"github.com/amiwrpremium/shellboto/internal/telegram/common"
	"github.com/amiwrpremium/shellboto/internal/telegram/deps"
	"github.com/amiwrpremium/shellboto/internal/telegram/middleware"
)

// command pairs a slash-command name with its handler. name is the text
// after the '/': 1–32 characters of [a-z0-9_]. That is all BotFather /
// setMyCommands accept, and Telegram ends a bot_command entity at the
// first character outside that set, so a hyphenated name can't work.
type command struct {
	name    string
	handler middleware.TextHandler
}

// commandTable lists every slash command the bot answers to.
func commandTable(d *deps.Deps) []command {
	return []command{
		{"start", HandleStart(d)},
		{"help", HandleHelp(d)},
		{"cancel", HandleCancel(d)},
		{"kill", HandleKill(d)},
		{"status", HandleStatus(d)},
		{"reset", HandleReset(d)},
		{"get", HandleGet(d)},
		{"adduser", HandleAddUser(d)},
		{"deluser", HandleDelUser(d)},
		{"promote", HandlePromote(d)},
		{"demote", HandleDemote(d)},
		{"audit", HandleAudit(d)},
		{"auditme", HandleAuditMe(d)},
		{"audit_out", HandleAuditOut(d)},
		{"audit_verify", HandleAuditVerify(d)},
		{"users", HandleUsers(d)},
	}
}

// RegisterAll wires every /command to the given bot.Bot. botUsername is
// the bot's own @username (from getMe) so the group-chat form
// "/status@<botUsername>" routes too. Each handler is wrapped with
// middleware.WrapText for auth + row-touching.
func RegisterAll(b *bot.Bot, d *deps.Deps, botUsername string) {
	register(b, botUsername, commandTable(d), func(c command) bot.HandlerFunc {
		return middleware.WrapText(d, c.handler)
	})
}

// register is RegisterAll with the handler wrapping injected, so tests can
// drive the real table through the library's dispatcher.
func register(b *bot.Bot, botUsername string, cmds []command, wrap func(command) bot.HandlerFunc) {
	for _, c := range cmds {
		b.RegisterHandlerMatchFunc(MatchCommand(c.name, botUsername), wrap(c))
	}
}

// MatchCommand matches a message whose first word is exactly "/name", or
// "/name@<botUsername>" (username compared case-insensitively). Anything
// else falls through to the default handler, i.e. runs as shell text:
// "echo /kill", "/killall", "/usr/bin/env", "/status@some_other_bot".
//
// bot.MatchTypeCommand isn't used because it compares the entity text
// without its leading '/' (so a "/start" pattern never matched), matches a
// command anywhere in the message, and keeps any "@botname" suffix.
// Matching on the first word rather than the bot_command entity also stops
// "/audit-out 5" (whose entity is just "/audit") from running /audit.
func MatchCommand(name, botUsername string) bot.MatchFunc {
	return func(u *tgm.Update) bool {
		if u == nil || u.Message == nil {
			return false
		}
		got, to, _, ok := common.SplitCommand(u.Message.Text)
		if !ok || got != name {
			return false
		}
		return to == "" || (botUsername != "" && strings.EqualFold(to, botUsername))
	}
}
