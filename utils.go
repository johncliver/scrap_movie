package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"github.com/ysmood/gson"
)

// ── JSON helpers ──
func jsonMarshalIndent(v interface{}) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}
func jsonUnmarshal(data []byte, v interface{}) error {
	return json.Unmarshal(data, v)
}

// ── NAVEGACIÓN SEGURA ────────
func navigateSafe(page *rod.Page, url string, timeout time.Duration) error {
	log.Printf("🌐 Navegando (timeout %s): %s", timeout, url)
	return page.Timeout(timeout).Navigate(url)
}

func waitLoadSafe(page *rod.Page, timeout time.Duration) {
	start := time.Now()
	if err := page.Timeout(timeout).WaitLoad(); err != nil {
		log.Printf("⚠️  WaitLoad no completó en %s (continuando)",
			time.Since(start).Round(time.Second))
		return
	}
	log.Printf("✅ Load completado en %s", time.Since(start).Round(time.Millisecond))
}

// ── HELPERS DEFENSIVOS ────────
func safeFindElement(page *rod.Page, selector string) (el *rod.Element) {
	defer func() {
		if r := recover(); r != nil {
			el = nil
		}
	}()
	if page == nil {
		return nil
	}
	e, err := page.Timeout(2 * time.Second).Element(selector)
	if err != nil {
		return nil
	}
	return e
}

func safeGetFrame(el *rod.Element) (frame *rod.Page) {
	defer func() {
		if r := recover(); r != nil {
			frame = nil
		}
	}()
	if el == nil {
		return nil
	}

	type res struct {
		f   *rod.Page
		err error
	}
	ch := make(chan res, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- res{nil, fmt.Errorf("panic: %v", r)}
			}
		}()
		f, err := el.Frame()
		ch <- res{f, err}
	}()

	select {
	case r := <-ch:
		if r.err != nil || r.f == nil {
			return nil
		}
		return r.f
	case <-time.After(3 * time.Second):
		return nil
	}
}

func safeScrollIntoView(el *rod.Element) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	if el == nil {
		return nil
	}
	return el.Timeout(3 * time.Second).ScrollIntoView()
}

func safeEvalString(page *rod.Page, js string, timeout time.Duration) (result string) {
	defer func() {
		if r := recover(); r != nil {
			result = "panic:" + fmt.Sprint(r)
		}
	}()
	if page == nil {
		return "nil-page"
	}
	res, err := page.Timeout(timeout).Eval(js)
	if err != nil {
		return "err:" + err.Error()
	}
	if res == nil {
		return "nil-result"
	}
	return res.Value.Str()
}

// ── ANTI-DETECCIÓN ────────
func injectAntiDetection(page *rod.Page) {
	_, _ = page.Eval(`() => {
		Object.defineProperty(navigator, 'webdriver', { get: () => undefined });
		Object.defineProperty(navigator, 'plugins', { get: () => [{ name: 'Chrome PDF Plugin' }] });
		Object.defineProperty(navigator, 'languages', { get: () => ['es-ES', 'es', 'en-US', 'en'] });
		if (!window.chrome) { window.chrome = { runtime: {}, app: { isInstalled: false } }; }
	}`)
}

// ── REFERER ────────
func setReferer(page *rod.Page) {
	err := proto.NetworkSetExtraHTTPHeaders{
		Headers: proto.NetworkHeaders{
			"Referer": gson.New("https://sololatino.net/"),
		},
	}.Call(page)
	if err != nil {
		log.Printf("⚠️  No se pudo aplicar Referer: %v", err)
		return
	}
	log.Println("🪪 Referer aplicado: https://sololatino.net/")
}

// ── CLOUDFLARE TURNSTILE ────────
func handleCloudflareTurnstile(page *rod.Page) {
	log.Println("   🛡️  Buscando checkbox de Cloudflare Turnstile...")
	time.Sleep(3 * time.Second)

	selectors := []string{
		`input[type="checkbox"][aria-label*="Verify"]`,
		`input[type="checkbox"][aria-label*="verif"]`,
		`input[type="checkbox"][aria-label*="human"]`,
		`input[type="checkbox"][aria-label*="humano"]`,
		`input[type="checkbox"]`,
	}

	tryClick := func(ctx *rod.Page, name string) bool {
		for _, sel := range selectors {
			el, err := ctx.Timeout(3 * time.Second).Element(sel)
			if err != nil || el == nil {
				continue
			}
			log.Printf("   🎯 Checkbox encontrado (%s): %s", name, sel)
			if err := el.Timeout(3*time.Second).Click("left", 1); err == nil {
				return true
			}
			if parent, perr := el.Parent(); perr == nil && parent != nil {
				if err := parent.Timeout(3*time.Second).Click("left", 1); err == nil {
					return true
				}
			}
			_, _ = el.Eval(`() => this.click()`)
			return true
		}
		return false
	}

	if tryClick(page, "DOM principal") {
		log.Println("   ⏳ Esperando validación (8s)...")
		time.Sleep(8 * time.Second)
		return
	}

	iframe := safeFindElement(page, `iframe[src*="challenges.cloudflare.com"]`)
	if iframe != nil {
		frame := safeGetFrame(iframe)
		if frame != nil && tryClick(frame, "iframe challenge") {
			time.Sleep(8 * time.Second)
			return
		}
	}

	log.Println("   ⚠️  No se pudo hacer clic en el checkbox")
}

