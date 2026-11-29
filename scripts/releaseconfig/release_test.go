package releaseconfig

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func load(t *testing.T, path string) map[string]interface{} {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", path))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]interface{}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestAssetStagingAndShellSyntax(t *testing.T) {
	bash := "C:/Program Files/Git/bin/bash.exe"
	if _, err := os.Stat(bash); err != nil {
		bash = "bash"
	}
	jobs := load(t, ".github/workflows/reusable-fork-release.yml")["jobs"].(map[string]interface{})
	for _, job := range jobs {
		steps, ok := job.(map[string]interface{})["steps"].([]interface{})
		if !ok {
			continue
		}
		for _, step := range steps {
			command, ok := step.(map[string]interface{})["run"].(string)
			if !ok {
				continue
			}
			check := exec.Command(bash, "-n")
			check.Stdin = strings.NewReader(command)
			if output, err := check.CombinedOutput(); err != nil {
				t.Fatalf("shell syntax: %v: %s", err, output)
			}
		}
	}
	steps := jobs["release"].(map[string]interface{})["steps"].([]interface{})
	var staging string
	for _, step := range steps {
		s := step.(map[string]interface{})
		if s["name"] == "Verify assets and version" {
			staging = s["run"].(string)
		}
	}
	if staging == "" {
		t.Fatal("missing staging step")
	}
	for _, duplicate := range []bool{false, true} {
		root := t.TempDir()
		for _, osname := range []string{"linux", "darwin", "windows"} {
			for _, arch := range []string{"amd64", "arm64"} {
				name := "pinchtab-" + osname + "-" + arch
				if osname == "windows" {
					name += ".exe"
				}
				dir := filepath.Join(root, "dist", osname+"_"+arch)
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				data := []byte("fixture")
				if osname == "linux" && arch == "amd64" {
					data = []byte(strings.Join([]string{"#!/bin/sh", "echo pinchtab 0.15.3", ""}, string(rune(10))))
				}
				if err := os.WriteFile(filepath.Join(dir, name), data, 0755); err != nil {
					t.Fatal(err)
				}
				if duplicate && osname == "linux" && arch == "amd64" {
					if err := os.MkdirAll(filepath.Join(root, "dist", "duplicate"), 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(root, "dist", "duplicate", name), data, 0755); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		command := exec.Command(bash, "-c", staging)
		command.Dir = root
		command.Env = append(os.Environ(), "RELEASE_VERSION=0.15.3")
		output, err := command.CombinedOutput()
		if duplicate {
			if err == nil {
				t.Fatal("duplicate binary accepted")
			}
			continue
		}
		if err != nil {
			t.Fatalf("asset staging: %v: %s", err, output)
		}
		lines, err := os.ReadFile(filepath.Join(root, "release-assets", "checksums.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if len(strings.Fields(string(lines))) != 12 {
			t.Fatal("expected six SHA256 entries")
		}
	}
}
