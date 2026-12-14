package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
)

func refreshModelRegistry() error {
	if os.Getenv("SALABLE_REGISTRY_FRESH") == "1" {
		return nil
	}
	dir, err := sdkModelsDir()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	typePattern := regexp.MustCompile(`^type ([A-Z][A-Za-z0-9_]*) struct \{`)
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		text, err := os.ReadFile(dir + "/" + entry.Name())
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(text), "\n") {
			if match := typePattern.FindStringSubmatch(line); match != nil {
				names = append(names, match[1])
			}
		}
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("package main\n\nimport \"github.com/salable/go-sdk/sdk/models\"\n\nfunc modelValues() []any {\n\treturn []any{\n")
	for _, name := range names {
		b.WriteString("\t\t&models." + name + "{},\n")
	}
	b.WriteString("\t}\n}\n")
	next := b.String()
	current, err := os.ReadFile("bodies_gen.go")
	if err == nil && string(current) == next {
		return nil
	}
	if err := os.WriteFile("bodies_gen.go", []byte(next), 0o644); err != nil {
		return err
	}
	cmd := exec.Command("go", "run", ".")
	cmd.Env = append(os.Environ(), "SALABLE_REGISTRY_FRESH=1")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err = cmd.Run()
	if err == nil {
		os.Exit(0)
	}
	if exit, ok := err.(*exec.ExitError); ok {
		os.Exit(exit.ExitCode())
	}
	return err
}

func sdkModelsDir() (string, error) {
	text, err := os.ReadFile("go.mod")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(text), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "replace github.com/salable/go-sdk => ") {
			return strings.TrimPrefix(line, "replace github.com/salable/go-sdk => ") + "/sdk/models", nil
		}
	}
	return "", fmt.Errorf("go.mod has no replace for github.com/salable/go-sdk")
}
