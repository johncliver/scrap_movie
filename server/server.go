package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	siteDir           = "./site/"
	port              = ":8080"
	sololatinoReferer = "https://sololatino.net/"
	userAgent         = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
)

func main() {
	if _, err := os.Stat(siteDir); err != nil {
		log.Fatalf("❌ No existe la carpeta %q", siteDir)
	}
	homeFile := ""
	for _, f := range []string{"home.html", "index.html"} {
		if _, err := os.Stat(filepath.Join(siteDir, f)); err == nil {
			homeFile = f
			break
		}
	}
	if homeFile == "" {
		log.Fatalf("❌ No hay home.html ni index.html en %s/", siteDir)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/e/", handleEmbedProxy)        // El proxy con Referer (lo que quieres probar)
	mux.HandleFunc("/test-referer", handleTestOne) // Prueba UNA url con/sin referer
	mux.HandleFunc("/test-all", handleTestAll)     // Prueba TODAS las del JSON
	mux.HandleFunc("/", handleStatic)              // Sirve site/

	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════════════════════════╗")
	fmt.Println("║  🚀 Servidor de pruebas REFERER                             ║")
	fmt.Println("╠══════════════════════════════════════════════════════════════╣")
	fmt.Printf("║  Home:      http://localhost%s/                        ║\n", port)
	fmt.Printf("║  Detail:    http://localhost%s/detail.html?s=la-odisea ║\n", port)
	fmt.Printf("║  Test 1:    http://localhost%s/test-referer?url=...    ║\n", port)
	fmt.Printf("║  Test all:  http://localhost%s/test-all                ║\n", port)
	fmt.Println("╚══════════════════════════════════════════════════════════════╝")
	fmt.Println()
	fmt.Println("👉 Abre http://localhost:8080/  →  el iframe del detalle dispara /e/")
	fmt.Println("👉 Los logs de cada /e/ aparecerán aquí abajo (200 = ✅, 403 = ❌)")
	fmt.Println()
	
srvPort := os.Getenv("PORT")
	if srvPort == "" {
		srvPort = strings.TrimPrefix(port, ":")
	}
	log.Fatal(http.ListenAndServe(":"+srvPort, mux))
}

// ------- static -------
func handleStatic(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if p == "/" || p == "" {
		for _, f := range []string{"home.html", "index.html"} {
			full := filepath.Join(siteDir, f)
			if _, err := os.Stat(full); err == nil {
				http.ServeFile(w, r, full)
				return
			}
		}
		http.NotFound(w, r)
		return
	}
	clean := filepath.Join(siteDir, filepath.Clean("/"+p))
	if _, err := os.Stat(clean); err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, clean)
}

// ------- /e/ proxy (este es el que prueba el REFERER) -------
func handleEmbedProxy(w http.ResponseWriter, r *http.Request) {
	target := "https://embed69.org" + strings.TrimPrefix(r.URL.Path, "/e")
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	log.Printf("[/e/] → %s", target)

	req, err := http.NewRequestWithContext(r.Context(), "GET", target, nil)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	// ⚡ EL REFERER QUE ESTAMOS PROBANDO
	req.Header.Set("Referer", sololatinoReferer)
	req.Header.Set("Origin", "https://sololatino.net")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "es-ES,es;q=0.9,en;q=0.8")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[/e/]   ❌ error: %v", err)
		http.Error(w, "error conectando a embed69", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	status := resp.StatusCode
	emoji := "✅"
	if status != 200 {
		emoji = "❌"
	}
	log.Printf("[/e/]   %s ← %d (%s) clen=%d", emoji, status, resp.Header.Get("Content-Type"), resp.ContentLength)

	// Copiar headers (saltamos los que rompen el iframe)
	for k, vv := range resp.Header {
		lk := strings.ToLower(k)
		if lk == "content-length" || lk == "transfer-encoding" || lk == "content-encoding" ||
			lk == "x-frame-options" || lk == "content-security-policy" || lk == "content-security-policy-report-only" {
			continue
		}
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(status)
	io.Copy(w, resp.Body)
}

// ------- test URL con/sin referer -------
func probe(url string, withReferer bool) (int, int64, string) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return 0, 0, err.Error()
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	if withReferer {
		req.Header.Set("Referer", sololatinoReferer)
		req.Header.Set("Origin", "https://sololatino.net")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, err.Error()
	}
	defer resp.Body.Close()
	n, _ := io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, n, ""
}

type ProbeResult struct {
	URL            string `json:"url"`
	WithReferer    int    `json:"with_referer"`
	WithoutReferer int    `json:"without_referer"`
	Bytes          int64  `json:"bytes"`
	Verdict        string `json:"verdict"`
	Error          string `json:"error,omitempty"`
}

