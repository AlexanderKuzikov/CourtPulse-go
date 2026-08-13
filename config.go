package main

// Конфигурация — значения 1:1 с Node-версией (src/config.ts, после ревью Qwen).

type Config struct {
	DataDir string
	Port    int
}

const (
	Region              = "59"                // Пермский край (первые 2 символа кода суда)
	ProbeInterval       = 15 * 60 * 1000      // волна каждые 15 минут, ms
	Concurrency         = 2                   // параллельных проб (WAF ГАС банит за rate-limit!)
	JitterMaxMs         = 30_000              // случайная задержка перед волной
	GapMinMs            = 2_000               // минимум между стартами проб
	IncidentsThreshold  = 3                   // N неудач подряд = инцидент
	IncidentsKeepDays   = 30                  // prune закрытых инцидентов
	APICacheTTLMs       = 45_000              // кэш /api/summary и /api/courts
	DefaultPort         = 8781
	UserAgent           = "CourtPulse/0.1 (+https://github.com/AlexanderKuzikov/CourtPulse)"
	// Таймауты этапов пробы (срез по ревью: худшая проба 72с → 56с)
	DNSTimeoutMs     = 5_000
	ConnectTimeoutMs = 15_000
	TLSTimeoutMs     = 15_000
	HTTPTimeoutMs    = 20_000
)
