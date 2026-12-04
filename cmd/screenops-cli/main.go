// Command screenops-cli is the command-line tool of ScreenOps: diagnostics,
// display changes and profiles with the same confirmation and rollback as the
// app, and recovery of an interrupted change.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/logging"
	"github.com/nycholasmarques/screenops/internal/platform"
	"github.com/nycholasmarques/screenops/internal/profiles"
	"github.com/nycholasmarques/screenops/internal/recovery"
	"github.com/nycholasmarques/screenops/internal/templates"
	"github.com/nycholasmarques/screenops/internal/version"
)

const usage = `screenops-cli — ScreenOps display diagnostics and changes

Usage:
  screenops-cli <command> [flags]

Read-only commands:
  list                 List monitors reported by Windows
  inspect <monitor-id> Show every detail of one monitor (ID or unique prefix)
  topology             Dump the raw CCD topology (paths and modes)
  version              Show version information
  ddc list             Experimental: read each monitor's DDC/CI
                       capabilities and current input source; changes nothing
  ddc set-input <monitor> <value>
                       Experimental: CHANGES the monitor's input source
                       (VCP 0x60) to a hex value it declares in "ddc list";
                       asks you to retype the value (--yes skips);
                       --allow-undeclared: also a value the monitor does not
                       declare (experimental, for firmwares that switch
                       with values they do not list)

Commands that change the display configuration (validated first, applied
temporarily, rolled back automatically unless you confirm in the terminal):
  set <monitor-id>     Change one monitor
  apply --file <path>  Apply a desired-topology JSON file (docs/cli.md)
  recover              Restore the configuration saved before an
                       interrupted change (--discard: forget it instead)

Profiles (saved in %APPDATA%\ScreenOps; see docs/cli.md):
  profile list                      Saved profiles (* = current configuration)
  profile show <profile>            Details, matching against the connected monitors
  profile create --from-current --name <name> [--description <text>]
                 [--unlisted preserve|disable]
  profile rename <profile> <new name>
  profile duplicate <profile> <new name>
  profile delete <profile> [--yes]
  profile apply <profile> [--allow-partial] [--dry-run] [--timeout 15s]
  profile match                     Which profile matches the current configuration
  profile export <file> [<profile>...]   All profiles if none named
  profile import <file> [--on-conflict rename|replace|skip]
  monitors list                     Monitors ScreenOps has seen, with nicknames
  monitors rename <monitor> <nickname>
  template list                     Profile templates (built-in and your own)

Flags (any command):
  --json               Machine-readable JSON output
  --log-level <level>  debug | info | warn | error (default: info)
  --verbose            Also write logs to stderr

topology flags:
  --all                Include inactive paths (QDC_ALL_PATHS)

set flags:
  --enable | --disable Attach or detach the monitor from the desktop
  --primary            Make it the primary monitor
  --mode WxH[@Hz]      Resolution (unrotated, as in Windows Settings) and refresh
  --orientation DEG    0 | 90 | 180 | 270
  --position X,Y       Top-left corner on the desktop

set / apply flags:
  --dry-run            Plan and validate with Windows; change nothing
  --timeout DURATION   Confirmation window (default 15s)

If no screen is usable: wait — the change reverts by itself. If the program
was killed, run "screenops-cli recover".
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type options struct {
	json     bool
	logLevel string
	verbose  bool
	all      bool
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, usage)
		return 0
	}
	cmd, rest := args[0], args[1:]

	var opt options
	var cf changeFlags
	var pf profileFlags
	var ddcYes, ddcUndeclared bool
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	fs.BoolVar(&opt.json, "json", false, "")
	fs.StringVar(&opt.logLevel, "log-level", "info", "")
	fs.BoolVar(&opt.verbose, "verbose", false, "")
	switch cmd {
	case "topology":
		fs.BoolVar(&opt.all, "all", false, "")
	case "set", "apply":
		fs.BoolVar(&cf.enable, "enable", false, "")
		fs.BoolVar(&cf.disable, "disable", false, "")
		fs.BoolVar(&cf.primary, "primary", false, "")
		fs.StringVar(&cf.mode, "mode", "", "")
		fs.IntVar(&cf.orientation, "orientation", -1, "")
		fs.StringVar(&cf.position, "position", "", "")
		fs.StringVar(&cf.file, "file", "", "")
		fs.DurationVar(&cf.timeout, "timeout", recovery.DefaultTimeout, "")
		fs.BoolVar(&cf.dryRun, "dry-run", false, "")
	case "recover":
		fs.BoolVar(&cf.discard, "discard", false, "")
	case "ddc":
		fs.BoolVar(&ddcYes, "yes", false, "")
		fs.BoolVar(&ddcUndeclared, "allow-undeclared", false, "")
	case "profile":
		fs.StringVar(&pf.name, "name", "", "")
		fs.StringVar(&pf.description, "description", "", "")
		fs.StringVar(&pf.unlisted, "unlisted", string(profiles.UnlistedPreserve), "")
		fs.BoolVar(&pf.fromCurrent, "from-current", false, "")
		fs.BoolVar(&pf.allowPartial, "allow-partial", false, "")
		fs.BoolVar(&pf.yes, "yes", false, "")
		fs.StringVar(&pf.onConflict, "on-conflict", "", "")
		fs.DurationVar(&cf.timeout, "timeout", recovery.DefaultTimeout, "")
		fs.BoolVar(&cf.dryRun, "dry-run", false, "")
	}
	// Allow flags before and after the positional argument.
	positional, err := parseInterspersed(fs, rest)
	if err != nil {
		return 2
	}

	level, err := logging.ParseLevel(opt.logLevel)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 2
	}
	var extra io.Writer
	if opt.verbose {
		extra = stderr
	}
	log, closer, logErr := logging.Open("cli", level, extra)
	defer closer.Close()
	if logErr != nil {
		fmt.Fprintln(stderr, "warning:", logErr)
	}

	platform.Init(log)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	prov := platform.NewProvider(log)
	mgr := display.NewManager(prov)
	start := time.Now()
	log.Info("command start", "command", cmd, "args", rest, "version", version.Get().String())

	var applier *recovery.Applier
	if cmd != "version" {
		dir, derr := recovery.DefaultDir()
		if derr != nil {
			fmt.Fprintln(stderr, "error:", derr)
			return 1
		}
		applier = recovery.NewApplier(mgr, prov, recovery.Store{Dir: dir}, platform.AcquireApplyLock, log, "screenops-cli")
		applier.SetGuard(platform.CheckSessionUser)
		if cmd != "recover" {
			if rec, rerr := applier.Interrupted(); rerr != nil {
				log.Warn("check for interrupted change", "err", rerr)
			} else if rec != nil {
				fmt.Fprintf(stderr, "warning: a display change from %s was never confirmed (%s).\n         Run \"screenops-cli recover\" to restore the previous configuration, or \"screenops-cli recover --discard\" to keep the current one.\n",
					rec.CreatedAt.Local().Format(time.DateTime), strings.Join(rec.Changes, "; "))
			}
		}
	}

	in := bufio.NewReader(os.Stdin)
	var penv cliEnv
	if cmd == "profile" || cmd == "monitors" {
		pdir, perr := profiles.DefaultDir()
		if perr != nil {
			fmt.Fprintln(stderr, "error:", perr)
			return 1
		}
		penv = cliEnv{in: in, w: stdout, mgr: mgr, applier: applier, store: profiles.Store{Dir: pdir}, opt: opt, cf: cf, pf: pf}
	}

	switch cmd {
	case "profile":
		err = cmdProfile(penv, positional)
	case "monitors":
		err = cmdMonitors(penv, positional)
	case "template":
		pdir, perr := profiles.DefaultDir()
		if perr != nil {
			err = perr
			break
		}
		err = cmdTemplate(stdout, filepath.Join(pdir, templates.DirName), opt.json, positional)
	case "set":
		if len(positional) != 1 {
			fmt.Fprintln(stderr, "usage: screenops-cli set <monitor-id> [--enable|--disable] [--primary] [--mode WxH@Hz] [--orientation DEG] [--position X,Y] [--dry-run] [--timeout 15s]")
			return 2
		}
		d, derr := changeFromFlags(positional[0], cf)
		if derr != nil {
			fmt.Fprintln(stderr, "error:", derr)
			return 2
		}
		err = runChange(ctx, in, stdout, applier, d, cf, opt.json)
	case "apply":
		if cf.file == "" || len(positional) != 0 {
			fmt.Fprintln(stderr, "usage: screenops-cli apply --file <desired.json> [--dry-run] [--timeout 15s]")
			return 2
		}
		d, derr := readDesiredFile(cf.file)
		if derr != nil {
			fmt.Fprintln(stderr, "error:", derr)
			return 2
		}
		err = runChange(ctx, in, stdout, applier, d, cf, opt.json)
	case "recover":
		err = cmdRecover(ctx, stdout, applier, cf.discard)
	case "version":
		err = cmdVersion(stdout, opt)
	case "list":
		err = cmdList(ctx, stdout, mgr, opt)
	case "inspect":
		if len(positional) != 1 {
			fmt.Fprintln(stderr, "usage: screenops-cli inspect <monitor-id> [--json]")
			return 2
		}
		err = cmdInspect(ctx, stdout, mgr, positional[0], opt)
	case "topology":
		err = cmdTopology(ctx, stdout, mgr, opt)
	case "ddc":
		err = cmdDDC(ddcEnv{w: stdout, in: in, mgr: mgr, log: log, lockPath: lockPath(), opt: opt, yes: ddcYes, allowUndeclared: ddcUndeclared}, positional)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", cmd, usage)
		return 2
	}
	log.Info("command end", "command", cmd, "duration", time.Since(start), "error", errString(err))
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		switch {
		case errors.Is(err, errUsage):
			return 2
		case errors.Is(err, display.ErrNotFound) || errors.Is(err, display.ErrAmbiguousQuery) ||
			errors.Is(err, profiles.ErrNotFound) || errors.Is(err, profiles.ErrAmbiguous):
			return 3
		case errors.Is(err, display.ErrInvalidChange) || errors.Is(err, profiles.ErrInvalidProfile) || errors.Is(err, profiles.ErrReadOnly) ||
			errors.Is(err, profiles.ErrConflict):
			return 4
		case errors.Is(err, profiles.ErrIncompatible) || errors.Is(err, profiles.ErrNotConfirmed):
			return 8
		case errors.Is(err, errNotConfirmed) || errors.Is(err, errDDCCancelled):
			return 5
		case errors.Is(err, recovery.ErrBusy) || errors.Is(err, recovery.ErrInterrupted):
			return 6
		case errors.Is(err, recovery.ErrWrongAccount):
			return 7
		}
		return 1
	}
	return 0
}

func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return positional, nil
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func cmdVersion(w io.Writer, opt options) error {
	info := version.Get()
	if opt.json {
		return writeJSON(w, info)
	}
	fmt.Fprintf(w, "screenops-cli %s\n%s %s\n", info.String(), info.GoVersion, info.Platform)
	return nil
}

func cmdList(ctx context.Context, w io.Writer, mgr *display.Manager, opt options) error {
	s, err := mgr.Snapshot(ctx)
	if err != nil {
		return err
	}
	if opt.json {
		return writeJSON(w, s)
	}
	printList(w, s)
	return nil
}

func cmdInspect(ctx context.Context, w io.Writer, mgr *display.Manager, query string, opt options) error {
	m, err := mgr.Find(ctx, query)
	if err != nil {
		return err
	}
	if opt.json {
		return writeJSON(w, m)
	}
	printInspect(w, m)
	return nil
}

func cmdTopology(ctx context.Context, w io.Writer, mgr *display.Manager, opt options) error {
	t, err := mgr.Topology(ctx, opt.all)
	if err != nil {
		return err
	}
	if opt.json {
		return writeJSON(w, t)
	}
	printTopology(w, t)
	return nil
}
