package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"cymatic-sync/internal/config"
	"cymatic-sync/internal/devices"
	"cymatic-sync/internal/sources"
	"cymatic-sync/internal/syncer"
	"cymatic-sync/internal/updater"
)

// Runner executes AudioSync CLI commands with injectable I/O and backends.
type Runner struct {
	In        io.Reader
	Out       io.Writer
	Err       io.Writer
	Version   string
	ConfigDir string
	NoColor   bool

	DetectVolumes func() ([]devices.DetectedVolume, error)
	TestSource    func(ctx context.Context, src config.Source, audioExts []string) (sources.ConnectionInfo, error)
	ListPlaylists func(ctx context.Context, src config.Source, audioExts []string) ([]sources.PlaylistOption, error)
	BuildCatalog  func(ctx context.Context, src config.Source, audioExts []string) (sources.SourceCatalog, error)
	DetectFFmpeg  func(customPath string) syncer.FFmpegStatus
	LaunchApp     func(minimized bool) error
	OpenConfig    func(path string) error
	CheckUpdate   func(ctx context.Context, includePrereleases bool) (updater.UpdateState, error)
	InstallUpdate func(ctx context.Context, onProgress func(updater.UpdateState)) (updater.UpdateState, error)
}

// NewRunner returns a Runner wired to production OS and sync backends.
func NewRunner() *Runner {
	var updMgr *updater.Manager
	var onUpdateProgress func(updater.UpdateState)
	updMgr = updater.NewManager(func(st updater.UpdateState) {
		if onUpdateProgress != nil {
			onUpdateProgress(st)
		}
	})

	return &Runner{
		In:            os.Stdin,
		Out:           os.Stdout,
		Err:           os.Stderr,
		Version:       updater.CurrentVersion(),
		DetectVolumes: devices.DetectVolumes,
		TestSource: func(ctx context.Context, src config.Source, audioExts []string) (sources.ConnectionInfo, error) {
			prov, err := sources.NewProvider(src, audioExts)
			if err != nil {
				return sources.ConnectionInfo{OK: false, Message: err.Error()}, nil
			}
			return prov.TestConnection(ctx)
		},
		ListPlaylists: func(ctx context.Context, src config.Source, audioExts []string) ([]sources.PlaylistOption, error) {
			prov, err := sources.NewProvider(src, audioExts)
			if err != nil {
				return nil, err
			}
			lister, ok := prov.(sources.PlaylistLister)
			if !ok {
				return nil, nil
			}
			return lister.ListPlaylists(ctx)
		},
		BuildCatalog: func(ctx context.Context, src config.Source, audioExts []string) (sources.SourceCatalog, error) {
			prov, err := sources.NewProvider(src, audioExts)
			if err != nil {
				return sources.SourceCatalog{}, err
			}
			return sources.BuildCatalog(ctx, prov)
		},
		DetectFFmpeg: syncer.DetectFFmpeg,
		LaunchApp:    launchDesktopApp,
		OpenConfig:   openConfigFile,
		CheckUpdate: func(ctx context.Context, includePrereleases bool) (updater.UpdateState, error) {
			return updMgr.Check(ctx, includePrereleases)
		},
		InstallUpdate: func(ctx context.Context, onProgress func(updater.UpdateState)) (updater.UpdateState, error) {
			onUpdateProgress = onProgress
			defer func() { onUpdateProgress = nil }()
			return updMgr.Install(ctx)
		},
	}
}

// StartMinimizedFlag is passed to the GUI binary when launched via `audiosync start --minimized`.
const StartMinimizedFlag = "--start-minimized"

// HasStartMinimizedFlag reports whether args contains StartMinimizedFlag.
func HasStartMinimizedFlag(args []string) bool {
	return slices.Contains(args, StartMinimizedFlag)
}

// ShouldRunCLI reports whether main should run the terminal CLI instead of the GUI.
func ShouldRunCLI(args []string) bool {
	if os.Getenv("MYGO_GENERATE") != "" {
		return false
	}
	for _, a := range args {
		if strings.HasPrefix(a, "-psn_") || a == StartMinimizedFlag {
			continue
		}
		return true
	}
	return false
}

