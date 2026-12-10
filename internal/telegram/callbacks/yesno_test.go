package callbacks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-telegram/bot"
	tgm "github.com/go-telegram/bot/models"

	dbm "github.com/amiwrpremium/shellboto/internal/db/models"
	"github.com/amiwrpremium/shellboto/internal/telegram/deps"
	"github.com/amiwrpremium/shellboto/internal/telegram/flows"
	"github.com/amiwrpremium/shellboto/internal/telegram/keyboards"
	ns "github.com/amiwrpremium/shellboto/internal/telegram/namespaces"
)

const testUID int64 = 42

// apiRecorder is a fake Bot API that records each method call and the
// "text" field it was sent with.
type apiRecorder struct {
	mu    sync.Mutex
	calls []string // "method: text"
}

func (r *apiRecorder) answers() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, c := range r.calls {
		if t, ok := strings.CutPrefix(c, "answerCallbackQuery: "); ok {
			out = append(out, t)
		}
	}
	return out
}

func newFakeBot(t *testing.T) (*bot.Bot, *apiRecorder) {
	t.Helper()
	rec := &apiRecorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(1 << 20)
		method := path.Base(r.URL.Path)
		rec.mu.Lock()
		rec.calls = append(rec.calls, method+": "+r.FormValue("text"))
		rec.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if method == "answerCallbackQuery" {
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":7,"date":0,"chat":{"id":42,"type":"private"}}}`))
	}))
	t.Cleanup(srv.Close)
	b, err := bot.New("123456:test-token", bot.WithSkipGetMe(), bot.WithServerURL(srv.URL))
	if err != nil {
		t.Fatalf("bot.New: %v", err)
	}
	return b, rec
}

func tap(data string) *tgm.CallbackQuery {
	return &tgm.CallbackQuery{
		ID:   "cb",
		From: tgm.User{ID: testUID},
		Data: data,
		Message: tgm.MaybeInaccessibleMessage{
			Type:    tgm.MaybeInaccessibleMessageTypeMessage,
			Message: &tgm.Message{ID: 7, Chat: tgm.Chat{ID: testUID}},
		},
	}
}

func buttons(kb *tgm.InlineKeyboardMarkup) (yes, no string) {
	row := kb.InlineKeyboard[0]
	return row[0].CallbackData, row[1].CallbackData
}

func TestYesNoTokenizedCarriesTokenOnBothButtons(t *testing.T) {
	yes, no := buttons(keyboards.YesNoTokenized(ns.Danger, ns.Yes, ns.No, "tok123"))
	if yes != "dc:y:tok123" {
		t.Errorf("yes = %q, want dc:y:tok123", yes)
	}
	if no != "dc:n:tok123" {
		t.Errorf("no = %q, want dc:n:tok123", no)
	}
}

// TestDangerNoButtonCancels feeds the danger card's real No button into
// HandleDanger. It used to answer "bad callback" and leave the command
// pending.
func TestDangerNoButtonCancels(t *testing.T) {
	d := &deps.Deps{Confirm: flows.NewConfirmStore(time.Minute)}
	tok := d.Confirm.Stash(testUID, "rm -rf /tmp/x")
	_, no := buttons(keyboards.YesNoTokenized(ns.Danger, ns.Yes, ns.No, tok))

	b, rec := newFakeBot(t)
	HandleDanger(d)(context.Background(), b, tap(no), &dbm.User{TelegramID: testUID})

	if got := rec.answers(); len(got) != 1 || got[0] != "canceled" {
		t.Fatalf("answers = %q, want [canceled]", got)
	}
	if _, res := d.Confirm.Claim(testUID, tok); res != flows.ClaimUnknown {
		t.Errorf("token still pending after No (claim result %v)", res)
	}
}

// TestAddUserNoButtonCancels does the same for the /adduser summary card.
func TestAddUserNoButtonCancels(t *testing.T) {
	d := &deps.Deps{AddUser: flows.NewAddUserFlows(time.Minute)}
	tok := startConfirmStep(d, "tokA")
	_, no := buttons(keyboards.YesNoTokenized(ns.AddUser, ns.Yes, ns.No, tok))

	b, rec := newFakeBot(t)
	HandleAddUser(d)(context.Background(), b, tap(no), &dbm.User{TelegramID: testUID, Role: dbm.RoleAdmin})

	if got := rec.answers(); len(got) != 1 || got[0] != "canceled" {
		t.Fatalf("answers = %q, want [canceled]", got)
	}
	if d.AddUser.Current(testUID) != nil {
		t.Error("adduser flow still active after No")
	}
}

// TestAddUserStaleNoKeepsNewerFlow: No on an older card must not cancel
// the wizard the admin has since restarted. That's why No carries the
// token rather than being a bare "au:n".
func TestAddUserStaleNoKeepsNewerFlow(t *testing.T) {
	d := &deps.Deps{AddUser: flows.NewAddUserFlows(time.Minute)}
	startConfirmStep(d, "current")
	_, staleNo := buttons(keyboards.YesNoTokenized(ns.AddUser, ns.Yes, ns.No, "stale"))

	b, rec := newFakeBot(t)
	HandleAddUser(d)(context.Background(), b, tap(staleNo), &dbm.User{TelegramID: testUID, Role: dbm.RoleAdmin})

	if got := rec.answers(); len(got) != 1 || got[0] != "flow expired" {
		t.Fatalf("answers = %q, want [flow expired]", got)
	}
	if d.AddUser.Current(testUID) == nil {
		t.Error("stale No canceled the newer flow")
	}
}

func startConfirmStep(d *deps.Deps, tok string) string {
	d.AddUser.Start(testUID)
	d.AddUser.Advance(testUID, func(f *flows.AddUserFlow) {
		f.Step = flows.StepAwaitConfirm
		f.TargetID = 1001
		f.Name = "Test User"
		f.Token = tok
	})
	return tok
}
