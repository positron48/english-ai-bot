package web

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"go.uber.org/zap"
)

// webappFS is initialized in webapp_static.go from webapp package (embed.FS implements fs.FS)
var webappFS fs.FS

// setupWebappRoutes configures routes for serving the embedded webapp
func (r *Router) setupWebappRoutes() {
	r.mux.HandleFunc("GET /privacy", servePublicDocument)
	r.mux.HandleFunc("GET /terms", servePublicDocument)
	r.mux.HandleFunc("/app/manifest.webmanifest", r.handleWebAppManifest)
	r.mux.HandleFunc("/.well-known/assetlinks.json", r.handleAndroidAssetLinks)

	// Check if webappFS is empty (test mode) - in dev mode, Vite serves static files
	// Try to read index.html to check if files are embedded
	_, err := fs.ReadFile(webappFS, "dist/index.html")
	if err != nil {
		r.logger.Info("webapp files not embedded (test/dev mode) - proxying static requests to Vite dev server")
		r.setupDevProxy()
		return
	}

	// Get the embedded filesystem, stripping the dist prefix
	webappRoot, _ := fs.Sub(webappFS, "dist")

	fileServer := http.FileServer(http.FS(webappRoot))

	r.mux.HandleFunc("/sw.js", func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		data, err := fs.ReadFile(webappRoot, "sw.js")
		if err != nil {
			r.logger.Error("failed to read service worker", zap.Error(err))
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Service-Worker-Allowed", "/")
		_, _ = w.Write(data)
	})

	// Serve static assets (JS, CSS, images, etc.)
	// Strip /app prefix before serving files
	// This must be registered before the general /app/ handler to ensure assets are served correctly
	r.mux.Handle("/app/assets/", http.StripPrefix("/app", fileServer))
	r.mux.Handle("/app/icons/", http.StripPrefix("/app", fileServer))

	// Serve other static files (favicon, robots.txt, etc.)
	r.mux.HandleFunc("/app/", func(w http.ResponseWriter, req *http.Request) {
		path := req.URL.Path

		// If it's a request for a real static file, try to serve it.
		// IMPORTANT: we can't treat "any dot in URL" as a file extension,
		// because our SPA route params can contain dots (e.g. sectionId "en.grammar.first_sentences").
		if hasStaticAssetExtension(path) && path != "/app/" {
			// Minimal runtime images need not have an OS MIME database.
			switch strings.ToLower(filepath.Ext(path)) {
			case ".mp4":
				w.Header().Set("Content-Type", "video/mp4")
			case ".mp3":
				w.Header().Set("Content-Type", "audio/mpeg")
			case ".vtt":
				w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
			}
			// Strip /app prefix before serving
			http.StripPrefix("/app", fileServer).ServeHTTP(w, req)
			return
		}

		// Otherwise, serve the SPA entry: admin subtree gets admin.html,
		// everything else index.html. Must match the Vite dev fallback.
		entry := "index.html"
		if path == "/app/admin" || strings.HasPrefix(path, "/app/admin/") {
			entry = "admin.html"
		}
		indexData, err := fs.ReadFile(webappRoot, entry)
		if err != nil {
			r.logger.Error("failed to read SPA entry", zap.String("entry", entry), zap.Error(err))
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}

		serveAppEntry(w, indexData)
	})

	// Root /app path - serve index.html
	r.mux.HandleFunc("/app", func(w http.ResponseWriter, req *http.Request) {
		indexData, err := fs.ReadFile(webappRoot, "index.html")
		if err != nil {
			r.logger.Error("failed to read index.html", zap.Error(err))
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}

		serveAppEntry(w, indexData)
	})
}

func serveAppEntry(w http.ResponseWriter, data []byte) {
	// Permit the Telegram Web Mini App while preventing unrelated sites
	// from framing sign-in or account controls.
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'self' https://web.telegram.org https://*.telegram.org")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(data)
}

