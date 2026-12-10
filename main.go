package main

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/go-rod/stealth"
)

const (
	bravePath        = `C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`
	braveUserDataDir = `C:\Users\john\AppData\Local\BraveSoftware\Brave-Browser\User Data`
	cookiesFile      = "cookies.json"
	userAgent        = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
)

func main() {
	reader := bufio.NewReader(os.Stdin)

	fmt.Println("========================================")
	fmt.Println("      🕷️ SCRAPER SOLOLATINO 🕷️")
	fmt.Println("========================================")
	migrateExisting()

	fmt.Println()
	fmt.Println("1) Una URL de película o serie")
fmt.Println("2) Portada + primera página de /peliculas, /series, /animes y /doramas (rápido)")
	fmt.Println("3) Scrapear una CATEGORÍA página por página (peliculas/series/animes/doramas)")
	fmt.Println("4) Reparar embeds faltantes (lee JSON y busca solo lo que falta)")
	fmt.Print("👉 Opción [2]: ")
	opt, _ := reader.ReadString('\n')
	opt = strings.TrimSpace(opt)
	if opt == "" {
		opt = "2"
	}

	var url, category string
	var isMovie, isSerie bool
	startPage, endPage := 1, 999
	repairMode := 3

	switch opt {
	case "1":
		fmt.Print("🔗 Ingresa la URL: ")
		url, _ = reader.ReadString('\n')
		url = strings.TrimSpace(url)
		isMovie, isSerie = detectURLType(url)
		if !isMovie && !isSerie {
			log.Fatal("❌ URL no reconocida. Debe contener /pelicula/ o /serie/")
		}

	case "2":
		url = siteBase + "/"
	case "3":
		category = promptCategory(reader)
		if category == "" {
			log.Fatal("❌ Categoría no válida.")
		}
		startPage = promptInt(reader, "📄 Página inicio [1]: ", 1)
		endPage = promptInt(reader, "📄 Página fin [999=todas]: ", 999)
		if endPage < startPage {
			endPage = startPage
		}
		url = siteBase + "/" + category + "?page=" + strconv.Itoa(startPage)

	case "4":
		fmt.Println("🔧 Qué reparar:")
		fmt.Println("  1) Películas")
		fmt.Println("  2) Series")
		fmt.Println("  3) Ambas")
		fmt.Print("👉 [3]: ")
		r, _ := reader.ReadString('\n')
		r = strings.TrimSpace(r)
		if r == "" {
			repairMode = 3
		} else {
			repairMode, _ = strconv.Atoi(r)
			if repairMode < 1 || repairMode > 3 {
				repairMode = 3
			}
		}
		url = siteBase + "/"

	default:
		log.Fatal("❌ Opción no válida.")
	}

	log.Println("🚀 Iniciando Brave...")
	browserProc, err := startBrave()
	if err != nil {
		log.Fatalf("❌ %v", err)
	}
	defer func() {
		if browserProc != nil && browserProc.Process != nil {
			_ = browserProc.Process.Kill()
			log.Println("🛑 Navegador detenido.")
		}
	}()

	ctrlURL, err := launcher.ResolveURL("http://127.0.0.1:9222")
	if err != nil {
		log.Fatalf("❌ No se pudo resolver la URL de Brave: %v", err)
	}

	log.Printf("🌐 Conectando a %s ...", ctrlURL)
	browser := rod.New().ControlURL(ctrlURL).MustConnect()
	defer browser.MustClose()

	page := stealth.MustPage(browser)
	applyUserAgent(page)
	loadCookies(page)
	injectAntiDetection(page)
	setReferer(page)

	if err := navigateSafe(page, url, 45*time.Second); err != nil {
		log.Fatalf("❌ Error navegando a %s: %v", url, err)
	}
	waitLoadSafe(page, 30*time.Second)
	time.Sleep(2 * time.Second)

	if isCloudflareChallenge(page) {
		log.Println("🛡️  Challenge de Cloudflare detectado. Iniciando resolución...")
		handleCloudflareTurnstile(page)
		if waitForCloudflareResolution(page, 45*time.Second) {
			log.Println("✅ Cloudflare resuelto correctamente.")
		} else {
			log.Println("⚠️  No se pudo confirmar la resolución. Continuando...")
		}
	} else {
		log.Println("✅ Sin challenge de Cloudflare.")
	}

	saveCookies(page)
	if err := buildHTTPClient(page); err != nil {
		log.Fatalf("❌ Error configurando cliente HTTP: %v", err)
	}

	if info, err := page.Info(); err == nil {
		log.Printf("📄 Página actual: %q (%s)", info.Title, info.URL)
	}

	waitLoadSafe(page, 20*time.Second)
	time.Sleep(2 * time.Second)

	switch {
	case opt == "3":
		runCategoryPages(page, category, startPage, endPage, reader)
	case opt == "4":
		runRepair(page, repairMode)
	case opt == "2":
		runHome(page)
	case isMovie:
		log.Println("🎬 URL detectada como PELÍCULA")
		scrapeMovie(page, url)
case isSerie:
    log.Println("📺 URL detectada como SERIE")
    scrapeSeries(page, url, "series")
}

	publishToSite()
	log.Println("\n🏁 ¡Proceso completado exitosamente!")
}

