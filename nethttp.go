package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/go-rod/rod"
)

var httpClient *http.Client

// buildHTTPClient crea un cliente net/http reutilizando las cookies del
// navegador (incluida cf_clearance) para evitar pasar Cloudflare otra vez.
// Debe llamarse DESPUÉS de resolver el challenge.
func buildHTTPClient(page *rod.Page) error {
	cookies, err := page.Cookies([]string{})
	if err != nil {
		return fmt.Errorf("leyendo cookies del navegador: %w", err)
	}
	jar, _ := cookiejar.New(nil)
	n := 0
	for _, c := range cookies {
		host := strings.TrimPrefix(c.Domain, ".")
		if host == "" || c.Name == "" {
			continue
		}
		u := &url.URL{Scheme: "https", Host: host, Path: "/"}
		jar.SetCookies(u, []*http.Cookie{{
			Name:   c.Name,
			Value:  c.Value,
			Path:   c.Path,
			Domain: c.Domain,
			Secure: c.Secure,
		}})
		n++
	}
	httpClient = &http.Client{
		Jar:     jar,
		Timeout: 30 * time.Second,
		// No seguir redirects: un 3xx puede ser "soft 404" (redirige al home)
		// y queremos verlo tal cual para decidir.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	log.Printf("🌐 Cliente HTTP listo con %d cookies del navegador", n)
	return nil
}

func httpGET(rawURL string, headers map[string]string) (*http.Response, error) {
	if httpClient == nil {
		return nil, fmt.Errorf("httpClient no inicializado")
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	// Mismos headers que el navegador para minimizar detección
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
	req.Header.Set("Accept-Language", "es-ES,es;q=0.9,en;q=0.8")
	req.Header.Set("Referer", siteBase+"/")
	req.Header.Set("Upgrade-Insecure-Requests", "1")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return httpClient.Do(req)
}

// probeStatusHTTP devuelve (status, ok). ok=false significa "no determinable"
// (error de red o 3xx ambiguo); el llamador debería caer al navegador.
func probeStatusHTTP(rawURL string) (int, bool) {
	resp, err := httpGET(rawURL, nil)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body) // vaciar para reutilizar conexión
	code := resp.StatusCode
	if code >= 300 && code < 400 {
		return 0, false // posible soft-404 → que decida el navegador
	}
	return code, true
}
