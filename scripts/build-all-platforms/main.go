// Build the dashboard and OpenClaw plugin before cross-compiling the CLI.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	dashboardOnly := flag.Bool("dashboard-only", false, "Build and embed only the dashboard")
	flag.Parse()
	toolBin, err := filepath.Abs(filepath.Join(".tools", "bin"))
	if err != nil {
		fail(err)
	}
	directories := []string{"dashboard"}
	if !*dashboardOnly {
		directories = append(directories, "plugins/openclaw")
	}
	for _, dir := range directories {
		fmt.Println("Building", dir)
		// #nosec G204 -- Fixed executable, arguments and project-owned directories.
		cmd := exec.Command("bun", "run", "build")
		cmd.Dir = dir
		for _, env := range os.Environ() {
			key, _, _ := strings.Cut(env, "=")
			if !strings.EqualFold(key, "PATH") {
				cmd.Env = append(cmd.Env, env)
			}
		}
		cmd.Env = append(cmd.Env, "PATH="+toolBin+string(os.PathListSeparator)+os.Getenv("PATH"))
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fail(fmt.Errorf("build %s: %w", dir, err))
		}
	}
	if err := copyDashboard(); err != nil {
		fail(fmt.Errorf("embed dashboard: %w", err))
	}
	if *dashboardOnly {
		fmt.Println("Build complete: dashboard embedded in internal/dashboard/dashboard/")
		return
	}
	for _, targetOS := range []string{"windows", "linux", "darwin"} {
		for _, arch := range []string{"amd64", "arm64"} {
			name := "pinchtab"
			if targetOS == "windows" {
				name += ".exe"
			}
			output := filepath.Join("bin", targetOS+"-"+arch, name)
			if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
				fail(err)
			}
			// #nosec G204 -- Fixed executable and build flags; output is derived only from the literal OS/architecture lists above. No shell or user input is used.
			cmd := exec.Command("go", "build", "-trimpath", "-o", output, "./cmd/pinchtab")
			for _, env := range os.Environ() {
				key, _, _ := strings.Cut(env, "=")
				switch strings.ToUpper(key) {
				case "GOOS", "GOARCH", "CGO_ENABLED":
					continue
				}
				cmd.Env = append(cmd.Env, env)
			}
			cmd.Env = append(cmd.Env, "GOOS="+targetOS, "GOARCH="+arch, "CGO_ENABLED=0")
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			fmt.Println("Building", targetOS+"/"+arch, "->", output)
			if err := cmd.Run(); err != nil {
				fail(err)
			}
			info, err := os.Stat(output)
			if err != nil {
				fail(err)
			}
			if info.Size() == 0 {
				fail(fmt.Errorf("empty executable: %s", output))
			}
		}
	}
	fmt.Println("Build complete: dashboard, OpenClaw plugin and six executables in bin/")
}

func copyDashboard() error {
	source := filepath.Join("dashboard", "dist")
	destination := filepath.Join("internal", "dashboard", "dashboard")
	if _, err := os.Stat(filepath.Join(source, "index.html")); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(destination, "assets")); err != nil {
		return err
	}
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if relative == "index.html" {
			relative = "dashboard.html"
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, content, 0644)
	})
}

func fail(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
