package bot

import (
	"net/url"
	"strings"

	"tgbot-skeleton/internal/i18n"
	"tgbot-skeleton/internal/service"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const (
	browserLoginCallback = "login:"
	browserLinkCallback  = "link:"
)

func privateLoginChat(user *tgbotapi.User, message *tgbotapi.Message) bool {
	return user != nil && user.ID > 0 && !user.IsBot && message != nil && message.Chat != nil &&
		message.Chat.IsPrivate() && message.Chat.ID == user.ID
}

// Handle login updates before ordinary message logging or AI processing.
func (h *Handler) handleBrowserLogin(update tgbotapi.Update) bool {
	if q := update.CallbackQuery; q != nil {
		if !strings.HasPrefix(q.Data, browserLoginCallback) && !strings.HasPrefix(q.Data, browserLinkCallback) {
			return false
		}
		if h.browserLogins != nil && privateLoginChat(q.From, q.Message) &&
			q.Message.From != nil && q.Message.From.ID == h.bot.Self.ID {
			h.decideBrowserLogin(q)
		}
		return true
	}

	m := update.Message
	if m == nil || !m.IsCommand() || m.Command() != "start" {
		return false
	}
	arg := m.CommandArguments()
	link := strings.HasPrefix(arg, service.BrowserLinkPrefix)
	if !link && !strings.HasPrefix(arg, service.BrowserLoginPrefix) {
		return false
	}
	if h.browserLogins == nil || !privateLoginChat(m.From, m) {
		return true
	}
	lang := i18n.TelegramLanguage(m.From.LanguageCode)
	prefix, callback, key := service.BrowserLoginPrefix, browserLoginCallback, "browserLogin."
	open := h.browserLogins.Open
	if link {
		prefix, callback, key = service.BrowserLinkPrefix, browserLinkCallback, "browserLink."
		open = h.browserLogins.OpenLink
	}
	id := strings.TrimPrefix(arg, prefix)
	code, ok := open(id, m.From.ID)
	if !ok {
		h.sendMessage(m.Chat.ID, i18n.T(lang, key+"expired"))
		return true
	}
	site := "Linglow"
	if parsed, err := url.Parse(h.config.WebApp.PublicURL); err == nil && parsed.Host != "" {
		site = parsed.Host
	}
	text := strings.NewReplacer("{code}", code, "{site}", site).Replace(i18n.T(lang, key+"prompt"))
	msg := tgbotapi.NewMessage(m.Chat.ID, text)
	msg.DisableWebPagePreview = true
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData(i18n.T(lang, key+"approve"), callback+"yes:"+id),
		tgbotapi.NewInlineKeyboardButtonData(i18n.T(lang, "browserLogin.cancel"), callback+"no:"+id),
	))
	if _, err := h.bot.Send(msg); err != nil {
		h.logger.Warn("failed to send browser login prompt")
	}
	return true
}

func (h *Handler) decideBrowserLogin(q *tgbotapi.CallbackQuery) {
	lang := i18n.TelegramLanguage(q.From.LanguageCode)
	callback, key := browserLoginCallback, "browserLogin."
	decide := h.browserLogins.Decide
	if strings.HasPrefix(q.Data, browserLinkCallback) {
		callback, key = browserLinkCallback, "browserLink."
		decide = h.browserLogins.DecideLink
	}
	decision, id, ok := strings.Cut(strings.TrimPrefix(q.Data, callback), ":")
	approve := decision == "yes"
	if !ok || (!approve && decision != "no") ||
		!decide(id, q.From.ID, q.From.UserName, approve) {
		_, _ = h.bot.Request(tgbotapi.NewCallback(q.ID, i18n.T(lang, key+"expired")))
		return
	}
	_, _ = h.bot.Request(tgbotapi.NewCallback(q.ID, ""))
	result := key + "cancelled"
	if approve {
		result = key + "approved"
	}
	edit := tgbotapi.NewEditMessageText(q.Message.Chat.ID, q.Message.MessageID, i18n.T(lang, result))
	if _, err := h.bot.Send(edit); err != nil {
		h.logger.Warn("failed to update browser login prompt")
		h.sendMessage(q.Message.Chat.ID, edit.Text)
	}
}
