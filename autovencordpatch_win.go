//go:build avp_win

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	checkInterval  = 1 * time.Second
	updateInterval = 6 * time.Hour
	retryCooldown  = 120 * time.Second
)

var branch = "stable"
var lastAttempt time.Time
var lastAttemptVersion string
var lastUpdateCheck time.Time

var suffixes = map[string]string{
	"stable": "",
	"ptb":    "PTB",
	"canary": "Canary",
}

func getDirSize(path string) (int64, error) {
	var size int64

	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return nil
	})

	return size, err
}

func waitForUpdateToFinish(dir string) {
	const (
		checkInterval = 500 * time.Millisecond
		stableTime    = 2 * time.Second
	)

	var lastSize int64
	var stableSince time.Time

	for {
		size, err := getDirSize(dir)
		if err != nil {
			fmt.Println("["+time.Now().Format("2006-01-02 15:04:05")+"] Error checking directory size:", err)
			time.Sleep(checkInterval)
			continue
		}

		fmt.Printf("["+time.Now().Format("2006-01-02 15:04:05")+"] New app directory size: %.2f MB\n", float64(size)/(1024*1024))

		if size != lastSize {
			lastSize = size
			stableSince = time.Now()
		}

		if !stableSince.IsZero() && time.Since(stableSince) >= stableTime {
			return
		}

		time.Sleep(checkInterval)
	}
}

func runInstaller() {
	cmd := exec.Command(filepath.Join(os.Getenv("LOCALAPPDATA"), "bettervencordpatch/vencordinstaller.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	err := cmd.Run()
	if err != nil {
		fmt.Println("["+time.Now().Format("2006-01-02 15:04:05")+"] Failed to run installer:", err)
	}
}

func killDiscord() {
	cmd := exec.Command("C:\\Windows\\System32\\taskkill.exe", "/f", "/im", "Discord"+suffixes[branch]+".exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	err := cmd.Start()
	if err != nil {
		fmt.Println("["+time.Now().Format("2006-01-02 15:04:05")+"] Failed to kill Discord:", err)
	}
}

func startDiscord() {
	cmd := exec.Command(filepath.Join(os.Getenv("LOCALAPPDATA"), "Discord"+suffixes[branch]+"/Update.exe"), "--processStart", "Discord"+suffixes[branch]+".exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	err := cmd.Start()
	if err != nil {
		fmt.Println("["+time.Now().Format("2006-01-02 15:04:05")+"] Failed to start Discord:", err)
	}
}

func vencordBuildHealthy(vencordDir string) bool {
	for _, rel := range []string{"dist/patcher.js", "dist/renderer.js"} {
		data, err := os.ReadFile(filepath.Join(vencordDir, rel))
		if err != nil || !bytes.Contains(data, []byte("NitroSniper")) {
			return false
		}
	}
	return true
}

func ensureVencordBuild() {
	vencordDir := os.Getenv("VENCORD_USER_DATA_DIR")
	if vencordDir == "" || vencordBuildHealthy(vencordDir) {
		return
	}

	prefix := "[" + time.Now().Format("2006-01-02 15:04:05") + "] "
	fmt.Println(prefix + "Local plugins missing from Vencord build, rebuilding from source...")

	cmd := exec.Command("node", "scripts/build/build.mjs", "--require=./scripts/suppressExperimentalWarnings.js")
	cmd.Dir = vencordDir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Println(prefix + "Vencord rebuild failed: " + err.Error() + "\n" + string(output))
		return
	}

	if vencordBuildHealthy(vencordDir) {
		fmt.Println(prefix + "Vencord rebuilt with local plugins.")
	} else {
		fmt.Println(prefix + "Vencord rebuild finished but local plugins are still missing.")
	}
}

func isAppVersion(name string) bool {
	if !strings.HasPrefix(name, "app-") {
		return false
	}
	rest := strings.TrimPrefix(name, "app-")
	if len(rest) == 0 {
		return false
	}
	for _, r := range rest {
		if !((r >= '0' && r <= '9') || r == '.') {
			return false
		}
	}
	return true
}

func latestAppDir(base string) (string, string) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return "", ""
	}
	var best string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || !isAppVersion(name) {
			continue
		}
		if name > best {
			best = name
		}
	}
	if best == "" {
		return "", ""
	}
	return filepath.Join(base, best), best
}

func isVencordPatched(appDir string) bool {
	data, err := os.ReadFile(filepath.Join(appDir, "resources", "app.asar"))
	if err != nil {
		return false
	}
	return len(data) < 1000 && bytes.Contains(data, []byte("require("))
}

func updateVencord() {
	if time.Since(lastUpdateCheck) < updateInterval {
		return
	}
	lastUpdateCheck = time.Now()

	vencordDir := os.Getenv("VENCORD_USER_DATA_DIR")
	if vencordDir == "" {
		return
	}

	prefix := "[" + time.Now().Format("2006-01-02 15:04:05") + "] "
	attr := &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	env := append(os.Environ(), "VENCORD_USER_DATA_DIR="+vencordDir)

	cmd := exec.Command("git", "fetch", "origin")
	cmd.Dir = vencordDir
	cmd.Env = env
	cmd.SysProcAttr = attr
	if err := cmd.Run(); err != nil {
		fmt.Println(prefix + "Vencord update check failed: " + err.Error())
		return
	}

	out, err := exec.Command("git", "rev-list", "--count", "HEAD..origin/main").Output()
	behind := strings.TrimSpace(string(out))
	if err != nil || behind == "0" {
		return
	}
	if _, err := strconv.Atoi(behind); err != nil {
		return
	}

	fmt.Println(prefix + "Updating local Vencord (" + behind + " commit(s) behind)...")

	steps := [][]string{
		{"git", "pull", "--ff-only"},
		{"pnpm.cmd", "install", "--frozen-lockfile"},
		{"pnpm.cmd", "build"},
	}
	for _, step := range steps {
		cmd := exec.Command(step[0], step[1:]...)
		cmd.Dir = vencordDir
		cmd.Env = env
		cmd.SysProcAttr = attr
		output, err := cmd.CombinedOutput()
		if err != nil {
			fmt.Println(prefix + "Vencord update step " + strings.Join(step, " ") + " failed: " + err.Error() + "\n" + string(output))
			return
		}
	}

	fmt.Println(prefix + "Vencord updated and rebuilt with local plugins.")
}

func watchDiscord(discordPath string) {
	for {
		updateVencord()

		appDir, version := latestAppDir(discordPath)
		needAttempt := false
		if appDir != "" && !isVencordPatched(appDir) {
			needAttempt = version != lastAttemptVersion || time.Since(lastAttempt) > retryCooldown
		}
		if needAttempt {
			prefix := "[" + time.Now().Format("2006-01-02 15:04:05") + "] "
			fmt.Println(prefix + "New unpatched Discord build: " + version)

			lastAttemptVersion = version
			lastAttempt = time.Now()

			waitForUpdateToFinish(appDir)
			if !isVencordPatched(appDir) {
				killDiscord()
				time.Sleep(1 * time.Second)
				ensureVencordBuild()
				runInstaller()
				startDiscord()
				fmt.Println(prefix + "Re-applied Vencord to " + version)
			}
		}
		time.Sleep(5 * time.Second)
	}
}

func main() {
	discordPath := filepath.Join(os.Getenv("LOCALAPPDATA"), "Discord"+suffixes[branch])
	fmt.Println(discordPath)
	for {
		watchDiscord(discordPath)
	}
}
