// Verify the embedded dashboard and build the OpenClaw plugin before cross-compiling the CLI.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func main() {
	dashboardOnly := flag.Bool("dashboard-only", false, "Prepare the dashboard without cross-compiling")
	monitorDist := flag.String("monitor-dist", "", "Import compiled files from a Navstick Monitor dist directory")
	flag.Parse()
	bundle := filepath.Join("internal", "dashboard", "dashboard")
	if *monitorDist != "" {
		if err := copyDashboard(*monitorDist, bundle); err != nil {
			fail(fmt.Errorf("import Monitor dashboard: %w", err))
		}
	}
	if err := checkDashboard(bundle, "dashboard.html"); err != nil {
		fail(fmt.Errorf("embedded Monitor dashboard: %w", err))
	}
	if *dashboardOnly {
		fmt.Println("Navstick Monitor dashboard ready in", bundle)
		return
	}
	version, err := os.ReadFile("VERSION")
	if err != nil {
		fail(err)
	}
	ldflags := "-X main.version=" + strings.TrimSpace(string(version))
	toolBin, err := filepath.Abs(filepath.Join(".tools", "bin"))
	if err != nil {
		fail(err)
	}
	fmt.Println("Building plugins/openclaw")
	// #nosec G204 -- Fixed executable, arguments and project-owned directory.
	cmd := exec.Command("bun", "run", "build")
	cmd.Dir = "plugins/openclaw"
	for _, env := range os.Environ() {
		key, _, _ := strings.Cut(env, "=")
		if !strings.EqualFold(key, "PATH") {
			cmd.Env = append(cmd.Env, env)
		}
	}
	cmd.Env = append(cmd.Env, "PATH="+toolBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fail(fmt.Errorf("build plugins/openclaw: %w", err))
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
			// #nosec G204 -- Fixed executable; version comes from the repository and no shell is used.
			cmd := exec.Command("go", "build", "-trimpath", "-ldflags", ldflags, "-o", output, "./cmd/pinchtab")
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

func checkDashboard(root, html string) error {
	entry, err := os.ReadFile(filepath.Join(root, html))
	if err != nil {
		return err
	}
	matches := regexp.MustCompile(`(?:src|href)="/dashboard/(assets/[A-Za-z0-9_.-]+)"`).FindAllSubmatch(entry, -1)
	if len(matches) == 0 {
		return fmt.Errorf("%s references no /dashboard/assets/ files", html)
	}
	files := []string{"favicon.png"}
	for _, match := range matches {
		files = append(files, string(match[1]))
	}
	for _, file := range files {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("invalid dashboard asset: %s", file)
		}
	}
	return nil
}

func copyDashboard(source, destination string) error {
	var err error
	source, err = resolvedPath(source)
	if err != nil {
		return err
	}
	destination, err = resolvedPath(destination)
	if err != nil {
		return err
	}
	if within(source, destination) || within(destination, source) {
		return fmt.Errorf("Monitor dist and embedded dashboard must be separate directories")
	}
	if err := checkDashboard(source, "index.html"); err != nil {
		return err
	}

	staging, err := os.MkdirTemp(filepath.Dir(destination), ".monitor-import-")
	if err != nil {
		return err
	}
	clean := true
	defer func() {
		if clean {
			_ = os.RemoveAll(staging)
		}
	}()
	next := filepath.Join(staging, "next")
	if err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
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
		target := filepath.Join(next, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("not a regular Monitor file: %s", path)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, content, 0644)
	}); err != nil {
		return err
	}
	if err := checkDashboard(next, "dashboard.html"); err != nil {
		return err
	}

	previous := filepath.Join(staging, "previous")
	if err := os.Rename(destination, previous); err != nil {
		return err
	}
	if err := os.Rename(next, destination); err != nil {
		if restoreErr := os.Rename(previous, destination); restoreErr != nil {
			clean = false
			return fmt.Errorf("replace dashboard: %w; restore %s: %v", err, previous, restoreErr)
		}
		return err
	}
	return nil
}

func resolvedPath(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(resolved)
}

func within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func fail(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
