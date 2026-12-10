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

// RegisterAll wires every /command to the given bot.Bot. botUsernames are
// the bot's own usernames (from getMe: the primary one plus any active
// ones) so the group-chat form "/status@<username>" routes too. Each
// handler is wrapped with middleware.WrapText for auth + row-touching.
func RegisterAll(b *bot.Bot, d *deps.Deps, botUsernames []string) {
	register(b, botUsernames, commandTable(d), func(c command) bot.HandlerFunc {
		return middleware.WrapText(d, c.handler)
	})
}

// register is RegisterAll with the handler wrapping injected, so tests can
// drive the real table through the library's dispatcher.
func register(b *bot.Bot, botUsernames []string, cmds []command, wrap func(command) bot.HandlerFunc) {
	for _, c := range cmds {
		b.RegisterHandlerMatchFunc(MatchCommand(c.name, botUsernames...), wrap(c))
	}
}

// MatchCommand matches a message whose first word is exactly "/name", or
// "/name@<username>" for one of botUsernames (compared case-insensitively).
// Anything else falls through to the default handler, i.e. runs as shell
// text: "echo /kill", "/killall", "/usr/bin/env", "/status@some_other_bot".
//
// The library's MatchTypeCommand / MatchTypeCommandStartOnly aren't used.
// They compare the command without its leading '/' (so the old "/start"
// patterns never matched), and MatchTypeCommand also fires on a command
// anywhere in the message. Both read the bot_command entity, which
// Telegram ends at the first character outside [A-Za-z0-9_], so
// "/audit-out 5" carries a "/audit" entity and would run /audit. Matching
// on the whole first word avoids that.
func MatchCommand(name string, botUsernames ...string) bot.MatchFunc {
	return func(u *tgm.Update) bool {
		if u == nil || u.Message == nil {
			return false
		}
		got, to, _, ok := common.SplitCommand(u.Message.Text)
		if !ok || got != name {
			return false
		}
		if to == "" {
			return true
		}
		for _, un := range botUsernames {
			if un != "" && strings.EqualFold(to, un) {
				return true
			}
		}
		return false
	}
}
