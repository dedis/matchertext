// Command minml converts MinML documents to HTML or XML, converts XML to MinML,
// and serves MinML files with live reload.
//
// Usage:
//
//	minml [COMMAND] [OPTIONS] <input>
//
// Commands:
//   - convert:  Parse MinML and write HTML, or XML after ![xml], to stdout (default)
//   - from-xml: Convert XML to MinML
//   - server:   Start an HTTP server for MinML conversion
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/dedis/matchertext/go/markup/ast"
	"github.com/dedis/matchertext/go/markup/minml"
	"github.com/dedis/matchertext/go/markup/xml"
)

const usage = `MinML Command-Line Tool

USAGE:
    %s [COMMAND] [OPTIONS] <input>

COMMANDS:
    help                                    Print this help message
    convert  <file|dir|-> [OPTIONS]         Parse MinML and write HTML, or XML after ![xml], to stdout (default)
    from-xml <file.xml|-> [OPTIONS]         Convert XML to MinML (writes <file>.m, or stdout for '-')
    server   <file|dir> [OPTIONS]           Start an HTTP server for MinML conversion

OPTIONS (all commands):
    -h, --help                              Print this help message

OPTIONS (convert):
    --extensions <ext1,ext2,...>            Comma-separated list of additional MinML file extensions (for directories)

OPTIONS (from-xml):
    --output <file|->                       Output file path, or '-' for stdout (default: <input>.m, or stdout for '-')

OPTIONS (server):
    --port <port>                           Port to listen on (default: 8080)
    --no-open                               Prevent the browser from automatically opening the served page
    --disk                                  Build into a temporary disk directory instead of memory
    --extensions <ext1,ext2,...>            Comma-separated list of additional MinML file extensions

DESCRIPTION:
    If no command is given, defaults to 'convert'.
    Use '-' as <input> for 'convert' or 'from-xml' to read from stdin.

EXAMPLES:
    %[1]s input.minml
    %[1]s convert input.minml
    %[1]s convert - < input.minml
    %[1]s from-xml input.xml
    %[1]s from-xml input.xml --output output.m
    %[1]s server --port 8080 input.minml
`

const (
	CmdConvert = "convert"
	CmdFromXML = "from-xml"
	CmdServer  = "server"
)

type cliConfig struct {
	command    string
	inputPath  string
	outputPath string
	port       string
	noOpen     bool
	diskBuild  bool
	extensions []string
	showHelp   bool
}