// ── prompts ─────────────────────────────────────────────
func promptCategory(r *bufio.Reader) string {
	fmt.Println("🗂️  Categoría a scrapear:")
	fmt.Println("  1) Películas  (/peliculas)")
	fmt.Println("  2) Series     (/series)")
	fmt.Println("  3) Animes     (/animes)")
	fmt.Println("  4) Doramas    (/doramas)")
	fmt.Println("  5) Personalizada (path manual)")
	fmt.Print("👉 [2]: ")
	opt, _ := r.ReadString('\n')
	opt = strings.TrimSpace(opt)
	if opt == "" {
		opt = "2"
	}
	switch opt {
	case "1":
		return "peliculas"
	case "2":
		return "series"
	case "3":
		return "animes"
	case "4":
		return "doramas"
	case "5":
		fmt.Print("🔗 Path (ej: /mi-categoria): ")
		p, _ := r.ReadString('\n')
		p = strings.TrimSpace(p)
		p = strings.TrimPrefix(p, "/")
		p = strings.TrimSuffix(p, "/")
		return p
	}
	return ""
}

func promptInt(r *bufio.Reader, prompt string, def int) int {
	fmt.Print(prompt)
	s, _ := r.ReadString('\n')
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return def
	}
	return n
}

// ── utilidades (sin cambios) ────────────────────────────
func detectURLType(url string) (isMovie, isSerie bool) {
	lower := strings.ToLower(url)
	isMovie = strings.Contains(lower, "/pelicula/") || strings.HasSuffix(lower, "/pelicula")
	isSerie = strings.Contains(lower, "/serie/") || strings.HasSuffix(lower, "/serie")
	return
}

func startBrave() (*exec.Cmd, error) {
	if portIsOpen("127.0.0.1:9222") {
		log.Println("ℹ️  Puerto 9222 ya en uso. Reutilizando instancia.")
		return nil, nil
	}
	cmd := exec.Command(bravePath,
		"--remote-debugging-port=9222",
		"--user-data-dir="+braveUserDataDir,
		"--profile-directory=Default",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-blink-features=AutomationControlled",
		"--user-agent="+userAgent,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: false}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("no se pudo iniciar Brave: %w", err)
	}
	for i := 0; i < 30; i++ {
		if portIsOpen("127.0.0.1:9222") {
			return cmd, nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	_ = cmd.Process.Kill()
	return nil, fmt.Errorf("timeout esperando el puerto 9222 de Brave")
}

func portIsOpen(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func isCloudflareChallenge(page *rod.Page) bool {
	if info, err := page.Info(); err == nil {
		title := strings.ToLower(info.Title)
		for _, marker := range []string{
			"just a moment", "un momento", "attention required", "checking your browser",
			"verificando", "security verification",
		} {
			if strings.Contains(title, marker) {
				return true
			}
		}
		if strings.Contains(strings.ToLower(info.URL), "cdn-cgi/challenge") {
			return true
		}
	}
	if has, _, err := page.Has(`iframe[src*="challenges.cloudflare.com"]`); err == nil && has {
		return true
	}
	if has, _, err := page.Has(`#challenge-stage`); err == nil && has {
		return true
	}
	return false
}

func waitForCloudflareResolution(page *rod.Page, timeout time.Duration) bool {
	log.Println("⏳ Esperando a que Cloudflare se resuelva...")
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		time.Sleep(2 * time.Second)
		if !isCloudflareChallenge(page) {
			return true
		}
	}
	return false
}

func saveCookies(page *rod.Page) {
	cookies, err := page.Cookies([]string{})
	if err != nil {
		log.Printf("⚠️  No se pudieron obtener cookies: %v", err)
		return
	}
	data, err := jsonMarshalIndent(cookies)
	if err != nil {
		log.Printf("⚠️  No se pudieron serializar cookies: %v", err)
		return
	}
	if err := os.WriteFile(cookiesFile, data, 0644); err != nil {
		log.Printf("⚠️  No se pudieron guardar cookies: %v", err)
		return
	}
	log.Printf("🍪 Cookies guardadas en %s (%d)", cookiesFile, len(cookies))
}

func loadCookies(page *rod.Page) {
	data, err := os.ReadFile(cookiesFile)
	if err != nil {
		log.Println("ℹ️  No hay cookies previas guardadas.")
		return
	}
	var cookies []*proto.NetworkCookieParam
	if err := jsonUnmarshal(data, &cookies); err != nil {
		log.Printf("⚠️  Cookies corruptas en %s: %v", cookiesFile, err)
		return
	}
	if len(cookies) == 0 {
		return
	}
	if err := page.SetCookies(cookies); err != nil {
		log.Printf("⚠️  No se pudieron inyectar cookies: %v", err)
		return
	}
	log.Printf("🍪 Cookies cargadas desde %s (%d)", cookiesFile, len(cookies))
}
