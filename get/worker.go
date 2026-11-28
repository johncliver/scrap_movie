package main

import (
	"log"
	"sync"
	"time"
)

// ============================================================
// CONFIGURACIÓN DEL WORKER
// ============================================================

const (
	// Antelación con la que se refresca antes de que caduque la URL.
	RefreshBeforeExpiry = 10 * time.Minute

	// TTL asumido cuando la URL no lleva `expires=` parseable.
	FallbackTTL = 30 * time.Minute

	// Frecuencia con la que el scheduler revisa todos los items.
	CheckInterval = 1 * time.Minute

	// Pausa mínima entre jobs consecutivos (evita saturar).
	MinJobGap = 8 * time.Second

	// No re-scrapear si se hizo en los últimos N minutos.
	RecentGuard = 5 * time.Minute
)

var (
	jobQueue   = make(chan string, 100)
	inQueue    sync.Map // ID -> struct{} (evita duplicados)
	stateMu    sync.Mutex
	currentJob string
)

// ============================================================
// WORKER
// ============================================================

func worker() {
	log.Println("🔧 Worker iniciado")
	for id := range jobQueue {
		stateMu.Lock()
		currentJob = id
		stateMu.Unlock()

		log.Printf("🚀 Procesando %s", id)
		item, err := FindItem(id)
		if err != nil {
			log.Printf("❌ Item no encontrado %s: %v", id, err)
			inQueue.Delete(id)
			continue
		}

		urls, err := ScrapeM3U8(item.EmbedURL)
		if err != nil {
			log.Printf("❌ Error scrapeando %s: %v (se reintentará en el próximo ciclo)", id, err)
			inQueue.Delete(id)
			// No actualizamos last_scraped → el scheduler lo reintentará.
			stateMu.Lock()
			currentJob = ""
			stateMu.Unlock()
			continue
		}

		if err := UpdateM3U8(id, urls, time.Now().Unix()); err != nil {
			log.Printf("❌ Error guardando %s: %v", id, err)
		} else {
			log.Printf("✅ %s guardado con %d URLs", id, len(urls))
		}

		inQueue.Delete(id)
		stateMu.Lock()
		currentJob = ""
		stateMu.Unlock()

		time.Sleep(MinJobGap)
	}
}

// ============================================================
// SCHEDULER
// ============================================================

func scheduler() {
	log.Println("⏰ Scheduler iniciado")
	checkAndEnqueue() // ejecución inicial
	ticker := time.NewTicker(CheckInterval)
	defer ticker.Stop()
	for range ticker.C {
		checkAndEnqueue()
	}
}

func checkAndEnqueue() {
	items, err := AllItems()
	if err != nil {
		log.Printf("❌ Scheduler: %v", err)
		return
	}

	now := time.Now()
	threshold := now.Add(RefreshBeforeExpiry)

	for _, item := range items {
		// 1. Guard: recién scrapeado → skip
		if item.LastScraped > 0 {
			if now.Sub(time.Unix(item.LastScraped, 0)) < RecentGuard {
				continue
			}
		}

		// 2. Sin URLs → scrapear ya
		if len(item.M3U8) == 0 {
			if enqueue(item.ID) {
				log.Printf("📥 Encolado %s (sin URLs)", item.ID)
			}
			continue
		}

		// 3. Con URLs → ¿expira pronto?
		if item.ExpiresAt > 0 {
			exp := time.Unix(item.ExpiresAt, 0)
			if exp.Before(threshold) {
				if enqueue(item.ID) {
					log.Printf("📥 Encolado %s (expira %s)", item.ID, exp.Format("15:04:05"))
				}
			}
			continue
		}

		// 4. Sin expiración parseable → fallback TTL
		if item.LastScraped > 0 {
			age := now.Sub(time.Unix(item.LastScraped, 0))
			if age > FallbackTTL-RefreshBeforeExpiry {
				if enqueue(item.ID) {
					log.Printf("📥 Encolado %s (fallback TTL, edad %v)", item.ID, age.Round(time.Second))
				}
			}
		}
	}
}

func enqueue(id string) bool {
	if _, loaded := inQueue.LoadOrStore(id, struct{}{}); loaded {
		return false
	}
	select {
	case jobQueue <- id:
		return true
	default:
		inQueue.Delete(id)
		return false
	}
}

// ============================================================
// STATUS (para la UI)
// ============================================================

type WorkerStatus struct {
	CurrentJob string `json:"current_job"`
	QueueSize  int    `json:"queue_size"`
}

func GetStatus() WorkerStatus {
	stateMu.Lock()
	defer stateMu.Unlock()
	return WorkerStatus{
		CurrentJob: currentJob,
		QueueSize:  len(jobQueue),
	}
}