// ── CLIC EN SERVIDOR SECUNDARIO ("Servidor 2") ────────
// ✅ NUNCA pulsa el botón "Principal" (el primero).
// ✅ Primero busca el botón por su texto ("Servidor 2", "Servidor2", "2").
// ✅ Si no lo encuentra por texto, cae al índice 1 (segundo botón).
func clickSecondServerButton(page *rod.Page, stop <-chan struct{}) bool {
	const timeout = 10 * time.Second
	start := time.Now()
	deadline := start.Add(timeout)
	var lastLog time.Time

	for time.Now().Before(deadline) {
		select {
		case <-stop:
			return false
		default:
		}

		btns, err := page.Timeout(1 * time.Second).Elements(`button.server-btn`)
		if err == nil && len(btns) >= 2 {
			target := -1
			for i, b := range btns {
				txt, _ := b.Text()
				low := strings.ToLower(strings.TrimSpace(txt))
				// "Servidor 2" (con o sin espacios), o simplemente "2"
				if strings.Contains(low, "servidor 2") ||
					strings.Contains(low, "servidor2") ||
					low == "2" {
					target = i
					break
				}
			}
			if target == -1 {
				// Fallback: segundo botón
				target = 1
			}

			log.Printf("   ✅ %d botones de servidor → clickeando índice %d", len(btns), target)
			_ = safeScrollIntoView(btns[target])
			time.Sleep(300 * time.Millisecond)
			if cerr := btns[target].Timeout(5*time.Second).Click("left", 1); cerr != nil {
				_, _ = btns[target].Eval(`() => this.click()`)
			}
			return true
		}

		if time.Since(lastLog) > 3*time.Second {
			log.Printf("   ⏳ Buscando botones de servidor... (%s / %s)",
				time.Since(start).Round(time.Second), timeout)
			lastLog = time.Now()
		}
		time.Sleep(200 * time.Millisecond)
	}
	log.Println("   ⚠️ No se encontraron ≥2 botones de servidor")
	return false
}

// ── EXTRACCIÓN DE URL DEL IFRAME DEL SERVIDOR 2 ────────
//
// ⚠️ IMPORTANTE: SOLO aceptamos URLs de embed69 (Servidor 2).
// El botón "⭐ Principal" carga player.pelisserieshoy.com → NO se acepta.
//
// Estrategia (en cada iteración):
//  1. Buscar un botón con data-resolved-url que contenga "embed69"
//     (se popula cuando el botón está activo → evita esperar al iframe).
//  2. Buscar un iframe embed69 en el DOM (#player-frame / .player-wrap).
//  3. Si nada de lo anterior, seguir esperando.
func extractPlayerEmbedURL(page *rod.Page, wait time.Duration) string {
	// Intento rápido: ¿ya está el embed69 cargado?
	if u := findEmbed69URL(page); u != "" {
		log.Println("   ✅ embed69 ya presente en el DOM")
		return u
	}

	// Activar el Servidor 2
	log.Println("   🔘 Activando Servidor 2 (botón secundario)...")
	stopCh := make(chan struct{})
	clickSecondServerButton(page, stopCh)
	close(stopCh)

	// Esperar a que aparezca embed69 (iframe o data-resolved-url)
	deadline := time.Now().Add(wait)
	lastLog := time.Now()
	for time.Now().Before(deadline) {
		if u := findEmbed69URL(page); u != "" {
			return u
		}
		if time.Since(lastLog) > 5*time.Second {
			log.Println("   ⏳ Aún esperando embed69 del Servidor 2...")
			lastLog = time.Now()
		}
		time.Sleep(500 * time.Millisecond)
	}
	return ""
}

// findEmbed69URL intenta obtener la URL de embed69 por dos vías:
//  1. atributo data-resolved-url de algún botón .server-btn
//  2. atributo src de algún iframe[src*="embed69"]
//
// Descarta SIEMPRE cualquier URL que no contenga "embed69"
// (en particular player.pelisserieshoy.com del Servidor 1).
func findEmbed69URL(page *rod.Page) string {
	// Vía 1: data-resolved-url en botones
	if btns, err := page.Timeout(1 * time.Second).Elements(`button.server-btn[data-resolved-url]`); err == nil {
		for _, b := range btns {
			if attr, e := b.Attribute("data-resolved-url"); e == nil && attr != nil {
				if strings.Contains(*attr, "embed69") {
					return *attr
				}
			}
		}
	}

	// Vía 2: iframe embed69 en el DOM
	if el, err := page.Timeout(1 * time.Second).Element(`iframe[src*="embed69"]`); err == nil && el != nil {
		if src, e := el.Attribute("src"); e == nil && src != nil && *src != "" {
			return *src
		}
	}

	return ""
}

// ── UTILIDADES ────────
func saveJSON(path string, data interface{}) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(data); err != nil {
		log.Printf("❌ Error serializando JSON: %v", err)
		return
	}
	out := bytes.TrimRight(buf.Bytes(), "\n") // una sola línea, sin salto final
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0644); err != nil {
		log.Printf("❌ Error escribiendo %s: %v", tmp, err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		log.Printf("❌ Error guardando %s: %v", path, err)
		return
	}
	log.Printf("💾 Guardado (%d KB): %s", len(out)/1024, path)
}

func sanitizeFilename(name string) string {
	re := regexp.MustCompile(`[<>:"/\\|?*]`)
	return strings.TrimSpace(re.ReplaceAllString(name, "_"))
}

func applyUserAgent(page *rod.Page) {
	err := proto.NetworkSetUserAgentOverride{
		UserAgent: userAgent,
	}.Call(page)
	if err != nil {
		log.Printf("⚠️  No se pudo aplicar el User-Agent: %v", err)
		return
	}
	log.Printf("🪪 User-Agent aplicado: %s", userAgent)
}