// Run executes the CLI with the default production Runner.
func Run(args []string) int {
	return NewRunner().Run(args)
}

func (r *Runner) themeFor(w io.Writer) theme {
	f, ok := w.(*os.File)
	isTTY := ok && isTTYFile(f)
	vtOK := isTTY && enableVTFile(f)
	color := !r.NoColor && os.Getenv("NO_COLOR") == "" && isTTY && vtOK
	return newTheme(color, supportsUnicode())
}

func (r *Runner) prompter() *Prompter {
	return NewPrompter(r.In, r.Out, r.NoColor)
}

type parsedArgs struct {
	pos       []string
	help      bool
	version   bool
	configDir string
	noColor   bool
}

func parseGlobalArgs(args []string) (parsedArgs, error) {
	var out parsedArgs
	stopFlags := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-psn_") {
			continue
		}
		if stopFlags {
			out.pos = append(out.pos, a)
			continue
		}
		if a == "--" {
			stopFlags = true
			continue
		}
		switch {
		case a == "-h" || a == "--help":
			out.help = true
		case a == "-v" || a == "-V" || a == "--version":
			out.version = true
		case a == "--no-color":
			out.noColor = true
		case a == "--config-dir":
			if i+1 >= len(args) {
				return out, fmt.Errorf("--config-dir requires a path")
			}
			i++
			out.configDir = args[i]
		case strings.HasPrefix(a, "--config-dir="):
			out.configDir = strings.TrimPrefix(a, "--config-dir=")
			if out.configDir == "" {
				return out, fmt.Errorf("--config-dir requires a path")
			}
		case strings.HasPrefix(a, "-"):
			if len(out.pos) > 0 {
				out.pos = append(out.pos, a)
			} else {
				return out, fmt.Errorf("unknown flag %q", a)
			}
		default:
			out.pos = append(out.pos, a)
		}
	}
	return out, nil
}

// Run parses args, dispatches the command, and returns a POSIX exit code.
func (r *Runner) Run(args []string) int {
	parsed, err := parseGlobalArgs(args)
	if parsed.noColor {
		r.NoColor = true
	}
	if parsed.configDir != "" {
		r.ConfigDir = parsed.configDir
	}
	if err != nil {
		r.printUsageError(err.Error())
		return 2
	}

	if parsed.version && len(parsed.pos) == 0 {
		r.printVersion()
		return 0
	}
	if parsed.help {
		return r.printHelp(parsed.pos)
	}
	if len(parsed.pos) == 0 {
		return r.printHelp(nil)
	}

	cmd := strings.ToLower(parsed.pos[0])
	rest := parsed.pos[1:]

	switch cmd {
	case "version":
		if len(rest) > 0 {
			r.printUsageError(fmt.Sprintf("unexpected argument %q for version", rest[0]))
			return 2
		}
		r.printVersion()
		return 0
	case "help":
		return r.printHelp(rest)
	case "start":
		return r.runStart(rest)
	case "update":
		return r.runUpdate(rest)
	case "config", "cfg":
		return r.runConfig(rest)
	case "list", "ls":
		return r.runList(rest)
	case "add":
		return r.runAdd(rest)
	case "edit":
		return r.runEdit(rest)
	case "source", "sources", "src":
		return r.runResourceVerb(cmd, "source", rest)
	case "device", "devices", "dev":
		return r.runResourceVerb(cmd, "device", rest)
	case "rule", "rules", "mapping", "mappings":
		return r.runResourceVerb(cmd, "rule", rest)
	default:
		r.printUsageError(fmt.Sprintf("unknown command %q", parsed.pos[0]))
		return 2
	}
}

