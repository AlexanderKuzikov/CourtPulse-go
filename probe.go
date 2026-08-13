package main

// Проба доступности: DNS → TCP+TLS → HTTP GET /. Один коннект на пробу
// (в Node было два: фазы мерялись на первом, HTTP шёл вторым).
// Порт src/probe.ts со всеми фиксами ревью: абсолютный HTTP-дедлайн,
// классификация по типу ошибки (deadline ≠ обрыв), никаких keep-alive.

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"time"
)

const probePort = "443"

type probeTimings struct {
	connectMs, tlsMs int64
}

// classifyHTTP — чистая функция для тестов.
func classifyHTTP(code int) string {
	switch {
	case code == 403 || code == 429:
		return "BANNED"
	case code >= 200 && code < 400:
		return "OK"
	default:
		return "HTTP_ERR"
	}
}

// isTimeout — таймаут/дедлайн (Client.Timeout, context deadline), а не обрыв соединения.
func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// ProbeCourt — полная проба одного суда. Всегда возвращает результат (не ошибку).
func ProbeCourt(ctx context.Context, code, host string) ProbeResult {
	start := time.Now()
	res := ProbeResult{TS: start.UnixMilli(), Code: code, Host: host}

	// 1. DNS
	{
		dctx, cancel := context.WithTimeout(ctx, DNSTimeoutMs*time.Millisecond)
		dnsStart := time.Now()
		_, err := net.DefaultResolver.LookupHost(dctx, host)
		cancel()
		if err != nil {
			res.Status = "DNS_FAIL"
			res.TotalMs = time.Since(start).Milliseconds()
			return res
		}
		res.DNSMs = ptr(time.Since(dnsStart).Milliseconds())
	}

	// 2+3. TCP+TLS и 4. HTTP — один транспорт (вторая фаза меряет connect/tls)
	timing := &probeTimings{}
	dialer := &net.Dialer{Timeout: ConnectTimeoutMs * time.Millisecond}
	tr := &http.Transport{
		DisableKeepAlives: true, // как agent:false в Node — не держим сокеты
		DialTLSContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			raw, err := dialer.DialContext(ctx, network, net.JoinHostPort(host, probePort))
			if err != nil {
				return nil, err
			}
			tlsConn := tls.Client(raw, &tls.Config{ServerName: host, InsecureSkipVerify: true})
			// Кривые сертификаты ГАС — InsecureSkipVerify осознанно
			tStart := time.Now()
			if err := tlsConn.HandshakeContext(ctx); err != nil {
				raw.Close()
				return nil, err
			}
			timing.tlsMs = time.Since(tStart).Milliseconds()
			return tlsConn, nil
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{
		Transport: tr,
		Timeout:   HTTPTimeoutMs * time.Millisecond, // абсолютный дедлайн (фикс #3)
		// 3xx = OK по факту ответа (как в Node: 200 ≤ code < 400), за редиректом не идём
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	req, err := http.NewRequestWithContext(ctx, "GET", "https://"+host+"/", nil)
	if err != nil {
		res.Status = "HTTP_ERR"
		res.TotalMs = time.Since(start).Milliseconds()
		return res
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
	req.Header.Set("Accept-Language", "ru,en;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		res.TotalMs = time.Since(start).Milliseconds()
		if isTimeout(err) {
			res.Status = "TIMEOUT"
		} else {
			res.Status = "HTTP_ERR"
		}
		return res
	}
	defer resp.Body.Close()

	httpCode := resp.StatusCode
	var bytes int64
	if httpCode >= 200 && httpCode < 400 {
		// Считаем байты тела (лимит 2 МБ — экономим трафик, память не растёт)
		n, _ := io.Copy(io.Discard, io.LimitReader(resp.Body, 2_000_000))
		bytes = n
	} else {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	}
	res.HTTPCode = ptr(httpCode)
	res.Bytes = ptr(bytes)
	res.ConnectMs = ptr(timing.connectMs)
	res.TLSMs = ptr(timing.tlsMs)
	res.Status = classifyHTTP(httpCode)
	res.TotalMs = time.Since(start).Milliseconds()
	return res
}

func ptr[T any](v T) *T { return &v }