func handleTestOne(w http.ResponseWriter, r *http.Request) {
	u := r.URL.Query().Get("url")
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")

	if u == "" {
		enc.Encode(map[string]string{
			"uso": "GET /test-referer?url=https://embed69.org/f/tt33764258",
		})
		return
	}

	withStatus, withLen, withErr := probe(u, true)
	withoutStatus, _, withoutErr := probe(u, false)

	res := ProbeResult{URL: u, WithReferer: withStatus, WithoutReferer: withoutStatus, Bytes: withLen}
	if withErr != "" {
		res.Error = withErr
		res.Verdict = "ERROR"
	} else if withoutErr != "" {
		res.Verdict = "⚠️  Error sin referer, pero CON referer respondió " + fmt.Sprint(withStatus)
	} else if withStatus == 200 && withoutStatus != 200 {
		res.Verdict = "✅ REFERER FUNCIONA (necesario y suficiente)"
	} else if withStatus == 200 && withoutStatus == 200 {
		res.Verdict = "⚠️  Ambos 200 (el referer NO es necesario, embed es público)"
	} else if withStatus != 200 && withoutStatus == 200 {
		res.Verdict = "❌ REFERER ROMPE (peor con referer que sin él)"
	} else {
		res.Verdict = fmt.Sprintf("❌ Ambos fallan (%d con ref / %d sin ref)", withStatus, withoutStatus)
	}
	enc.Encode(res)
}

func handleTestAll(w http.ResponseWriter, r *http.Request) {
	type mCompact struct {
		S string `json:"s"`
		T string `json:"t"`
		E string `json:"e"`
	}
	type sCompact struct {
		S string `json:"s"`
		T string `json:"t"`
		Z []struct {
			N string `json:"n"`
			E []struct {
				N string `json:"n"`
				E string `json:"e"`
			} `json:"e"`
		} `json:"z"`
	}

	var movies []mCompact
	var series []sCompact
	if d, err := os.ReadFile(filepath.Join(siteDir, "movies.json")); err == nil {
		json.Unmarshal(d, &movies)
	}
	if d, err := os.ReadFile(filepath.Join(siteDir, "series.json")); err == nil {
		json.Unmarshal(d, &series)
	}

	type item struct{ Label, URL string }
	var items []item
	norm := func(e string) string {
		if strings.HasPrefix(e, "http") {
			return e
		}
		return "https://" + e
	}
	for _, m := range movies {
		if m.E == "" {
			continue
		}
		items = append(items, item{"🎬 " + m.S, norm(m.E)})
	}
	for _, s := range series {
		for _, se := range s.Z {
			for _, ep := range se.E {
				if ep.E == "" {
					continue
				}
				items = append(items, item{fmt.Sprintf("📺 %s T%sE%s", s.S, se.N, ep.N), norm(ep.E)})
			}
		}
	}

	var results []ProbeResult
	okWith, okWithout := 0, 0
	for _, it := range items {
		ws, wl, we := probe(it.URL, true)
		ws2, _, _ := probe(it.URL, false)
		res := ProbeResult{URL: it.URL, WithReferer: ws, WithoutReferer: ws2, Bytes: wl}
		if we != "" {
			res.Error = we
			res.Verdict = "ERROR"
		} else if ws == 200 && ws2 != 200 {
			res.Verdict = "✅ REFERER NECESARIO"
		} else if ws == 200 && ws2 == 200 {
			res.Verdict = "⚠️  Público (ambos 200)"
		} else if ws != 200 && ws2 == 200 {
			res.Verdict = "❌ REFERER ROMPE"
		} else {
			res.Verdict = fmt.Sprintf("❌ %d/%d", ws, ws2)
		}
		if ws == 200 {
			okWith++
		}
		if ws2 == 200 {
			okWithout++
		}
		results = append(results, res)
		log.Printf("[test-all] %-50s with=%d without=%d", it.Label, ws, ws2)
	}

	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(map[string]interface{}{
		"total":           len(results),
		"ok_with_referer": okWith,
		"ok_without_ref":  okWithout,
		"veredicto":       verdict(okWith, okWithout, len(results)),
		"resultados":      results,
	})
}

func verdict(okW, okWo, total int) string {
	if total == 0 {
		return "sin embeds en los JSON"
	}
	if okW == total && okWo < total {
		return "✅ REFERER es OBLIGATORIO y funciona (todos 200 con ref, varios sin)"
	}
	if okW == total && okWo == total {
		return "⚠️  Embed69 es público, el referer no es necesario"
	}
	if okW < total && okWo >= total {
		return "❌ REFERER ROMPE las peticiones, ¡NO lo uses!"
	}
	if okW == 0 {
		return "❌ 0 embeds funcionan — puede que embed69 cambió de host o el slug está mal"
	}
	return fmt.Sprintf("⚠️  Parcial: %d/%d con referer, %d/%d sin referer", okW, total, okWo, total)
}
