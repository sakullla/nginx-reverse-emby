package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

type cliOptions struct {
	envFile     string
	serviceName string
}

type envEntry struct {
	key   string
	value string
}

func parseCLIArgs(args []string) (cliOptions, []string, error) {
	var opts cliOptions
	positional := make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		switch {
		case arg == "--env-file":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return cliOptions{}, nil, fmt.Errorf("--env-file requires a file path")
			}
			i++
			opts.envFile = strings.TrimSpace(args[i])
		case strings.HasPrefix(arg, "--env-file="):
			val := strings.TrimSpace(strings.TrimPrefix(arg, "--env-file="))
			if val == "" {
				return cliOptions{}, nil, fmt.Errorf("--env-file requires a file path")
			}
			opts.envFile = val
		case arg == "--service-name":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return cliOptions{}, nil, fmt.Errorf("--service-name requires a service name")
			}
			i++
			opts.serviceName = strings.TrimSpace(args[i])
		case strings.HasPrefix(arg, "--service-name="):
			val := strings.TrimSpace(strings.TrimPrefix(arg, "--service-name="))
			if val == "" {
				return cliOptions{}, nil, fmt.Errorf("--service-name requires a service name")
			}
			opts.serviceName = val
		default:
			positional = append(positional, arg)
		}
	}

	return opts, positional, nil
}

// loadEnvFile reads KEY=VALUE lines from path and populates process environment
// variables that are not already explicitly set in the process environment.
// Existing process environment variables always take precedence over env-file
// entries (matching standard dotenv/override semantics and allowing restart
// handoff variables such as NRE_AGENT_VERSION to override static file values).
func loadEnvFile(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read env file %q: %w", path, err)
	}
	entries, err := parseEnvFileContent(string(raw))
	if err != nil {
		return fmt.Errorf("parse env file %q: %w", path, err)
	}
	for _, entry := range entries {
		if _, exists := os.LookupEnv(entry.key); exists {
			continue
		}
		if err := os.Setenv(entry.key, entry.value); err != nil {
			return fmt.Errorf("set env %s from %q: %w", entry.key, path, err)
		}
	}
	return nil
}

func parseEnvFileContent(content string) ([]envEntry, error) {
	content = strings.TrimPrefix(content, "\uFEFF")
	scanner := bufio.NewScanner(strings.NewReader(content))
	// Support long env values such as certificates or tag lists.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var entries []envEntry
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			return nil, fmt.Errorf("line %d: expected KEY=VALUE", lineNo)
		}
		key := strings.TrimSpace(line[:eq])
		if key == "" || strings.ContainsAny(key, " \t\r\n") {
			return nil, fmt.Errorf("line %d: invalid environment variable name %q", lineNo, key)
		}
		val := strings.TrimSpace(line[eq+1:])
		val = unquoteEnvValue(val)
		entries = append(entries, envEntry{key: key, value: val})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}

func unquoteEnvValue(val string) string {
	if len(val) >= 2 && val[0] == '\'' && val[len(val)-1] == '\'' {
		// Match POSIX/PowerShell join-agent.ps1 single-quote escaping while
		// preserving backslashes verbatim for Windows paths.
		inner := val[1 : len(val)-1]
		return strings.ReplaceAll(inner, `'\''`, `'`)
	}
	if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
		// Unescape embedded double quotes without interpreting \n or \t, so
		// Windows paths like "C:\ProgramData\nre-agent" are never mangled.
		inner := val[1 : len(val)-1]
		return strings.ReplaceAll(inner, `\"`, `"`)
	}
	return val
}
