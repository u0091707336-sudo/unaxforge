//go:build windows

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	shell32      = syscall.NewLazyDLL("shell32.dll")
	user32       = syscall.NewLazyDLL("user32.dll")
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	shellExecute = shell32.NewProc("ShellExecuteW")
	messageBox   = user32.NewProc("MessageBoxW")
	diskFree     = kernel32.NewProc("GetDiskFreeSpaceExW")
)

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func openTarget(target, dir string) bool {
	var d *uint16
	if dir != "" {
		d = wide(dir)
	}
	r, _, _ := shellExecute.Call(0, uintptr(unsafe.Pointer(wide("open"))), uintptr(unsafe.Pointer(wide(target))), 0, uintptr(unsafe.Pointer(d)), 1)
	return r > 32
}

func ask(text string) bool {
	r, _, _ := messageBox.Call(0, uintptr(unsafe.Pointer(wide(text))), uintptr(unsafe.Pointer(wide("UnaxForge"))), 0x24)
	return r == 6
}

func alert(text string) {
	messageBox.Call(0, uintptr(unsafe.Pointer(wide(text))), uintptr(unsafe.Pointer(wide("UnaxForge"))), 0x30)
}

func freeSpace() uint64 {
	var free uint64
	drive := os.Getenv("SystemDrive") + `\`
	diskFree.Call(uintptr(unsafe.Pointer(wide(drive))), uintptr(unsafe.Pointer(&free)), 0, 0)
	return free
}

func powershell(script string, env ...string) string {
	c := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command",
		"[Console]::OutputEncoding=[Text.Encoding]::UTF8;"+script)
	c.Env = append(os.Environ(), env...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, _ := c.Output()
	return strings.TrimSpace(string(out))
}

func pickExe() string {
	return powershell(`Add-Type -AssemblyName System.Windows.Forms;` +
		`$o=New-Object Windows.Forms.Form -Property @{TopMost=$true};` +
		`$d=New-Object Windows.Forms.OpenFileDialog;$d.Filter='Games (*.exe;*.lnk;*.url)|*.exe;*.lnk;*.url';` +
		`if($d.ShowDialog($o) -eq 'OK'){$d.FileName}`)
}

// --- registry ---

func regOpen(root syscall.Handle, path string) (syscall.Handle, bool) {
	var h syscall.Handle
	err := syscall.RegOpenKeyEx(root, wide(path), 0, syscall.KEY_READ, &h)
	return h, err == nil
}

func regString(root syscall.Handle, path, name string) string {
	h, ok := regOpen(root, path)
	if !ok {
		return ""
	}
	defer syscall.RegCloseKey(h)
	var buf [2048]uint16
	var typ uint32
	n := uint32(len(buf) * 2)
	if syscall.RegQueryValueEx(h, wide(name), nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}

func regSubkeys(root syscall.Handle, path string) (out []string) {
	h, ok := regOpen(root, path)
	if !ok {
		return
	}
	defer syscall.RegCloseKey(h)
	for i := uint32(0); ; i++ {
		var buf [256]uint16
		n := uint32(len(buf))
		if syscall.RegEnumKeyEx(h, i, &buf[0], &n, nil, nil, nil, nil) != nil {
			return
		}
		out = append(out, syscall.UTF16ToString(buf[:n]))
	}
}

// --- scan ---

func scanGOG() (games []Game) {
	base := `SOFTWARE\WOW6432Node\GOG.com\Games`
	for _, id := range regSubkeys(syscall.HKEY_LOCAL_MACHINE, base) {
		k := base + `\` + id
		get := func(n string) string { return regString(syscall.HKEY_LOCAL_MACHINE, k, n) }
		name, exe := get("gameName"), get("exe")
		if name != "" && exe != "" && get("dependsOn") == "" {
			if _, err := os.Stat(exe); err == nil {
				games = append(games, newGame(name, "GOG", exe, get("workingDir")))
			}
		}
	}
	return
}

func scanUbisoft() (games []Game) {
	base := `SOFTWARE\WOW6432Node\Ubisoft\Launcher\Installs`
	for _, id := range regSubkeys(syscall.HKEY_LOCAL_MACHINE, base) {
		dir := regString(syscall.HKEY_LOCAL_MACHINE, base+`\`+id, "InstallDir")
		if _, err := os.Stat(dir); dir != "" && err == nil {
			games = append(games, newGame(filepath.Base(filepath.Clean(dir)), "Ubisoft", "uplay://launch/"+id+"/0", ""))
		}
	}
	return
}

func scanAll() []Game {
	steam := regString(syscall.HKEY_CURRENT_USER, `Software\Valve\Steam`, "SteamPath")
	var all []Game
	all = append(all, scanSteam(filepath.FromSlash(steam))...)
	all = append(all, scanEpic(filepath.Join(os.Getenv("ProgramData"), "Epic", "EpicGamesLauncher", "Data", "Manifests"))...)
	all = append(all, scanGOG()...)
	all = append(all, scanUbisoft()...)
	var apps []startApp
	json.Unmarshal([]byte(powershell(`ConvertTo-Json -Compress @(Get-StartApps | Select-Object Name,AppID)`)), &apps)
	return append(all, matchStartApps(apps)...)
}

// --- install & window ---

// closeInstalled stops the running old version and its window. The window
// uses a private browser profile, so the user's own browser is not touched.
func closeInstalled(dest string) {
	powershell(`Get-Process UnaxForge -ErrorAction SilentlyContinue | Where-Object {$_.Path -eq $env:UF_EXE} | Stop-Process -Force;`+
		`$w=Join-Path $env:LOCALAPPDATA 'UnaxForge\window';`+
		`Get-CimInstance Win32_Process -Filter "Name='msedge.exe' OR Name='chrome.exe'" | Where-Object {$_.CommandLine -and $_.CommandLine.Contains($w)} | ForEach-Object {Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue}`,
		"UF_EXE="+dest)
}

// install copies the app to the user profile (no admin rights needed).
func install(icon []byte, updating bool) bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "UnaxForge")
	dest := filepath.Join(dir, "UnaxForge.exe")
	if strings.EqualFold(self, dest) {
		return false
	}
	question := "¿Instalar UnaxForge en este PC?\nInstall UnaxForge on this PC?\n\nSí/Yes: instalar con acceso directo.\nNo: abrir sin instalar / run without installing."
	if _, err := os.Stat(dest); err == nil {
		question = "Ya tienes UnaxForge instalado. ¿Reemplazarlo por esta versión?\nReplace the installed UnaxForge with this version?\n\nTus juegos y mods se conservan / Your games and mods are kept."
	}
	if !updating && !ask(question) { // updating: already accepted in the app
		return false
	}
	data, err := os.ReadFile(self)
	if err != nil || os.MkdirAll(dir, 0o755) != nil {
		return false
	}
	closeInstalled(dest)
	// Windows can take a moment to release the old file
	for try := 0; ; try++ {
		if err = os.WriteFile(dest, data, 0o755); err == nil {
			break
		}
		if try == 20 {
			alert("No se pudo reemplazar la versión anterior. Reinicia el PC y vuelve a probar.\nCould not replace the old version. Restart the PC and try again.")
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
	ico := filepath.Join(dir, "icon.ico")
	os.WriteFile(ico, icon, 0o644)
	powershell(`$s=New-Object -ComObject WScript.Shell;`+
		`foreach($f in 'Desktop','Programs'){$l=$s.CreateShortcut((Join-Path ([Environment]::GetFolderPath($f)) 'UnaxForge.lnk'));`+
		`$l.TargetPath=$env:UF_EXE;$l.IconLocation=$env:UF_ICO;$l.Save()};`+
		`$k='HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\UnaxForge';New-Item $k -Force|Out-Null;`+
		`Set-ItemProperty $k DisplayName 'UnaxForge';Set-ItemProperty $k DisplayIcon $env:UF_ICO;`+
		`Set-ItemProperty $k UninstallString ('"'+$env:UF_EXE+'" --uninstall')`,
		"UF_EXE="+dest, "UF_ICO="+ico)
	return exec.Command(dest).Start() == nil
}

// startUpdate runs the downloaded version, which replaces this one.
func startUpdate(path string) bool { return exec.Command(path, "--update").Start() == nil }

func uninstall() {
	if !ask("¿Desinstalar UnaxForge?\nUninstall UnaxForge?") {
		return
	}
	powershell(`foreach($f in 'Desktop','Programs'){Remove-Item (Join-Path ([Environment]::GetFolderPath($f)) 'UnaxForge.lnk') -ErrorAction SilentlyContinue};` +
		`Remove-Item 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\UnaxForge' -ErrorAction SilentlyContinue`)
	// a running exe cannot delete itself, so do it a moment later
	c := exec.Command("powershell.exe", "-NoProfile", "-Command", `Start-Sleep 2; Remove-Item -Recurse -Force (Join-Path $env:LOCALAPPDATA 'UnaxForge')`)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	c.Dir = os.TempDir()
	c.Start()
}

func openWindow(u string) {
	profile := filepath.Join(os.Getenv("LOCALAPPDATA"), "UnaxForge", "window")
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
		for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			p := filepath.Join(base, rel)
			if _, err := os.Stat(p); err == nil {
				if exec.Command(p, "--app="+u, "--user-data-dir="+profile, "--window-size=1280,780", "--no-first-run", "--no-default-browser-check").Start() == nil {
					return
				}
			}
		}
	}
	openTarget(u, "")
}

