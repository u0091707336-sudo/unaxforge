//go:build !windows

// Development stub: lets the UI run with sample data on Linux.
package main

import "fmt"

func openTarget(t, d string) bool { fmt.Println("launch", t); return true }
func freeSpace() uint64           { return 512 << 30 }
func pickExe() string             { return "" }
func install([]byte, bool) bool   { return false }
func startUpdate(p string) bool   { fmt.Println("update", p); return true }
func uninstall()                  {}
func openWindow(u string)         { fmt.Println(u) }
func scanAll() []Game {
	var g []Game
	for _, n := range []string{"Hollow Knight", "Terraria", "ELDEN RING", "Stardew Valley", "Celeste", "Portal 2", "Hades"} {
		g = append(g, newGame(n, "Steam", "steam://rungameid/"+n, ""))
	}
	return append(g, newGame("Minecraft Launcher", "Windows", "x", ""), newGame("Genshin Impact", "Epic", "y", ""))
}

