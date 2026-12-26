package service

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
)

func TestBrowserLoginOneOwnerOneRedemption(t *testing.T) {
	s := NewBrowserLogins()
	id, secret, code, ok := s.Start()
	if !ok || len(code) != 4 || id == secret || len(BrowserLoginPrefix+id) > 64 {
		t.Fatal("invalid challenge")
	}
	if s.Decide(id, 1, "", true) {
		t.Fatal("accepted approval without opening a private chat")
	}
	for range 2 {
		if displayed, ok := s.Open(id, 1); !ok || displayed != code {
			t.Fatal("cannot reopen own prompt")
		}
	}
	if _, ok := s.Open(id, 2); ok || s.Decide(id, 2, "", true) || s.Decide(id, 2, "", false) {
		t.Fatal("allowed another Telegram account to act on this challenge")
	}
	if status, owner, name := s.Poll(secret, false); status != "pending" || owner != 0 || name != "" {
		t.Fatal("opening the link exposed a Telegram account")
	}
	if !s.Decide(id, 1, "tester", true) || s.Decide(id, 1, "", true) {
		t.Fatal("approval must be single-use")
	}
	for _, public := range []string{id, code, BrowserLoginPrefix + id} {
		if status, _, _ := s.Poll(public, false); status != "expired" {
			t.Fatal("could redeem a browser login with public data")
		}
	}
	var approved atomic.Int32
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			status, owner, name := s.Poll(secret, false)
			switch status {
			case "approved":
				if owner != 1 || name != "tester" {
					t.Error("unexpected Telegram identity")
				}
				approved.Add(1)
			case "expired":
			default:
				t.Error("unexpected terminal state")
			}
		})
	}
	group.Wait()
	if approved.Load() != 1 {
		t.Fatalf("got %d successful redemptions", approved.Load())
	}
}

func TestBrowserLoginExpiryAndCancellation(t *testing.T) {
	now := time.Now()
	s := NewBrowserLogins()
	s.now = func() time.Time { return now }
	for _, stage := range []string{"before-open", "before-approval", "before-poll", "browser-cancel", "telegram-cancel"} {
		id, secret, _, ok := s.Start()
		if !ok {
			t.Fatal("could not start")
		}
		if stage != "before-open" {
			s.Open(id, 1)
		}
		switch stage {
		case "before-poll", "browser-cancel":
			s.Decide(id, 1, "tester", true)
		case "telegram-cancel":
			if !s.Decide(id, 1, "tester", false) {
				t.Fatal("denial failed")
			}
		}
		if strings.HasSuffix(stage, "cancel") {
			if status, owner, name := s.Poll(secret, stage == "browser-cancel"); status != "cancelled" || owner != 0 || name != "" {
				t.Fatalf("%s exposed an identity", stage)
			}
		} else {
			now = now.Add(BrowserLoginTTL)
		}
		if _, ok := s.Open(id, 1); ok || s.Decide(id, 1, "tester", true) {
			t.Fatalf("%s allowed a revoked request", stage)
		}
		if status, _, _ := s.Poll(secret, false); status != "expired" {
			t.Fatalf("%s allowed sign-in", stage)
		}
	}
}

