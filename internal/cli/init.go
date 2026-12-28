package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
)

func cmdInit(e *env, args []string) int {
	fs := newFlagSet("init")
	providerID := fs.String("provider-id", "", "provider instance id (e.g. ark-main)")
	protocolID := fs.String("protocol", "", "protocol manifest id (defaults to provider id)")
	key := fs.String("key", "", "API key (prefer --key-env)")
	keyEnv := fs.String("key-env", "", "read the API key from this environment variable")
	baseURL := fs.String("base-url", "", "override base URL")
	nonInteractive := fs.Bool("non-interactive", false, "never prompt")
	asJSON := fs.Bool("json", false, "JSON output")
	var models stringList
	fs.Var(&models, "model", "model id (repeatable)")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}

	// Make sure the home directory and a config file exist.
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if _, statErr := os.Stat(config.Path()); os.IsNotExist(statErr) {
		if err := config.Save(cfg); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
	}

	hasFlags := strings.TrimSpace(*providerID) != "" || strings.TrimSpace(*protocolID) != "" ||
		strings.TrimSpace(*key) != "" || strings.TrimSpace(*keyEnv) != "" || len(models) > 0

	if !hasFlags && !*nonInteractive && stdinIsTerminal() {
		reader := bufio.NewReader(os.Stdin)
		ask := func(label string) string {
			fmt.Fprint(e.out, label)
			line, _ := reader.ReadString('\n')
			return strings.TrimSpace(line)
		}
		fmt.Fprintln(e.out, "vivat setup — configure a provider (press Enter to skip)")
		id := ask("Provider id (e.g. ark-main): ")
		if id != "" {
			proto := ask(fmt.Sprintf("Protocol id [%s]: ", id))
			if proto == "" {
				proto = id
			}
			keyInput := ask("API key, or $ENV_VAR: ")
			modelInput := ask("Model id(s), comma separated: ")
			addArgs := []string{id, "--protocol", proto}
			if strings.HasPrefix(keyInput, "$") {
				addArgs = append(addArgs, "--key-env", strings.TrimPrefix(keyInput, "$"))
			} else if keyInput != "" {
				addArgs = append(addArgs, "--key", keyInput)
			}
			for _, m := range strings.Split(modelInput, ",") {
				if m = strings.TrimSpace(m); m != "" {
					addArgs = append(addArgs, "--model", m)
				}
			}
			code := providerAdd(e, addArgs)
			if code != ExitOK {
				return code
			}
		}
	}

	if hasFlags {
		if strings.TrimSpace(*providerID) == "" {
			fmt.Fprintln(e.err, "--provider-id is required when provider flags are given")
			return ExitUsage
		}
		addArgs := []string{strings.TrimSpace(*providerID)}
		if v := strings.TrimSpace(*protocolID); v != "" {
			addArgs = append(addArgs, "--protocol", v)
		}
		if v := strings.TrimSpace(*key); v != "" {
			addArgs = append(addArgs, "--key", v)
		}
		if v := strings.TrimSpace(*keyEnv); v != "" {
			addArgs = append(addArgs, "--key-env", v)
		}
		if v := strings.TrimSpace(*baseURL); v != "" {
			addArgs = append(addArgs, "--base-url", v)
		}
		for _, m := range models {
			addArgs = append(addArgs, "--model", m)
		}
		if *asJSON {
			addArgs = append(addArgs, "--json")
		}
		return providerAdd(e, addArgs)
	}

	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-init@1", map[string]any{
			"ok":         true,
			"home":       config.Home(),
			"configPath": config.Path(),
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "vivat initialized at %s\n", config.Home())
	fmt.Fprintln(e.out, "next steps:")
	fmt.Fprintln(e.out, "  vivat connect vivat-api   # login/register and import the gateway's catalog models")
	fmt.Fprintln(e.out, "  vivat provider add <id> --protocol <protocol> --key-env <ENV_VAR> --model <model>")
	fmt.Fprintln(e.out, "  vivat models list")
	fmt.Fprintln(e.out, "  vivat gen image --provider <id> --model <model> --prompt \"...\"")
	fmt.Fprintln(e.out, "  vivat mcp --install claude   # connect an agent over MCP")
	return ExitOK
}

func stdinIsTerminal() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
