package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	log "github.com/sirupsen/logrus"

	"github.com/netspeedy/blackhole-threats/internal/bgp"
	"github.com/netspeedy/blackhole-threats/internal/buildinfo"
	"github.com/netspeedy/blackhole-threats/internal/config"
	"github.com/netspeedy/blackhole-threats/internal/logging"
)

// logVersion is the release the binary came from, without its v, or the build's own version when
// it isn't a release.
func logVersion() string {
	if tag := buildinfo.TagVersion(); tag != "unknown" {
		return strings.TrimPrefix(tag, "v")
	}
	return buildinfo.DisplayVersion()
}

// releaseVersion is the release a person would name, which a candidate's version gives before its
// -rc.N.
func releaseVersion() string {
	release, _, _ := strings.Cut(logVersion(), "-rc.")
	return release
}

// logStartup logs the start-up block of a daemon: the headline, then the settings it runs with.
func logStartup(cfgPath string, cfg config.File, configuredFeeds, extraFeeds int, refreshInterval time.Duration) {
	peers := make([]string, 0, len(cfg.GoBGP.Neighbors))
	for _, neighbor := range cfg.GoBGP.Neighbors {
		peers = append(peers, neighbor.Config.NeighborAddress)
	}
	peersText := strings.Join(peers, ", ")
	if len(peers) == 0 {
		peersText = "none"
	}
	feedsText := strconv.Itoa(configuredFeeds + extraFeeds)
	if extraFeeds > 0 {
		feedsText += fmt.Sprintf(" (%d from -feed)", extraFeeds)
	}
	community := defaultCommunityField(cfg.GoBGP.Global.Config.As)
	communityText := community + " for feeds without their own"
	if community == "none" {
		communityText = "none, so every feed sets its own"
	}

	logging.Started("server", fmt.Sprintf("blackhole-threats %s started", releaseVersion()),
		logging.Setting{Label: "Build", Key: "build", Value: buildinfo.Build()},
		logging.Setting{Label: "Config", Key: "config", Value: cfgPath},
		logging.Setting{Label: "Feeds", Key: "feeds", Value: configuredFeeds + extraFeeds, Text: feedsText},
		logging.Setting{Label: "Refresh", Key: "refresh", Value: refreshInterval, Text: "every " + logging.FormatDuration(refreshInterval)},
		logging.Setting{Label: "Local AS", Key: "local_as", Value: cfg.GoBGP.Global.Config.As},
		logging.Setting{Label: "Router ID", Key: "router_id", Value: cfg.GoBGP.Global.Config.RouterId},
		logging.Setting{Label: "Peers", Key: "peers", Value: peers, Text: peersText},
		logging.Setting{Label: "Community", Key: "default_community", Value: community, Text: communityText},
		logging.Setting{Label: "Min IPv4", Key: "min_ipv4_prefix_length", Value: cfg.Limits.MinIPv4(), Text: fmt.Sprintf("/%d", cfg.Limits.MinIPv4())},
		logging.Setting{Label: "Min IPv6", Key: "min_ipv6_prefix_length", Value: cfg.Limits.MinIPv6(), Text: fmt.Sprintf("/%d", cfg.Limits.MinIPv6())},
		logging.Setting{Label: "Built", Key: "built", Value: buildinfo.BuildDate},
		logging.Setting{Label: "Go", Key: "go", Value: fmt.Sprintf("%s %s/%s", runtime.Version(), runtime.GOOS, runtime.GOARCH)},
	)
}

// logRunStarted is the one line a -once run starts with in place of the start-up block.
func logRunStarted(cfgPath string, cfg config.File, feeds int) {
	logging.With("server",
		"version", logVersion(),
		"commit", buildinfo.ShortCommit(),
		"config", cfgPath,
		"feeds", feeds,
		"peers", len(cfg.GoBGP.Neighbors),
		"local_as", cfg.GoBGP.Global.Config.As,
		"router_id", cfg.GoBGP.Global.Config.RouterId,
		"default_community", defaultCommunityField(cfg.GoBGP.Global.Config.As),
		"min_ipv4_prefix_length", cfg.Limits.MinIPv4(),
		"min_ipv6_prefix_length", cfg.Limits.MinIPv6(),
	).Info("Run started")
}

// refreshSignals start a refresh. SIGHUP is handled like SIGUSR1, the usual reload signal for a
// daemon: left to Go's default it would end the process without the clean shutdown, so a stray
// SIGHUP would drop every route, and there's no config reload for it to mean instead.
var refreshSignals = []os.Signal{syscall.SIGUSR1, syscall.SIGHUP}

// defaultCommunityField is the default community for the start-up log, or "none" for a 4-byte
// ASN, which doesn't have one.
func defaultCommunityField(asn uint32) string {
	community, ok := config.DefaultCommunity(asn)
	if !ok {
		return "none"
	}
	return community.String()
}

// cliFlags holds the command-line flags' values.
type cliFlags struct {
	cfgPath     string
	checkConfig bool
	debug       bool
	logFormat   string
	logLevel    string
	once        bool
	refreshRate time.Duration
	showVersion bool
	extraFeeds  config.FeedList
}

