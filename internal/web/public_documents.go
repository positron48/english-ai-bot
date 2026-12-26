package web

import (
	"embed"
	"html/template"
	"net/http"

	"golang.org/x/text/language"
)

// Serve the notices without requiring JavaScript, cookies or a Linglow session.
//
//go:embed legal/*.html
var publicDocumentFS embed.FS

var documentLanguages = language.NewMatcher([]language.Tag{language.English, language.Russian, language.Spanish})

type documentLocale struct {
	Code, Privacy, Terms, Updated string
	view                          *template.Template
}

func newDocumentLocale(code, privacy, terms, updated string) documentLocale {
	return documentLocale{
		Code: code, Privacy: privacy, Terms: terms, Updated: updated,
		view: template.Must(template.ParseFS(publicDocumentFS, "legal/layout.html", "legal/"+code+".html")),
	}
}

var documentLocales = [...]documentLocale{
	newDocumentLocale("en", "Privacy Policy", "Terms of Service", "26 December 2026"),
	newDocumentLocale("ru", "Политика конфиденциальности", "Условия использования", "26 декабря 2026"),
	newDocumentLocale("es", "Política de privacidad", "Condiciones de uso", "26 de diciembre de 2026"),
}

func servePublicDocument(w http.ResponseWriter, req *http.Request) {
	_, index := language.MatchStrings(documentLanguages, req.URL.Query().Get("lang"), req.Header.Get("Accept-Language"))
	locale := documentLocales[index]
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Language", locale.Code)
	w.Header().Add("Vary", "Accept-Language")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; font-src 'self'; img-src 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	_ = locale.view.Execute(w, struct {
		documentLocale
		IsPrivacy bool
	}{locale, req.URL.Path == "/privacy"})
}
