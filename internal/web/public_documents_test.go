package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicDocuments(t *testing.T) {
	r := newTestRouter(t)
	r.setupWebappRoutes()
	for _, tc := range []struct{ path, accept, lang, title, other string }{
		{"/privacy", "", "en", "Privacy Policy", "/terms"},
		{"/terms", "en-US", "en", "Terms of Service", "/privacy"},
		{"/privacy", "es-MX, en;q=0.8", "es", "Política de privacidad", "/terms"},
		{"/terms?lang=es", "en", "es", "Condiciones de uso", "/privacy"},
		{"/privacy?lang=ru", "es", "ru", "Политика конфиденциальности", "/terms"},
		{"/terms", "ru-RU", "ru", "Условия использования", "/privacy"},
		{"/privacy?lang=%3Cscript%3E", "it", "en", "Privacy Policy", "/terms"},
	} {
		t.Run(tc.path+"_"+tc.lang, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Header.Set("Accept-Language", tc.accept)
			w := httptest.NewRecorder()
			r.mux.ServeHTTP(w, req)
			h := w.Header()
			if w.Code != 200 || h.Get("Content-Language") != tc.lang || h.Get("Vary") != "Accept-Language" ||
				!strings.HasPrefix(h.Get("Content-Type"), "text/html") || h.Get("Set-Cookie") != "" {
				t.Fatalf("status %d, headers %v", w.Code, h)
			}
			body := w.Body.String()
			for _, fragment := range []string{"<html lang=\"" + tc.lang + "\">", "<h1>" + tc.title + "</h1>", "Filatov Anton",
				"mailto:", "Linglow", tc.other + "?lang=" + tc.lang, "</html>"} {
				if !strings.Contains(body, fragment) {
					t.Errorf("missing %q", fragment)
				}
			}
			if strings.Contains(body, "<script") || strings.Contains(body, "ZgotmplZ") {
				t.Error("unsafe or malformed HTML")
			}
			if strings.HasPrefix(tc.path, "/privacy") {
				for _, provider := range []string{"Google", "Polza", "Telegram", "OpenRouter", "https://myaccount.google.com/connections", "https://developers.google.com/terms/api-services-user-data-policy"} {
					if !strings.Contains(body, provider) {
						t.Errorf("missing disclosure %s", provider)
					}
				}
			}
		})
	}
}
