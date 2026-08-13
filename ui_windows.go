//go:build windows

package main

// Окно дашборда (WebView2) + трей: закрытие окна = сворачивание в трей,
// мониторинг продолжается. «Показать дашборд» / «Выход» — из меню трея.
//
// ВАЖНО (Win32 + Go): окно привязано к потоку создания. Go-горутина может
// мигрировать между потоками ОС между cgo-вызовами (New → Run) — окно тогда
// не получает сообщений и «Не отвечает». Фикс: runtime.LockOSThread().

import (
	"fmt"
	"runtime"
	"sync"

	"github.com/webview/webview_go"
)

var (
	uiMu   sync.Mutex
	uiPort int
)

// runUI блокирует, пока пользователь не выйдет через трей.
func runUI(port int) {
	uiPort = port
	quit := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := trayInit(showWindow, func() { close(quit) }); err != nil {
			return
		}
		trayRun()
	}()
	showWindow()
	<-quit
	trayDestroy()
}

func showWindow() {
	uiMu.Lock()
	defer uiMu.Unlock()
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		w := webview.New(false)
		w.SetTitle("CourtPulse — доступность судов Пермского края")
		w.SetSize(1400, 900, webview.HintNone)
		w.Navigate(fmt.Sprintf("http://127.0.0.1:%d", uiPort))
		w.Run() // возвращается при закрытии окна — приложение живёт в трее
		w.Destroy()
	}()
}
