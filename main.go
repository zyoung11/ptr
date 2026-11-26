package main

import (
	"fmt"
	"os"

	"charm.land/lipgloss/v2"
	"golang.org/x/sys/unix"
)

var (
	infoStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#8aadf4"))
	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#a6da95"))
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#ed8796"))
	warnStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#eed49f"))
	sectionStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#c6a0f6")).Bold(true)
	nameStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#8aadf4")).Bold(true)
	cmdStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#8aadf4"))
	flagStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#eed49f"))
)

// logInfo prints a status message
func logInfo(msg string) { fmt.Println(infoStyle.Render("[i] " + msg)) }

// logSuccess prints a success message
func logSuccess(msg string) { fmt.Println(successStyle.Render("[+] " + msg)) }

// logError prints an error message
func logError(msg string) { fmt.Println(errorStyle.Render("[-] " + msg)) }

// logWarn prints a warning message
func logWarn(msg string) { fmt.Println(warnStyle.Render("[!] " + msg)) }

// printHelp renders the help page
func printHelp() {
	fmt.Printf("\n%s — %s\n\n", nameStyle.Render("ptr"), "keyboard pointer control for wayland")
	fmt.Println(sectionStyle.Render("USAGE:"))
	fmt.Printf("  %s\n\n", cmdStyle.Render("ptr"))
	fmt.Println(sectionStyle.Render("KEYS (DEFAULT):"))
	fmt.Printf("  %s  %s\n", flagStyle.Render("wasd        "), "move cursor, slow")
	fmt.Printf("  %s  %s\n", flagStyle.Render("shift+wasd  "), "move cursor, fast")
	fmt.Printf("  %s  %s\n", flagStyle.Render("space, h    "), "left click, hold and move to drag")
	fmt.Printf("  %s  %s\n", flagStyle.Render("shift+space "), "right click")
	fmt.Printf("  %s  %s\n", flagStyle.Render("l           "), "right click")
	fmt.Printf("  %s  %s\n", flagStyle.Render("i           "), "middle click")
	fmt.Printf("  %s  %s\n", flagStyle.Render("j, k        "), "scroll down and up")
	fmt.Printf("  %s  %s\n", flagStyle.Render("shift+j, k  "), "scroll fast")
	fmt.Printf("  %s  %s\n", flagStyle.Render("esc, q      "), "quit")
	fmt.Println()
	fmt.Println(sectionStyle.Render("CONFIG:"))
	fmt.Printf("  %s  %s\n", flagStyle.Render("file "), cmdStyle.Render("~/.config/ptr/config.json"))
	fmt.Printf("  %s  %s\n", flagStyle.Render("holds"), "bindings, speeds, acceleration")
	fmt.Printf("  %s  %s\n", flagStyle.Render("error"), "falls back to the defaults")
	fmt.Println()
}

func main() {
	for _, arg := range os.Args[1:] {
		if arg == "-help" || arg == "-h" || arg == "--help" {
			printHelp()
			os.Exit(0)
		}
		logError("未知参数 " + arg)
		printHelp()
		os.Exit(1)
	}
	lockFD, err := acquireLock()
	if err != nil {
		logError(err.Error())
		os.Exit(1)
	}
	defer unix.Close(lockFD)
	cfg, path, created, err := loadConfig()
	if err != nil {
		logWarn(err.Error() + " (" + path + ")，使用默认配置")
		cfg = defaultConfig()
	}
	rt, err := cfg.resolve()
	if err != nil {
		logWarn("配置无效: " + err.Error() + " (" + path + ")，使用默认配置")
		rt, _ = defaultConfig().resolve()
	}
	if created {
		logSuccess("已创建默认配置 " + path)
	}
	if err := run(rt); err != nil {
		logError(err.Error())
		os.Exit(1)
	}
	logSuccess("已退出")
}
