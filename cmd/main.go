package main

import (
	"github.com/alecthomas/kong"
	"github.com/connerdouglass/lmux/logging"
)

var cli struct {
	Config    string `name:"config" help:"The configuration file to use" default:"lmux.conf" env:"LMUX_CONFIG"`
	LogLevel  string `name:"log-level" help:"Log level" default:"info" enum:"debug,info,warn,error" env:"LMUX_LOG_LEVEL"`
	LogFormat string `name:"log-format" help:"Log format" default:"json" enum:"text,json" env:"LMUX_LOG_FORMAT"`

	Serve    ServeCmd    `cmd:"" help:"Run the server"`
	Validate ValidateCmd `cmd:"" help:"Validate the configuration file"`
	Version  VersionCmd  `cmd:"" name:"version" help:"Print version information"`
}

func main() {
	// Parse the CLI flags
	cliCtx := kong.Parse(&cli)

	if err := logging.Setup(cli.LogLevel, cli.LogFormat); err != nil {
		cliCtx.FatalIfErrorf(err)
	}

	// Run the command
	err := cliCtx.Run()
	cliCtx.FatalIfErrorf(err)
}
