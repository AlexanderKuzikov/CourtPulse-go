//go:build !windows

package main

// Окно дашборда через системный WebView (WebKitGTK). Закрытие окна = выход
// (трей только на Windows). Правило knowledge: Navigate на loopback, без SetHtml.

import (
	"fmt"
	"os"

	"github.com/webview/webview_go"
)

// applyWSLWorkarounds — WSLg Xwayland не поддерживает DRI3, и WebKitGTK без GL
// не создаёт окно вообще («failed to get driver name»). Форсируем DRI2/llvmpipe
// ТОЛЬКО в WSL (по WSL_DISTRO_NAME); на реальном Ubuntu не трогаем ничего.
func applyWSLWorkarounds() {
	if os.Getenv("WSL_DISTRO_NAME") == "" {
		return
	}
	if os.Getenv("DISPLAY") == "" {
		os.Setenv("DISPLAY", ":0")
	}
	if os.Getenv("GDK_BACKEND") == "" {
		os.Setenv("GDK_BACKEND", "x11")
	}
	for k, v := range map[string]string{
		"LIBGL_DRI3_DISABLE":    "1",
		"LIBGL_ALWAYS_SOFTWARE": "1",
		"GALLIUM_DRIVER":        "llvmpipe",
	} {
		if os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
}

func runUI(port int) {
	applyWSLWorkarounds()
	w := webview.New(false)
	defer w.Destroy()
	w.SetTitle("CourtPulse — доступность судов Пермского края")
	w.SetSize(1400, 900, webview.HintNone)
	w.Navigate(fmt.Sprintf("http://127.0.0.1:%d", port))
	w.Run()
}
