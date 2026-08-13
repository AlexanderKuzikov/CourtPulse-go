//go:build !windows

package main

// Автозапуск через ~/.config/autostart/courtpulse.desktop (XDG autostart).

import (
	"fmt"
	"os"
	"path/filepath"
)

func installAutostart() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "ошибка: не определён HOME"
	}
	exe, err := os.Executable()
	if err != nil {
		return "ошибка: не определён путь к бинарнику"
	}
	dir := filepath.Join(home, ".config", "autostart")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Sprintf("ошибка: %v", err)
	}
	content := "[Desktop Entry]\nType=Application\nName=CourtPulse\nComment=Мониторинг доступности судов\nExec=" + exe + " --headless\nX-GNOME-Autostart-enabled=true\n"
	if err := os.WriteFile(filepath.Join(dir, "courtpulse.desktop"), []byte(content), 0o644); err != nil {
		return fmt.Sprintf("ошибка: %v", err)
	}
	return "автозапуск включён: ~/.config/autostart/courtpulse.desktop (мониторинг без окна)"
}

func uninstallAutostart() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "ошибка: не определён HOME"
	}
	os.Remove(filepath.Join(home, ".config", "autostart", "courtpulse.desktop"))
	return "автозапуск выключен"
}
