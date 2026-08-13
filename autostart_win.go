//go:build windows

package main

// Автозапуск мониторинга через реестр HKCU\...\Run (без зависимостей, reg.exe).

import (
	"fmt"
	"os"
	"os/exec"
)

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func installAutostart() string {
	exe, err := os.Executable()
	if err != nil {
		return "ошибка: не определён путь к exe"
	}
	cmdLine := fmt.Sprintf(`"%s" --headless`, exe)
	out, err := exec.Command("reg", "add", runKey, "/v", "CourtPulse", "/t", "REG_SZ", "/d", cmdLine, "/f").CombinedOutput()
	if err != nil {
		return fmt.Sprintf("ошибка: %v (%s)", err, out)
	}
	return "автозапуск включён: мониторинг будет стартовать при входе в систему (без окна)"
}

func uninstallAutostart() string {
	out, err := exec.Command("reg", "delete", runKey, "/v", "CourtPulse", "/f").CombinedOutput()
	if err != nil {
		return fmt.Sprintf("ошибка: %v (%s)", err, out)
	}
	return "автозапуск выключен"
}
