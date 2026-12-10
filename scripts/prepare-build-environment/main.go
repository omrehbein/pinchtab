// Prepare project-local build tools and existing locked dependencies.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func main() {
	check := flag.Bool("check", false, "Check prerequisites without installing anything")
	flag.Parse()
	for _, tool := range []string{"go", "bun", "npm"} {
		if _, err := exec.LookPath(tool); err != nil {
			fail(fmt.Errorf("required tool %s: %w", tool, err))
		}
	}
	for _, path := range []string{"go.mod", "dashboard/bun.lock", "plugins/openclaw/package-lock.json"} {
		if _, err := os.Stat(path); err != nil {
			fail(fmt.Errorf("run from the project root; required input %s: %w", path, err))
		}
	}
	bin, err := filepath.Abs(filepath.Join(".tools", "bin"))
	if err != nil {
		fail(err)
	}
	if *check {
		fmt.Println("Prerequisites found. Preparation installs tygo v0.2.21 into", bin)
		fmt.Println("No tools or dependencies installed; dependency readiness is not verified.")
		return
	}
	if err := os.MkdirAll(bin, 0755); err != nil {
		fail(err)
	}
	install := exec.Command("go", "install", "github.com/gzuidhof/tygo@v0.2.21")
	for _, env := range os.Environ() {
		key, _, _ := strings.Cut(env, "=")
		switch strings.ToUpper(key) {
		case "GOBIN", "GOOS", "GOARCH":
			continue
		}
		install.Env = append(install.Env, env)
	}
	install.Env = append(install.Env, "GOBIN="+bin)
	run(install)
	run(exec.Command("go", "mod", "download"))
	dashboard := exec.Command("bun", "install", "--frozen-lockfile")
	dashboard.Dir = "dashboard"
	run(dashboard)
	openclaw := exec.Command("npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund")
	if runtime.GOOS == "windows" {
		openclaw = exec.Command("cmd.exe", "/d", "/c", "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund")
	}
	openclaw.Dir = filepath.Join("plugins", "openclaw")
	run(openclaw)
	fmt.Println("Build environment prepared. No build, tests or services started.")
}

func run(cmd *exec.Cmd) {
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	fmt.Println("Preparing:", strings.Join(cmd.Args, " "))
	if err := cmd.Run(); err != nil {
		fail(err)
	}
}

func fail(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
