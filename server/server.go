package main

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	siteDir           = "./site/"
	port              = ":8080"
	sololatinoReferer = "https://sololatino.net/"
	userAgent         = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	tmdbImageBase     = "https://image.tmdb.org/t/p/original"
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
	// ⚡ /detail.html ANTES que "/" para que el SEO dinámico tenga prioridad
	mux.HandleFunc("/detail.html", handleDetailHTML) // SEO + Open Graph dinámico
	mux.HandleFunc("/e/", handleEmbedProxy)          // (legacy, no usado en Render)
	mux.HandleFunc("/test-referer", handleTestOne)   // diagnóstico (opcional)
	mux.HandleFunc("/test-all", handleTestAll)       // diagnóstico (opcional)
	mux.HandleFunc("/", handleStatic)                // sirve site/

	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════════════════════════╗")
	fmt.Println("║  🚀 StreamingHub                                            ║")
	fmt.Println("╠══════════════════════════════════════════════════════════════╣")
	fmt.Printf("║  Home:      http://localhost%s/                        ║\n", port)
	fmt.Printf("║  Detail:    http://localhost%s/detail.html?s=la-odisea ║\n", port)
	fmt.Println("╚══════════════════════════════════════════════════════════════╝")
	fmt.Println()

	srvPort := os.Getenv("PORT")
	if srvPort == "" {
		srvPort = strings.TrimPrefix(port, ":")
	}
	log.Fatal(http.ListenAndServe(":"+srvPort, mux))
}

// ============================================================
// STATIC
// ============================================================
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

// ============================================================
// SEO DINÁMICO PARA detail.html
// ============================================================
type catalogItem struct {
	S string   `json:"s"` // slug
	T string   `json:"t"` // título
	D string   `json:"d"` // descripción / sinopsis
	P string   `json:"p"` // póster (vertical)
	B string   `json:"b"` // backdrop (horizontal)
	C []string `json:"c"` // categorías/géneros
	R []string `json:"r"` // ratings (ej: "IMDb 9.3 (457k)")
	A []string `json:"a"` // tags (ej: "ANIME", "Ended")
}

type sourceMeta struct {
	file       string
	ogType     string
	schemaType string
}

var sourceMetaByType = map[string]sourceMeta{
	"movie":  {"movies.json", "video.movie", "Movie"},
	"series": {"series.json", "video.tv_show", "TVSeries"},
	"anime":  {"animes.json", "video.tv_show", "TVSeries"},
	"dorama": {"doramas.json", "video.tv_show", "TVSeries"},
}

func findItemInFile(file, slug string) *catalogItem {
	data, err := os.ReadFile(filepath.Join(siteDir, file))
	if err != nil {
		return nil
	}
	var items []catalogItem
	if err := json.Unmarshal(data, &items); err != nil {
		return nil
	}
	for i := range items {
		if items[i].S == slug {
			return &items[i]
		}
	}
	return nil
}

func handleDetailHTML(w http.ResponseWriter, r *http.Request) {
	slug := r.URL.Query().Get("s")
	typeParam := r.URL.Query().Get("type")
	epParam := r.URL.Query().Get("ep")

	htmlPath := filepath.Join(siteDir, "detail.html")
	raw, err := os.ReadFile(htmlPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// ---------- Valores por defecto ----------
	baseURL := "https://" + r.Host
	title := "StreamingHub"
	description := "Reproduce películas, series, anime y doramas en StreamingHub."
	ogImage := baseURL + "/og-default.jpg"
	ogType := "website"
	schemaType := "WebPage"
	keywords := "streaming, películas, series, anime, doramas, latino, gratis, hd, online"
	ratingValue := ""

	// ---------- Canonical ----------
	canonical := baseURL + "/detail.html"
	if slug != "" {
		q := url.Values{}
		q.Set("s", slug)
		if typeParam != "" {
			q.Set("type", typeParam)
		}
		if epParam != "" {
			q.Set("ep", epParam)
		}
		canonical += "?" + q.Encode()
	}

	// ---------- Buscar el item ----------
	if slug != "" {
		var item *catalogItem
		var meta sourceMeta
		var found bool

		// 1) Si viene type, buscar en ese archivo primero
		if typeParam != "" {
			if m, ok := sourceMetaByType[typeParam]; ok {
				if it := findItemInFile(m.file, slug); it != nil {
					item = it
					meta = m
					found = true
				}
			}
		}
		// 2) Si no, buscar en los 4
		if !found {
			for _, m := range sourceMetaByType {
				if it := findItemInFile(m.file, slug); it != nil {
					item = it
					meta = m
					found = true
					break
				}
			}
		}

		if found && item != nil {
			if item.T != "" {
				title = item.T
			}
			if item.D != "" {
				description = item.D
				// recortar a 200 runas (seguro con acentos/emoji)
				runes := []rune(description)
				if len(runes) > 200 {
					description = string(runes[:197]) + "..."
				}
			}
			// Preferir backdrop (16:9) para OG
			if item.B != "" {
				ogImage = tmdbImageBase + item.B
			} else if item.P != "" {
				ogImage = tmdbImageBase + item.P
			}
			ogType = meta.ogType
			schemaType = meta.schemaType
			if len(item.C) > 0 {
				keywords = strings.Join(item.C, ", ") + ", " + keywords
			}
			if len(item.R) > 0 {
				re := regexp.MustCompile(`\d+(\.\d+)?`)
				if m := re.FindString(item.R[0]); m != "" {
					ratingValue = m
				}
			}
		}
	}

	// ---------- JSON-LD (schema.org) ----------
	schema := map[string]interface{}{
		"@context":    "https://schema.org",
		"@type":       schemaType,
		"name":        title,
		"description": description,
		"image":       ogImage,
		"url":         canonical,
	}
	if ratingValue != "" {
		schema["aggregateRating"] = map[string]interface{}{
			"@type":       "AggregateRating",
			"ratingValue": ratingValue,
			"bestRating":  "10",
			"ratingCount": "100",
		}
	}
	schemaJSON, _ := json.Marshal(schema) // json.Marshal escapa <,>,& → seguro en <script>

	// ---------- Reemplazo de placeholders ----------
	rep := strings.NewReplacer(
		"{{TITLE}}", html.EscapeString(title),
		"{{DESCRIPTION}}", html.EscapeString(description),
		"{{KEYWORDS}}", html.EscapeString(keywords),
		"{{CANONICAL_URL}}", html.EscapeString(canonical),
		"{{OG_IMAGE}}", html.EscapeString(ogImage),
		"{{OG_TYPE}}", ogType,
		"{{SCHEMA_TYPE}}", schemaType,
		"{{SCHEMA_JSON}}", string(schemaJSON),
		"{{SCHEMA_EXTRA}}", "", // compatibilidad con head antiguo
	)
	out := rep.Replace(string(raw))

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300, must-revalidate")
	w.Write([]byte(out))
}

// ============================================================
// /e/ PROXY (LEGACY — NO USAR EN RENDER)
// ============================================================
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

// ============================================================
// DIAGNÓSTICO (opcional, puedes borrar estas rutas)
// ============================================================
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