// defineFlags registers every command-line flag on fs. main registers them on flag.CommandLine,
// and the CLI reference test on a set of its own.
func defineFlags(fs *flag.FlagSet, f *cliFlags) {
	fs.StringVar(&f.cfgPath, "conf", "blackhole-threats.yaml", "Configuration file")
	fs.BoolVar(&f.checkConfig, "check-config", false, "Validate configuration and exit")
	fs.BoolVar(&f.debug, "debug", false, "Enable debug logging")
	fs.StringVar(&f.logFormat, "log-format", "console", "Log format (console, json or logfmt)")
	fs.StringVar(&f.logLevel, "log-level", "info", "Log level (panic, fatal, error, warn, info, debug, trace)")
	fs.BoolVar(&f.once, "once", false, "Run a single refresh cycle and exit")
	fs.DurationVar(&f.refreshRate, "refresh-rate", 2*time.Hour, "Refresh timer")
	fs.BoolVar(&f.showVersion, "version", false, "Print version information and exit")
	fs.Var(&f.extraFeeds, "feed", "Threat intelligence feed (use multiple times)")
}

// argumentError describes the first argument left over after the flags, or returns "" when there
// isn't one. blackhole-threats takes only flags, and the flag package stops at the first word that
// isn't one, so without this a flag missing its dash, such as check-config, was ignored along with
// every flag after it, and the daemon started as usual.
func argumentError(fs *flag.FlagSet) string {
	if fs.NArg() == 0 {
		return ""
	}

	arg := fs.Arg(0)
	if fs.Lookup(arg) != nil {
		return fmt.Sprintf("unexpected argument %q; did you mean -%s?", arg, arg)
	}
	return fmt.Sprintf("unexpected argument %q; blackhole-threats takes only flags", arg)
}

// logFormatName is -log-format when it's given, and otherwise LOG_FORMAT, which the container's
// entrypoint reads too.
func logFormatName(fs *flag.FlagSet, value string) string {
	given := false
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == "log-format" })
	if env := os.Getenv("LOG_FORMAT"); !given && env != "" {
		return env
	}
	return value
}

func main() {
	stdout, stderr := logging.StandardStreams()
	logging.NewOutput(logging.Console, stdout, stderr).Use(log.StandardLogger())

	var flags cliFlags
	defineFlags(flag.CommandLine, &flags)
	flag.Parse()
	// Exit the way the flag package does for a bad flag: the error, then the usage, then code 2.
	if msg := argumentError(flag.CommandLine); msg != "" {
		fmt.Fprintln(flag.CommandLine.Output(), msg)
		flag.Usage()
		os.Exit(2)
	}

	if flags.showVersion {
		fmt.Printf("blackhole-threats %s\ncommit: %s\nbuilt: %s\n", buildinfo.DisplayVersion(), buildinfo.Commit, buildinfo.BuildDate)
		return
	}

	formatName := logFormatName(flag.CommandLine, flags.logFormat)
	format, known := logging.ParseFormat(formatName)
	output := logging.NewOutput(format, stdout, stderr)
	output.Use(log.StandardLogger())
	if !known {
		logging.With("config", "log_format", formatName).Warn("Log format unknown")
	}

	selectedLogLevel := flags.logLevel
	if flags.debug {
		selectedLogLevel = "debug"
	}

	parsedLogLevel, err := log.ParseLevel(selectedLogLevel)
	if err != nil {
		logging.With("config", "log_level", selectedLogLevel).WithError(err).Fatal("Log level invalid")
	}
	log.SetLevel(parsedLogLevel)

	cfg, err := config.Load(flags.cfgPath)
	if err != nil {
		logging.With("config", "path", flags.cfgPath).WithError(err).Fatal("Config load failed")
	}
	if err := cfg.Validate(); err != nil {
		logging.With("config", "path", flags.cfgPath).WithError(err).Fatal("Config invalid")
	}

	feeds := append([]config.Feed{}, cfg.Feeds...)
	feeds = append(feeds, flags.extraFeeds...)
	if err := config.ValidateFeeds(feeds, cfg.GoBGP.Global.Config.As); err != nil {
		logging.With("config").WithError(err).Fatal("Feed config invalid")
	}
	if flags.refreshRate <= 0 {
		logging.With("config", "refresh_rate", flags.refreshRate).Fatal("Refresh rate invalid")
	}
	if flags.checkConfig {
		fmt.Printf("configuration OK: %d feed(s)\n", len(feeds))
		return
	}
	if flags.once {
		logRunStarted(flags.cfgPath, cfg, len(feeds))
	} else {
		logStartup(flags.cfgPath, cfg, len(cfg.Feeds), len(flags.extraFeeds), flags.refreshRate)
	}

	router, err := bgp.New(&cfg.GoBGP, cfg.Limits, output)
	if err != nil {
		logging.With("server").WithError(err).Fatal("BGP server start failed")
	}

	sigC := make(chan os.Signal, 1)
	signal.Notify(sigC, refreshSignals...)
	defer signal.Stop(sigC)

	shutdownSignals := make(chan os.Signal, 1)
	signal.Notify(shutdownSignals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(shutdownSignals)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := router.Run(ctx, feeds, flags.refreshRate, sigC, flags.once); err != nil {
		if stopErr := router.Stop(); stopErr != nil {
			logging.With("server").WithError(stopErr).Warn("BGP server stop failed")
		}
		os.Exit(1)
	}

	stopping := logging.With("server")
	select {
	case sig := <-shutdownSignals:
		stopping = logging.With("server", "signal", bgp.SignalName(sig))
	default:
	}
	stopping.Info("Stopping")

	if err := router.Stop(); err != nil {
		logging.With("server").WithError(err).Warn("BGP server stop failed")
	} else {
		logging.With("server").Info("Stopped")
	}
}
