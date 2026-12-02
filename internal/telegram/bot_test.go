package telegram

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"onsim/internal/app"
	"onsim/internal/auth"
	"onsim/internal/domain"
	"onsim/internal/filter"
	"onsim/internal/modem"
	"onsim/internal/store"
)

type testContacts struct{ modem.Controller }

func (m testContacts) LookupContactNames(_ context.Context, route modem.Route, numbers []string) (map[string]string, error) {
	if route.GatewayID == "test-phone" {
		return map[string]string{"+12025550123": "Erfan"}, nil
	}
	return nil, nil
}

func TestStartHelpAndCallConversation(t *testing.T) {
	var mu sync.Mutex
	var requests []map[string]any
	var nextMessageID int64
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		payload["_method"] = strings.TrimPrefix(r.URL.Path, "/bottest/")
		mu.Lock()
		requests = append(requests, payload)
		nextMessageID++
		id := nextMessageID
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"message_id": id}})
	}))
	defer api.Close()

	state, err := store.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	settings := state.Settings()
	settings.TelegramEnabled, settings.TelegramToken, settings.TelegramChatID = true, "test", 42
	if _, err = state.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	controller := modem.New("mock", "", "", "", log)
	service := app.New(state, testContacts{controller}, filter.New(state), log)
	bot := New(state, service, auth.New(state.DB(), time.Hour), "https://onsim.local", log)
	bot.apiBase = api.URL + "/bot"

	bot.handleUpdate(context.Background(), settings, update{Message: &message{Chat: chat{ID: 42}, Text: "/start"}})
	bot.handleUpdate(context.Background(), settings, update{Message: &message{Chat: chat{ID: 42}, Text: "/help"}})
	bot.handleUpdate(context.Background(), settings, update{Message: &message{Chat: chat{ID: 42}, Text: "/call"}})

	bot.mu.Lock()
	if len(bot.replies) != 1 {
		t.Fatalf("/call did not create a force-reply prompt: %#v", bot.replies)
	}
	var replyMessageID int64
	for id := range bot.replies {
		replyMessageID = id
	}
	bot.mu.Unlock()
	bot.handleUpdate(context.Background(), settings, update{Message: &message{
		Chat: chat{ID: 42}, Text: "13800138000",
		ReplyTo: &message{MessageID: replyMessageID},
	}})
	bot.mu.Lock()
	if len(bot.pending) != 1 {
		t.Fatalf("number reply did not create confirmation: %#v", bot.pending)
	}
	var confirmationID string
	for id := range bot.pending {
		confirmationID = id
	}
	bot.mu.Unlock()
	bot.handleUpdate(context.Background(), settings, update{Callback: &callback{
		ID: "callback-1", Data: "confirm:" + confirmationID,
		Message: message{Chat: chat{ID: 42}},
	}})
	if call := state.ActiveCall(); call == nil || call.Number != "+8613800138000" || call.Direction != domain.Outgoing {
		t.Fatalf("confirmed Telegram call was not dialed: %#v", call)
	}

	bot.IncomingSMS(&domain.Message{ID: "sms", GatewayID: "test-phone", Number: "+12025550123", Body: "test"})
	incoming := &domain.Call{
		ID: "incoming", GatewayID: "test-phone", Number: "+12025550123",
		State: domain.CallIncoming, StartedAt: time.Now(),
	}
	var caller string
	bot.upsertCallNotification(incoming, &caller)
	incoming.State = domain.CallEnded
	bot.CallEnded(incoming)

	mu.Lock()
	defer mu.Unlock()
	if len(requests) < 6 {
		t.Fatalf("too few Telegram API requests: %d", len(requests))
	}
	if markup, ok := requests[0]["reply_markup"].(map[string]any); !ok || markup["keyboard"] == nil {
		t.Fatalf("/start missing persistent preset keyboard: %#v", requests[0])
	}
	foundHelp, foundPrompt, foundConfirm, foundCallLink := false, false, false, false
	for _, request := range requests {
		text, _ := request["text"].(string)
		foundHelp = foundHelp || strings.Contains(text, "/call [number]")
		foundPrompt = foundPrompt || strings.Contains(text, "Enter the number to call")
		foundConfirm = foundConfirm || strings.Contains(text, "Confirm: Call")
		if strings.Contains(text, "Tap below to open the call page") {
			markup, _ := request["reply_markup"].(map[string]any)
			raw, _ := json.Marshal(markup)
			foundCallLink = strings.Contains(string(raw), "https://onsim.local/t/call/")
		}
	}
	if !foundHelp || !foundPrompt || !foundConfirm || !foundCallLink {
		t.Fatalf("missing Telegram workflow responses: help=%v prompt=%v confirm=%v callLink=%v", foundHelp, foundPrompt, foundConfirm, foundCallLink)
	}
	for i, want := range []struct{ method, text string }{
		{"sendMessage", "📩 New text message\nFrom: Erfan\n\ntest"},
		{"sendMessage", "📞 Incoming call\nErfan\nDuration:"},
		{"editMessageText", "📞 Call ended\nErfan\nDuration:"},
	} {
		request := requests[len(requests)-3+i]
		text, _ := request["text"].(string)
		if request["_method"] != want.method || !strings.HasPrefix(text, want.text) {
			t.Errorf("missing contact name in %s notification: %q", want.method, text)
		}
	}
}