func main() {
	os.Exit(run(os.Args, os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	prog := "minml"
	if len(args) > 0 && args[0] != "" {
		prog = args[0]
	}
	if len(args) < 2 {
		printUsage(stderr, prog)
		return 1
	}

	cfg, err := parseArgs(args[1:])
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", prog, err)
		return 1
	}
	if cfg.showHelp {
		printUsage(stderr, prog)
		return 0
	}

	switch cfg.command {
	case CmdConvert:
		if cfg.inputPath == "-" {
			err = minml.ConvertReader(stdin, stdout, "stdin")
		} else {
			err = minml.Convert(cfg.inputPath, stdout, true, cfg.extensions)
		}
	case CmdFromXML:
		err = runFromXML(cfg.inputPath, cfg.outputPath, stdin, stdout, stderr)
	case CmdServer:
		err = Server(cfg.inputPath, cfg.port, cfg.noOpen, cfg.diskBuild, cfg.extensions)
	default:
		err = fmt.Errorf("unknown command: %s", cfg.command)
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", prog, err)
		return 1
	}
	return 0
}

func runFromXML(inputPath, outputPath string, stdin io.Reader, stdout, stderr io.Writer) error {
	var r io.Reader
	if inputPath == "-" {
		r = stdin
	} else {
		f, err := os.Open(inputPath)
		if err != nil {
			return err
		}
		defer f.Close()
		r = f
	}

	ns, err := xml.NewTreeParser(r).ParseAST()
	if err != nil {
		return fmt.Errorf("parsing %s: %w", inputPath, err)
	}
	// The MinML document declares that it converts back to XML.
	ns = append([]ast.Node{ast.NewDoctype("xml")}, ns...)

	if outputPath == "-" {
		if err := minml.NewTreeWriter(stdout).WriteAST(ns); err != nil {
			return fmt.Errorf("writing MinML: %w", err)
		}
		return nil
	}

	out, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("creating output file %s: %w", outputPath, err)
	}
	if err := minml.NewTreeWriter(out).WriteAST(ns); err != nil {
		_ = out.Close()
		return fmt.Errorf("writing MinML: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("closing output file %s: %w", outputPath, err)
	}
	fmt.Fprintf(stderr, "wrote %s\n", outputPath)
	return nil
}

// parseArgs parses CLI arguments (excluding argv[0]) into a cliConfig.
// Options may appear before or after the input path.
func parseArgs(args []string) (cliConfig, error) {
	cfg := cliConfig{
		command:    CmdConvert,
		port:       "8080",
		extensions: []string{"minml", "m"},
	}

	if len(args) == 0 {
		return cfg, fmt.Errorf("missing input path")
	}

	rest := args
	switch args[0] {
	case "help", "-h", "--help":
		cfg.showHelp = true
		return cfg, nil
	case CmdConvert, CmdFromXML, CmdServer:
		cfg.command = args[0]
		rest = args[1:]
	}

	var positional []string
	flagsEnded := false

	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		if !flagsEnded && arg == "--" {
			flagsEnded = true
			continue
		}
		if !flagsEnded && (arg == "-h" || arg == "--help") {
			cfg.showHelp = true
			return cfg, nil
		}
		if !flagsEnded && len(arg) > 1 && strings.HasPrefix(arg, "-") {
			name, val, hasVal := splitFlag(arg)
			takeValue := func() (string, error) {
				if hasVal {
					return val, nil
				}
				i++
				if i >= len(rest) {
					return "", fmt.Errorf("%s requires a value", name)
				}
				return rest[i], nil
			}

			switch cfg.command {
			case CmdConvert:
				switch name {
				case "--extensions":
					v, err := takeValue()
					if err != nil {
						return cfg, err
					}
					cfg.extensions = append(cfg.extensions, parseExtensions(v)...)
				default:
					return cfg, fmt.Errorf("unknown option for '%s': %s", cfg.command, arg)
				}
			case CmdFromXML:
				switch name {
				case "--output":
					v, err := takeValue()
					if err != nil {
						return cfg, err
					}
					cfg.outputPath = v
				default:
					return cfg, fmt.Errorf("unknown option for '%s': %s", cfg.command, arg)
				}
			case CmdServer:
				switch name {
				case "--port":
					v, err := takeValue()
					if err != nil {
						return cfg, err
					}
					cfg.port = v
				case "--no-open":
					if hasVal {
						return cfg, fmt.Errorf("%s does not take a value", name)
					}
					cfg.noOpen = true
				case "--disk":
					if hasVal {
						return cfg, fmt.Errorf("%s does not take a value", name)
					}
					cfg.diskBuild = true
				case "--extensions":
					v, err := takeValue()
					if err != nil {
						return cfg, err
					}
					cfg.extensions = append(cfg.extensions, parseExtensions(v)...)
				default:
					return cfg, fmt.Errorf("unknown option for '%s': %s", cfg.command, arg)
				}
			}
			continue
		}
		positional = append(positional, arg)
	}

	if len(positional) == 0 {
		return cfg, fmt.Errorf("'%s' requires an input path", cfg.command)
	}
	if len(positional) > 1 {
		return cfg, fmt.Errorf("unexpected argument for '%s': %s", cfg.command, positional[1])
	}
	cfg.inputPath = positional[0]

	if cfg.command == CmdServer && cfg.inputPath == "-" {
		return cfg, fmt.Errorf("'server' does not support stdin '-'")
	}
	if cfg.inputPath != "-" {
		if _, err := os.Stat(cfg.inputPath); err != nil {
			if os.IsNotExist(err) {
				return cfg, fmt.Errorf("input path does not exist: %s", cfg.inputPath)
			}
			return cfg, err
		}
	}

	if cfg.command == CmdFromXML && cfg.outputPath == "" {
		if cfg.inputPath == "-" {
			cfg.outputPath = "-"
		} else {
			cfg.outputPath = strings.TrimSuffix(cfg.inputPath, filepath.Ext(cfg.inputPath)) + ".m"
		}
	}

	return cfg, nil
}

func splitFlag(arg string) (name, val string, hasVal bool) {
	if idx := strings.IndexByte(arg, '='); idx >= 0 {
		return arg[:idx], arg[idx+1:], true
	}
	return arg, "", false
}

func parseExtensions(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		ext := strings.TrimPrefix(strings.TrimSpace(part), ".")
		if ext != "" {
			out = append(out, ext)
		}
	}
	return out
}

// printUsage prints the help message to w.
func printUsage(w io.Writer, program string) {
	fmt.Fprintf(w, usage, program)
}
