package main

import (
	"flag"
	"io"
	"os"

	"github.com/dedis/matchertext/go/markup/minml/lsp"
	"github.com/tliron/commonlog"
	_ "github.com/tliron/commonlog/simple"
)

const (
	verbosityNone  = -4
	verbosityDebug = 2
)

type lspConfig struct {
	addr    string
	debug   bool
	logPath string
	stdio   bool
}

func parseFlags(args []string, errOut io.Writer) (lspConfig, error) {
	var cfg lspConfig
	fs := flag.NewFlagSet("minml-lsp", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.StringVar(&cfg.addr, "addr", "", "TCP address to listen on instead of stdio (e.g. :2087)")
	fs.BoolVar(&cfg.debug, "debug", false, "enable debug logging")
	fs.StringVar(&cfg.logPath, "log", "", "path to log file (default: stderr)")

	// We define the -stdio flag for compatibility with clients that pass it,
	// though the VS Code extension currently uses the presence of -addr
	// to decide between TCP and Stdio transport.
	fs.BoolVar(&cfg.stdio, "stdio", true, "use stdio transport (default)")

	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func main() {
	cfg, err := parseFlags(os.Args[1:], os.Stderr)
	if err != nil {
		if err == flag.ErrHelp {
			os.Exit(0)
		}
		os.Exit(2)
	}

	// Configure logging
	verbosity := verbosityNone
	if cfg.debug {
		verbosity = verbosityDebug
	}
	var logFilePath *string
	if cfg.logPath != "" {
		logFilePath = &cfg.logPath
	}
	commonlog.Configure(verbosity, logFilePath)

	s := lsp.NewServer(cfg.debug)

	if cfg.addr != "" {
		s.Server.RunTCP(cfg.addr)
	} else {
		s.Server.RunStdio()
	}
}
