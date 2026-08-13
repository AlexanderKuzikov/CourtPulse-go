//go:build windows

package main

// Трей-иконка через Shell_NotifyIcon (чистый syscall, без зависимостей).
// Меню: «Показать дашборд» / «Выход». Левый клик — показать окно.
// Иконка — ресурс ID 1 из exe (генерируется rsrc из icon.ico).

import (
	"syscall"
	"unsafe"
)

var (
	user32  = syscall.NewLazyDLL("user32.dll")
	shell32 = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procLoadIconW              = user32.NewProc("LoadIconW")
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")

	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmApp            = 0x8000
	msgTrayCallback  = wmApp + 1
	msgTrayQuit      = wmApp + 2
	msgTaskbarCreated = wmApp + 3

	wmLButtonUp     = 0x0202
	wmRButtonUp     = 0x0205
	wmContextMenu   = 0x007B

	nimAdd    = 0
	nimModify = 1
	nimDelete = 2
	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4

	tpmReturnCmd = 0x0100

	menuShow = 1001
	menuExit = 1002
)

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type notifyIconDataW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         syscall.GUID
	HBalloonIcon     uintptr
}

type msg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

type point struct{ X, Y int32 }

var (
	trayHwnd   uintptr
	trayData   notifyIconDataW
	trayShowFn func()
	trayExitFn func()
	taskbarMsg uintptr
)

func utf16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func utf16(s string) []uint16 {
	p, _ := syscall.UTF16FromString(s)
	return p
}

func trayWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	switch uMsg {
	case msgTrayCallback:
		switch uint32(lParam) {
		case wmLButtonUp:
			if trayShowFn != nil {
				trayShowFn()
			}
		case wmRButtonUp, wmContextMenu:
			showTrayMenu()
		}
	case msgTrayQuit:
		procDestroyWindow.Call(hwnd)
	case uint32(taskbarMsg): // панель задач перезапустилась — вернуть иконку
		procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&trayData)))
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return r
}

func showTrayMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	procSetForegroundWindow.Call(trayHwnd)
	procAppendMenuW.Call(menu, 0, menuShow, uintptr(unsafe.Pointer(utf16Ptr("Показать дашборд"))))
	procAppendMenuW.Call(menu, 0, menuExit, uintptr(unsafe.Pointer(utf16Ptr("Выход"))))
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, trayHwnd, 0)
	procDestroyMenu.Call(menu)
	switch cmd {
	case menuShow:
		if trayShowFn != nil {
			trayShowFn()
		}
	case menuExit:
		if trayExitFn != nil {
			trayExitFn()
		}
	}
}

// trayInit — скрытое окно-приёмник + иконка (иконка = ресурс ID 1 из exe).
func trayInit(showFn, exitFn func()) error {
	trayShowFn = showFn
	trayExitFn = exitFn

	hInst, _, _ := procGetModuleHandleW.Call(0)

	clsName := utf16Ptr("CourtPulseTrayWnd")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(trayWndProc),
		HInstance:     hInst,
		LpszClassName: clsName,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(clsName)), uintptr(unsafe.Pointer(utf16Ptr("CourtPulse"))),
		0, 0, 0, 0, 0, 0, 0, hInst, 0)
	trayHwnd = hwnd

	taskbarName := utf16Ptr("TaskbarCreated")
	taskbarMsg, _, _ = procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(taskbarName)))

	icon, _, _ := procLoadIconW.Call(hInst, 1) // MAKEINTRESOURCE(1) — иконка из rsrc

	trayData = notifyIconDataW{
		CbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		HWnd:             trayHwnd,
		UID:              1,
		UFlags:           nifMessage | nifIcon | nifTip,
		UCallbackMessage: msgTrayCallback,
		HIcon:            icon,
	}
	copy(trayData.SzTip[:], utf16("CourtPulse — доступность судов"))
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&trayData)))
	return nil
}

// trayRun — цикл сообщений скрытого окна (блокирующий, вызывать в горутине).
func trayRun() {
	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if r == 0 { // WM_QUIT
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// trayDestroy — убрать иконку.
func trayDestroy() {
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&trayData)))
}