func (r *Router) handleWebAppManifest(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := "Qantrix English"
	shortName := "English"
	color := "#f5f5f5"
	icons := []map[string]string{{"src": "/app/icons/english-512.png", "sizes": "512x512", "type": "image/png"}}
	// Unified Linglow still has a default target language. Its install identity
	// is shared by all courses, unlike the two legacy single-course hosts.
	if r.config.Training.MultiCourse || strings.EqualFold(r.config.Learning.AppCode, "linglow") {
		name, shortName = "Linglow", "Linglow"
		color = "#F8F1E4"
		icons = []map[string]string{
			{"src": "/app/icons/linglow-512.png", "sizes": "512x512", "type": "image/png"},
			{"src": "/app/icons/linglow-192.png", "sizes": "192x192", "type": "image/png"},
		}
	} else if strings.EqualFold(r.config.Learning.AppCode, "spanish") || strings.EqualFold(r.config.Learning.TargetLang, "es") {
		name = "Qantrix Spanish"
		shortName = "Spanish"
		icons[0]["src"] = "/app/icons/spanish-512.png"
	}
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"name":             name,
		"short_name":       shortName,
		"start_url":        "/app/",
		"scope":            "/",
		"display":          "standalone",
		"orientation":      "portrait",
		"theme_color":      color,
		"background_color": color,
		"icons":            icons,
	})
}

func (r *Router) handleAndroidAssetLinks(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Unified Linglow serves all APK flavors from one domain: the target
	// ru.qantrix.linglow plus the legacy ru.qantrix.english/spanish installs
	// (now pointed at this domain). All flavors are signed with the same
	// keystore, so every package gets the same fingerprints.
	packageNames := []string{"ru.qantrix.linglow", "ru.qantrix.english", "ru.qantrix.spanish"}
	fingerprints := splitCSVNonEmpty(r.config.WebApp.AndroidCertFingerprints)
	statements := make([]map[string]interface{}, 0, len(packageNames))
	for _, packageName := range packageNames {
		statements = append(statements, map[string]interface{}{
			"relation": []string{"delegate_permission/common.handle_all_urls"},
			"target": map[string]interface{}{
				"namespace":                "android_app",
				"package_name":             packageName,
				"sha256_cert_fingerprints": fingerprints,
			},
		})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(statements)
}

func splitCSVNonEmpty(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// isAPIEndpoint checks if the path is a known API endpoint
func isAPIEndpoint(path string) bool {
	apiPaths := []string{
		"/api/",
		"/auth",
		"/swagger",
		"/health",
	}

	for _, apiPath := range apiPaths {
		if strings.HasPrefix(path, apiPath) {
			return true
		}
	}

	return false
}

// hasStaticAssetExtension checks if the request looks like a static asset.
// We intentionally use a whitelist of extensions because SPA routes may contain dots.
func hasStaticAssetExtension(path string) bool {
	if path == "" || strings.HasSuffix(path, "/") {
		return false
	}

	// Only look at the last path segment
	base := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(base))
	if ext == "" || len(ext) <= 1 {
		return false
	}

	switch ext {
	case ".js", ".mjs", ".css", ".map",
		".ico", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp",
		".mp4", ".mp3", ".vtt",
		".txt", ".xml", ".webmanifest", ".json",
		".woff", ".woff2", ".ttf", ".eot",
		".html": // static pages bundled under public/ (e.g. grading-preview.html); SPA routes never end in .html
		return true
	default:
		return false
	}
}

// setupDevProxy sets up handlers for dev mode (redirects to Vite dev server)
// In dev mode, users should access the app via Vite dev server (localhost:5173/app)
// Vite will proxy API requests to backend, avoiding circular proxy issues
func (r *Router) setupDevProxy() {
	viteDevServerURL := r.config.WebApp.ViteDevServerURL
	if viteDevServerURL == "" {
		viteDevServerURL = "http://localhost:5173" // fallback default
	}

	viteURL, err := url.Parse(viteDevServerURL)
	if err != nil {
		r.logger.Error("failed to parse Vite dev server URL",
			zap.String("url", viteDevServerURL),
			zap.Error(err))
		return
	}

	r.logger.Info("dev mode: webapp should be accessed via Vite dev server",
		zap.String("vite_url", viteDevServerURL),
		zap.String("access_url", viteURL.String()+"/app/"))

	// In dev mode, redirect non-API /app requests to Vite dev server
	// API endpoints are already handled by setupProtectedRoutes
	devHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		path := req.URL.Path

		// Redirect to Vite dev server
		redirectURL := viteURL.String() + path
		if path == "/app" {
			redirectURL = viteURL.String() + "/app/"
		}
		http.Redirect(w, req, redirectURL, http.StatusTemporaryRedirect)
	})

	// Register handlers for /app routes (only for non-API paths)
	// Note: API endpoints are registered in setupProtectedRoutes and take precedence
	r.mux.HandleFunc("/app/", devHandler)
	r.mux.HandleFunc("/app", devHandler)
}
