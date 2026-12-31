package main

import (
	"os"
	"strings"

	"github.com/alecthomas/kong"
	"github.com/connerdouglass/lmux/logging"
)

var cli struct {
	Config    string      `name:"config" help:"The configuration file to use" default:"lmux.conf" env:"LMUX_CONFIG"`
	LogLevel  string      `name:"log-level" help:"Log level" default:"info" enum:"debug,info,warn,error" env:"LMUX_LOG_LEVEL"`
	LogFormat string      `name:"log-format" help:"Log format" default:"json" enum:"text,json" env:"LMUX_LOG_FORMAT"`
	Serve     ServeCmd    `cmd:"" help:"Run the server"`
	Validate  ValidateCmd `cmd:"" help:"Validate the configuration file"`
	Version   VersionCmd  `cmd:"" name:"version" help:"Print version information"`
}

func versionFlagBeforeSubcommand(args []string) bool {
	for _, arg := range args {
		if arg == "--version" || arg == "-v" {
			return true
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		break
	}
	return false
}

func main() {
	if versionFlagBeforeSubcommand(os.Args[1:]) {
		if err := logging.Setup("info", "json"); err != nil {
			panic(err)
		}
		if err := (&VersionCmd{}).Run(); err != nil {
			panic(err)
		}
		return
	}

	// Parse the CLI flags
	cliCtx := kong.Parse(&cli)

	if err := logging.Setup(cli.LogLevel, cli.LogFormat); err != nil {
		cliCtx.FatalIfErrorf(err)
	}

	// Run the command
	err := cliCtx.Run()
	cliCtx.FatalIfErrorf(err)
}