func (r *Runner) runResourceVerb(rawCmd, canonical string, rest []string) int {
	if len(rest) == 1 && strings.EqualFold(rest[0], "add") {
		return r.runAdd([]string{canonical})
	}
	if len(rest) == 1 && strings.EqualFold(rest[0], "edit") {
		return r.runEdit([]string{canonical})
	}
	r.printUsageError(fmt.Sprintf("unknown command %q (did you mean \"add %s\" or \"edit %s\"?)", strings.Join(append([]string{rawCmd}, rest...), " "), canonical, canonical))
	return 2
}

func (r *Runner) prepareInteractive() {
	EnsureInteractiveConsole()
	if r.In == nil {
		r.In = os.Stdin
	}
	if r.Out == nil {
		r.Out = os.Stdout
	}
	if r.Err == nil {
		r.Err = os.Stderr
	}
	if _, ok := r.In.(*os.File); ok {
		r.In = os.Stdin
	}
	if _, ok := r.Out.(*os.File); ok {
		r.Out = os.Stdout
	}
	if _, ok := r.Err.(*os.File); ok {
		r.Err = os.Stderr
	}
}

func (r *Runner) runAdd(rest []string) int {
	r.prepareInteractive()
	defer pauseBeforeExitOnOwnConsole()

	p := r.prompter()
	store, err := config.OpenStore(r.ConfigDir)
	if err != nil {
		_, _ = fmt.Fprintf(r.Err, "Error: open config store: %v\n", err)
		return 1
	}

	var target string
	if len(rest) == 0 {
		p.Intro("AudioSync Setup", "Guided configuration")
		opt, selErr := p.Select("What would you like to add?", []Option{
			{Value: "source", Label: "Music source", Hint: "Local folder, AudioStream, Subsonic, Jellyfin, or SMB"},
			{Value: "device", Label: "Target device", Hint: "USB/SD player or local destination folder"},
			{Value: "rule", Label: "Sync rule", Hint: "Connect a source to a device with filters & layout"},
		}, 0)
		if selErr != nil {
			return r.handleWizardError(p, selErr, false)
		}
		target = opt.Value
		return r.dispatchAddTarget(p, store, target, false)
	}

	if len(rest) > 1 {
		r.printUsageError(fmt.Sprintf("unexpected argument %q for add", rest[1]))
		return 2
	}

	switch strings.ToLower(rest[0]) {
	case "source", "sources", "src":
		target = "source"
	case "device", "devices", "dev":
		target = "device"
	case "rule", "rules", "mapping", "mappings":
		target = "rule"
	default:
		r.printUsageError(fmt.Sprintf("unknown add target %q (expected source, device, or rule)", rest[0]))
		return 2
	}
	return r.dispatchAddTarget(p, store, target, true)
}

func (r *Runner) dispatchAddTarget(p *Prompter, store *config.Store, target string, withIntro bool) int {
	var err error
	switch target {
	case "source":
		err = r.addSourceWizard(p, store, withIntro)
	case "device":
		err = r.addDeviceWizard(p, store, withIntro)
	case "rule":
		err = r.addRuleWizard(p, store, withIntro)
	}
	return r.handleWizardError(p, err, true)
}

func (r *Runner) runEdit(rest []string) int {
	r.prepareInteractive()
	defer pauseBeforeExitOnOwnConsole()

	p := r.prompter()
	store, err := config.OpenStore(r.ConfigDir)
	if err != nil {
		_, _ = fmt.Fprintf(r.Err, "Error: open config store: %v\n", err)
		return 1
	}

	var target string
	if len(rest) == 0 {
		p.Intro("AudioSync Edit", "Update an existing configuration")
		opt, selErr := p.Select("What would you like to edit?", []Option{
			{Value: "source", Label: "Music source", Hint: fmt.Sprintf("%d configured", len(store.Sources()))},
			{Value: "device", Label: "Target device", Hint: fmt.Sprintf("%d configured", len(store.Devices()))},
			{Value: "rule", Label: "Sync rule", Hint: fmt.Sprintf("%d configured", len(store.Mappings()))},
		}, 0)
		if selErr != nil {
			return r.handleWizardError(p, selErr, false)
		}
		target = opt.Value
		return r.dispatchEditTarget(p, store, target, false)
	}

	if len(rest) > 1 {
		r.printUsageError(fmt.Sprintf("unexpected argument %q for edit", rest[1]))
		return 2
	}

	switch strings.ToLower(rest[0]) {
	case "source", "sources", "src":
		target = "source"
	case "device", "devices", "dev":
		target = "device"
	case "rule", "rules", "mapping", "mappings":
		target = "rule"
	default:
		r.printUsageError(fmt.Sprintf("unknown edit target %q (expected source, device, or rule)", rest[0]))
		return 2
	}
	return r.dispatchEditTarget(p, store, target, true)
}

