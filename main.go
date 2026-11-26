package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"charm.land/lipgloss/v2"
	"golang.org/x/sys/unix"
)

var (
	infoStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#8aadf4"))
	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#a6da95"))
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#ed8796"))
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

// printHelp renders the help page
func printHelp() {
	fmt.Printf("\n%s — %s\n\n", nameStyle.Render("ptr"), "keyboard pointer control for wayland")
	fmt.Println(sectionStyle.Render("USAGE:"))
	fmt.Printf("  %s\n\n", cmdStyle.Render("ptr [-fine <px>] [-fast <px>] [-fine-speed <px/s>] [-fast-speed <px/s>]"))
	fmt.Println(sectionStyle.Render("OPTIONS:"))
	fmt.Printf("  %s  %s\n", flagStyle.Render("-fine <px>       "), "fine step on tap, default 4")
	fmt.Printf("  %s  %s\n", flagStyle.Render("-fast <px>       "), "fast step on tap, default 50")
	fmt.Printf("  %s  %s\n", flagStyle.Render("-fine-speed <px/s>"), "fine speed while held, default 320")
	fmt.Printf("  %s  %s\n", flagStyle.Render("-fast-speed <px/s>"), "fast speed while held, default 1300")
	fmt.Printf("  %s  %s\n", flagStyle.Render("-help            "), "show this help")
	fmt.Println()
	fmt.Println(sectionStyle.Render("KEYS:"))
	fmt.Printf("  %s  %s\n", flagStyle.Render("wasd   "), "move cursor, fine")
	fmt.Printf("  %s  %s\n", flagStyle.Render("hjkl   "), "move cursor, fast")
	fmt.Printf("  %s  %s\n", flagStyle.Render("space  "), "left click")
	fmt.Printf("  %s  %s\n", flagStyle.Render("esc, q "), "quit")
	fmt.Println()
}

// parseFlags reads the command line and returns the session config
func parseFlags(args []string) (config, error) {
	fs := flag.NewFlagSet("ptr", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	fine := fs.Float64("fine", 4, "fine step in pixels on tap")
	fast := fs.Float64("fast", 50, "fast step in pixels on tap")
	fineSpeed := fs.Float64("fine-speed", 320, "fine speed in pixels per second while held")
	fastSpeed := fs.Float64("fast-speed", 1300, "fast speed in pixels per second while held")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if *fine <= 0 {
		return config{}, errors.New("-fine must be greater than 0")
	}
	if *fast <= 0 {
		return config{}, errors.New("-fast must be greater than 0")
	}
	if *fineSpeed <= 0 {
		return config{}, errors.New("-fine-speed must be greater than 0")
	}
	if *fastSpeed <= 0 {
		return config{}, errors.New("-fast-speed must be greater than 0")
	}
	return config{fineStep: *fine, fastStep: *fast, fineSpeed: *fineSpeed, fastSpeed: *fastSpeed}, nil
}

func main() {
	lockFD, err := acquireLock()
	if err != nil {
		logError(err.Error())
		os.Exit(1)
	}
	defer unix.Close(lockFD)
	cfg, err := parseFlags(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		printHelp()
		os.Exit(0)
	}
	if err != nil {
		logError(err.Error())
		printHelp()
		os.Exit(1)
	}
	if err := run(cfg); err != nil {
		logError(err.Error())
		os.Exit(1)
	}
	logSuccess("已退出")
}
