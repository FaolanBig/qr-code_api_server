package httpserver

import (
	"bytes"
	"embed"
	"html"
	"net/http"
)

//go:embed web/*
var webAssets embed.FS

func (s *Server) webIndex(w http.ResponseWriter, r *http.Request) {
	data, err := webAssets.ReadFile("web/index.html")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "web asset could not be loaded")
		return
	}

	copyright := []byte("")
	if s.copyrightEnabled {
		copyright = []byte(`<footer class="site-footer">
        <span>Copyright © ` + html.EscapeString(s.copyrightText) + `</span>
        <a href="https://github.com/FaolanBig/qr-code_api_server" target="_blank" rel="noopener noreferrer">GitHub repository</a>
        <a href="https://github.com/FaolanBig/qr-code_api_server/blob/main/LICENSE" target="_blank" rel="noopener noreferrer">AGPL-3.0 license</a>
      </footer>`)
	}
	data = bytes.ReplaceAll(data, []byte("{{COPYRIGHT}}"), copyright)

	apiKeyEnabled := []byte("false")
	apiKeyPanelClass := []byte(" hidden")
	if s.websiteAPIKeyEnabled {
		apiKeyEnabled = []byte("true")
		apiKeyPanelClass = []byte("")
	}
	data = bytes.ReplaceAll(data, []byte("{{API_KEY_ENABLED}}"), apiKeyEnabled)
	data = bytes.ReplaceAll(data, []byte("{{API_KEY_PANEL_CLASS}}"), apiKeyPanelClass)

	embedEnabled := []byte("false")
	if r.URL.Path == "/embed" || r.URL.Query().Get("embed") == "1" || r.URL.Query().Get("embed") == "true" {
		embedEnabled = []byte("true")
	}
	data = bytes.ReplaceAll(data, []byte("{{EMBED_ENABLED}}"), embedEnabled)

	websiteFavicon := []byte("")
	websiteBrand := []byte(`<div class="brand-mark" aria-hidden="true">
          <span></span><span></span><span></span><span></span>
        </div>`)
	if len(s.websiteLogo) > 0 {
		websiteFavicon = []byte(`<link rel="icon" type="image/png" href="/site-logo.png">`)
		websiteBrand = []byte(`<img class="brand-logo" src="/site-logo.png" alt="" aria-hidden="true">`)
	}
	data = bytes.ReplaceAll(data, []byte("{{WEBSITE_FAVICON}}"), websiteFavicon)
	data = bytes.ReplaceAll(data, []byte("{{WEBSITE_BRAND}}"), websiteBrand)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) webStyles(w http.ResponseWriter, r *http.Request) {
	serveEmbeddedAsset(w, "web/app.css", "text/css; charset=utf-8", false)
}

func (s *Server) webScript(w http.ResponseWriter, r *http.Request) {
	serveEmbeddedAsset(w, "web/app.js", "application/javascript; charset=utf-8", false)
}

func (s *Server) webLogo(w http.ResponseWriter, r *http.Request) {
	if len(s.websiteLogo) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(s.websiteLogo)
}

func serveEmbeddedAsset(w http.ResponseWriter, name, contentType string, cache bool) {
	data, err := webAssets.ReadFile(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "web asset could not be loaded")
		return
	}
	w.Header().Set("Content-Type", contentType)
	if cache {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