func (r *Runner) dispatchEditTarget(p *Prompter, store *config.Store, target string, withIntro bool) int {
	var err error
	switch target {
	case "source":
		err = r.editSourceWizard(p, store, withIntro)
	case "device":
		err = r.editDeviceWizard(p, store, withIntro)
	case "rule":
		err = r.editRuleWizard(p, store, withIntro)
	}
	return r.handleWizardError(p, err, true)
}

func (r *Runner) handleWizardError(p *Prompter, err error, showRail bool) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, ErrCancelled) {
		p.Cancel("Cancelled. No changes were saved.")
		return 130
	}
	if showRail {
		p.Error(err.Error())
		p.Cancel("Setup aborted.")
	} else {
		_, _ = fmt.Fprintf(r.Err, "Error: %v\n", err)
	}
	return 1
}

func (r *Runner) printVersion() {
	v := strings.TrimSpace(r.Version)
	if v == "" {
		v = updater.FallbackVersion
	}
	_, _ = fmt.Fprintf(r.Out, "audiosync v%s\n", v)
}

func (r *Runner) printUsageError(msg string) {
	t := r.themeFor(r.Err)
	_, _ = fmt.Fprintf(r.Err, "%s %s\n", t.red("Error:"), msg)
	_, _ = fmt.Fprintf(r.Err, "Run %s for usage.\n", t.cyan("audiosync --help"))
}