func TestBrowserLinkRequiresTheSameProfileAndBothConfirmations(t *testing.T) {
	s := NewBrowserLogins()
	if _, _, _, ok := s.StartLink(0); ok {
		t.Fatal("started linking without a profile")
	}
	id, secret, code, ok := s.StartLink(10)
	if !ok || len(BrowserLinkPrefix+id) > 64 || len(code) != 4 {
		t.Fatal("invalid link challenge")
	}
	if _, ok := s.Open(id, 22); ok {
		t.Fatal("opened a link as a sign-in")
	}
	if displayed, ok := s.OpenLink(id, 11); !ok || displayed != code {
		t.Fatal("wrong link prompt")
	}
	if _, ok := s.OpenLink(id, 22); ok || s.DecideLink(id, 22, "other", true) || s.Decide(id, 11, "owner", true) {
		t.Fatal("another chat or a sign-in callback approved the link")
	}
	if status, tg, name := s.PollLink(secret, 10, 11, false); status != "pending" || tg != 0 || name != "" {
		t.Fatal("revealed a Telegram identity before approval")
	}
	if !s.DecideLink(id, 11, "owner", true) {
		t.Fatal("chat approval failed")
	}
	for _, cancel := range []bool{false, true} {
		if status, tg, _ := s.Poll(secret, cancel); status != "expired" || tg != 0 {
			t.Fatal("public sign-in could redeem or cancel a link")
		}
		for _, other := range []int64{0, 20} {
			if status, tg, _ := s.PollLink(secret, other, 11, cancel); status != "expired" || tg != 0 {
				t.Fatal("another profile could redeem or cancel a link")
			}
		}
	}
	// Even a matching ID on the very first poll cannot skip the preview.
	for _, confirm := range []int64{11, 0, 99} {
		if status, tg, name := s.PollLink(secret, 10, confirm, false); status != "confirm" || tg != 11 || name != "owner" {
			t.Fatal("expected a separate browser confirmation")
		}
	}
	var winners atomic.Int32
	var group sync.WaitGroup
	for range 10 {
		group.Go(func() {
			status, tg, name := s.PollLink(secret, 10, 11, false)
			if status == "approved" && tg == 11 && name == "owner" {
				winners.Add(1)
			} else if status != "expired" {
				t.Error("unexpected link result")
			}
		})
	}
	group.Wait()
	if winners.Load() != 1 {
		t.Fatal("the link was not consumed exactly once")
	}

	id, secret, _, _ = s.Start()
	if _, ok := s.OpenLink(id, 11); ok {
		t.Fatal("opened a sign-in as a link")
	}
	s.Open(id, 11)
	if s.DecideLink(id, 11, "", true) || !s.Decide(id, 11, "", true) {
		t.Fatal("wrong callback accepted")
	}
	for _, cancel := range []bool{true, false} {
		if status, _, _ := s.PollLink(secret, 10, 11, cancel); status != "expired" {
			t.Fatal("profile could redeem or cancel sign-in")
		}
	}
	if status, _, _ := s.Poll(secret, false); status != "approved" {
		t.Fatal("linking consumed the sign-in")
	}
}

func TestBrowserLinkExpiryAndCancellation(t *testing.T) {
	now := time.Now()
	s := NewBrowserLogins()
	s.now = func() time.Time { return now }
	for _, cancel := range []bool{true, false} {
		id, secret, _, _ := s.StartLink(1)
		s.OpenLink(id, 11)
		s.DecideLink(id, 11, "", true)
		s.PollLink(secret, 1, 0, false)
		if cancel {
			if status, tg, _ := s.PollLink(secret, 1, 11, true); status != "cancelled" || tg != 0 {
				t.Fatal("could not revoke a chat approval")
			}
		} else {
			now = now.Add(BrowserLoginTTL)
		}
		if status, _, _ := s.PollLink(secret, 1, 11, false); status != "expired" {
			t.Fatal("expired or cancelled link remained active")
		}
	}
}

func TestBrowserLoginMiniAppButton(t *testing.T) {
	client := &mockTelegramClient{}
	s := NewBotCommandService(newTestBot(client), nil, zap.NewNop(), "", "", "")
	m := commandMessage("/start")
	m.From.LanguageCode = "es-ES"
	m.Chat.Type = "private"
	m.Chat.ID = m.From.ID
	start := func() string {
		s.HandleUpdate(tgbotapi.Update{Message: m})
		return client.lastParams.Get("reply_markup")
	}
	s.SetMiniAppURL("http://example.test")
	if start() != "" {
		t.Fatal("insecure Mini App URL")
	}
	s.SetMiniAppURL("https://linglow.example.test/")
	if markup := start(); !strings.Contains(markup, "Abrir Linglow") ||
		!strings.Contains(markup, `"web_app":{"url":"https://linglow.example.test/app/"}`) {
		t.Fatal("expected a localized Mini App launch button")
	}
	m.Chat.Type = "group"
	if start() != "" {
		t.Fatal("group chat received private login button")
	}
}