func (r *Runner) printHelp(topics []string) int {
	t := r.themeFor(r.Out)
	topic := strings.ToLower(strings.Join(topics, " "))

	switch topic {
	case "":
		_, _ = fmt.Fprintf(r.Out, "\n  %s %s\n", t.accent("AudioSync"), t.dim("v"+r.effectiveVersion()))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Keep USB players, DAPs, and SD cards in sync from the terminal or desktop."))
		_, _ = fmt.Fprintf(r.Out, "  %s\n", t.bold("USAGE"))
		_, _ = fmt.Fprintf(r.Out, "    audiosync                 %s\n", t.dim("Launch desktop app"))
		_, _ = fmt.Fprintf(r.Out, "    audiosync <command>       %s\n\n", t.dim("Run a terminal command"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n", t.bold("COMMANDS"))
		_, _ = fmt.Fprintf(r.Out, "    %s %s\n", t.cyan(fmt.Sprintf("%-30s", "start [--minimized]")), "Launch the desktop app (optionally in tray)")
		_, _ = fmt.Fprintf(r.Out, "    %s %s\n", t.cyan(fmt.Sprintf("%-30s", "add [source|device|rule]")), "Guided setup to add a source, device, or rule")
		_, _ = fmt.Fprintf(r.Out, "    %s %s\n", t.cyan(fmt.Sprintf("%-30s", "edit [source|device|rule]")), "Guided setup to edit a source, device, or rule")
		_, _ = fmt.Fprintf(r.Out, "    %s %s\n", t.cyan(fmt.Sprintf("%-30s", "list [sources|devices|rules]")), "Show configured sources, devices, and rules")
		_, _ = fmt.Fprintf(r.Out, "    %s %s\n", t.cyan(fmt.Sprintf("%-30s", "config [path|open]")), "Show or open config.json")
		_, _ = fmt.Fprintf(r.Out, "    %s %s\n", t.cyan(fmt.Sprintf("%-30s", "update [--check]")), "Check for and install AudioSync updates")
		_, _ = fmt.Fprintf(r.Out, "    %s %s\n", t.cyan(fmt.Sprintf("%-30s", "version")), "Print version information")
		_, _ = fmt.Fprintf(r.Out, "    %s %s\n\n", t.cyan(fmt.Sprintf("%-30s", "help [command]")), "Show help for a command")
		_, _ = fmt.Fprintf(r.Out, "  %s\n", t.bold("FLAGS"))
		_, _ = fmt.Fprintf(r.Out, "    %-30s %s\n", "-h, --help", "Show help")
		_, _ = fmt.Fprintf(r.Out, "    %-30s %s\n", "-v, -V, --version", "Print version")
		_, _ = fmt.Fprintf(r.Out, "    %-30s %s\n", "--config-dir <path>", "Use a custom configuration directory")
		_, _ = fmt.Fprintf(r.Out, "    %-30s %s\n\n", "--no-color", "Disable ANSI colors")
		_, _ = fmt.Fprintf(r.Out, "  %s\n", t.bold("EXAMPLES"))
		_, _ = fmt.Fprintf(r.Out, "    %s\n", t.dim("$ audiosync add source"))
		_, _ = fmt.Fprintf(r.Out, "    %s\n", t.dim("$ audiosync edit rule"))
		_, _ = fmt.Fprintf(r.Out, "    %s\n\n", t.dim("$ audiosync list"))
		return 0

	case "add":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync add [source|device|rule]"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Start an interactive, step-by-step setup wizard."))
		_, _ = fmt.Fprintf(r.Out, "  %s\n", t.bold("TARGETS"))
		_, _ = fmt.Fprintf(r.Out, "    %-14s %s\n", t.cyan("source"), "AudioStream, Subsonic, Jellyfin, Local folder, or SMB share")
		_, _ = fmt.Fprintf(r.Out, "    %-14s %s\n", t.cyan("device"), "Detected USB/SD drive or local folder target")
		_, _ = fmt.Fprintf(r.Out, "    %-14s %s\n\n", t.cyan("rule"), "Sync rule with content filter, folder layout, and transcoding")
		_, _ = fmt.Fprintf(r.Out, "  Run %s with no target to pick interactively.\n\n", t.cyan("audiosync add"))
		return 0

	case "edit":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync edit [source|device|rule]"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Interactively update an existing source, device, or sync rule."))
		_, _ = fmt.Fprintf(r.Out, "  %s\n", t.bold("TARGETS"))
		_, _ = fmt.Fprintf(r.Out, "    %-14s %s\n", t.cyan("source"), "Update source name, URL/path, credentials, or playlist filter")
		_, _ = fmt.Fprintf(r.Out, "    %-14s %s\n", t.cyan("device"), "Rename device, update folder path, or toggle auto-sync")
		_, _ = fmt.Fprintf(r.Out, "    %-14s %s\n\n", t.cyan("rule"), "Change target folder, scope, sync mode, layout, or conversion")
		_, _ = fmt.Fprintf(r.Out, "  Run %s with no target to pick interactively.\n\n", t.cyan("audiosync edit"))
		return 0

	case "edit source", "edit src", "edit sources":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync edit source"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Select a configured music source and update its settings (existing passwords are preserved unless changed)."))
		return 0

	case "edit device", "edit dev", "edit devices":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync edit device"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Select a configured target device and update its name, folder path, or auto-sync setting."))
		return 0

	case "edit rule", "edit mapping", "edit rules", "edit mappings":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync edit rule"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Select a configured sync rule and update its source, device, scope, layout, or audio conversion."))
		return 0

	case "add source", "source", "sources", "src", "add src", "add sources":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync add source"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Guided wizard to configure a music source and optionally test it."))
		_, _ = fmt.Fprintf(r.Out, "  %s\n", t.bold("SUPPORTED SOURCES"))
		_, _ = fmt.Fprintf(r.Out, "    • AudioStream   Your AudioStream server\n")
		_, _ = fmt.Fprintf(r.Out, "    • Subsonic      Navidrome / OpenSubsonic server\n")
		_, _ = fmt.Fprintf(r.Out, "    • Jellyfin      Jellyfin audio library (API key or login)\n")
		_, _ = fmt.Fprintf(r.Out, "    • Local folder  Music folder on this computer\n")
		_, _ = fmt.Fprintf(r.Out, "    • SMB share     NAS or network shared folder\n\n")
		return 0

	case "add device", "device", "devices", "dev", "add dev", "add devices":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync add device"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Guided wizard to register a USB/SD drive or add a local folder target."))
		_, _ = fmt.Fprintf(r.Out, "  %s\n", t.bold("BEHAVIOR"))
		_, _ = fmt.Fprintf(r.Out, "    • Scans connected removable/USB/SD drives automatically\n")
		_, _ = fmt.Fprintf(r.Out, "    • Writes a hidden device marker so drives are recognized across ports\n")
		_, _ = fmt.Fprintf(r.Out, "    • Lets you pick or create a local folder target when no drive is plugged in\n\n")
		return 0

	case "add rule", "rule", "rules", "mapping", "mappings", "add mapping", "add rules", "add mappings":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync add rule"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Guided wizard to create a sync rule between a source and a device."))
		_, _ = fmt.Fprintf(r.Out, "  %s\n", t.bold("STEPS"))
		_, _ = fmt.Fprintf(r.Out, "    1. Pick music source and target device (creates them inline if none exist)\n")
		_, _ = fmt.Fprintf(r.Out, "    2. Choose target subfolder and content scope (all, artists, albums, playlists)\n")
		_, _ = fmt.Fprintf(r.Out, "    3. Choose sync mode (mirror / keep all) and folder layout\n")
		_, _ = fmt.Fprintf(r.Out, "    4. Optionally configure FFmpeg audio conversion and bitrate\n\n")
		return 0

	case "list", "ls":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync list [sources|devices|rules]"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Display configured sources, devices (with live connection status), and sync rules."))
		return 0

	case "version":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync version"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Print the current AudioSync version."))
		return 0

	case "start":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync start [--minimized]"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Launch the AudioSync desktop app and return immediately."))
		_, _ = fmt.Fprintf(r.Out, "  %s\n", t.bold("FLAGS"))
		_, _ = fmt.Fprintf(r.Out, "    %-20s %s\n\n", "-m, --minimized", "Start minimized in the system tray")
		return 0

	case "update":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync update [--check] [--prerelease] [-y]"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Check GitHub releases for a newer version and install signed updates when supported."))
		_, _ = fmt.Fprintf(r.Out, "  %s\n", t.bold("FLAGS"))
		_, _ = fmt.Fprintf(r.Out, "    %-20s %s\n", "-c, --check", "Only check for updates without installing")
		_, _ = fmt.Fprintf(r.Out, "    %-20s %s\n", "--prerelease", "Include prerelease builds")
		_, _ = fmt.Fprintf(r.Out, "    %-20s %s\n\n", "-y, --yes", "Install without prompting for confirmation")
		return 0

	case "config", "cfg":
		_, _ = fmt.Fprintf(r.Out, "\n  %s\n", t.accent("audiosync config [path|open]"))
		_, _ = fmt.Fprintf(r.Out, "  %s\n\n", t.dim("Print the path to config.json or open it in your editor."))
		_, _ = fmt.Fprintf(r.Out, "  %s\n", t.bold("ACTIONS"))
		_, _ = fmt.Fprintf(r.Out, "    %-20s %s\n", "path", "Print the full path to config.json (default)")
		_, _ = fmt.Fprintf(r.Out, "    %-20s %s\n\n", "open, edit", "Open config.json in $VISUAL/$EDITOR or the OS default app")
		return 0

	default:
		r.printUsageError(fmt.Sprintf("no help available for %q", strings.Join(topics, " ")))
		return 2
	}
}

func (r *Runner) effectiveVersion() string {
	v := strings.TrimSpace(r.Version)
	if v == "" {
		return updater.FallbackVersion
	}
	return v
}

func (r *Runner) newTimeoutCtx(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}
