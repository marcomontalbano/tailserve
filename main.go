// Command tailserve serves the allowed development servers of this machine on the tailnet.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/marcomontalbano/tailserve/internal/allowlist"
	"github.com/marcomontalbano/tailserve/internal/buildinfo"
	"github.com/marcomontalbano/tailserve/internal/config"
	"github.com/marcomontalbano/tailserve/internal/control"
	"github.com/marcomontalbano/tailserve/internal/daemon"
	"github.com/marcomontalbano/tailserve/internal/discovery"
	"github.com/marcomontalbano/tailserve/internal/httpcheck"
	"github.com/marcomontalbano/tailserve/internal/status"
	"github.com/marcomontalbano/tailserve/internal/tailnet"
	"github.com/marcomontalbano/tailserve/internal/update"
	"github.com/marcomontalbano/tailserve/internal/wizard"
	"golang.org/x/term"
)

const usage = `tailserve serves the allowed development servers of this machine on your tailnet.

Usage:
  tailserve start     Serve the allowed Services until stopped, with the Dashboard at https://<machine>/ and http://localhost:7171/
  tailserve stop      Stop the running tailserve; everything it served goes offline
  tailserve status    Show the Services that are allowed or served, and why
      --all           Also show the Services no Rule matches
  tailserve allow     Pick running Services to serve, or add a Rule directly:
      --port          A port or a range, such as 5173 or 5173-5199
      --process       A Process name, such as node; with --port, both must match
      --note          A reminder of what the Rule is for
  tailserve deny      Pick Rules to remove, or remove the Rule given by --port and --process
  tailserve config    Open the config file in $EDITOR
  tailserve version   Show the version of tailserve
      --daemon        Also show the version of the running tailserve
  tailserve update    Update tailserve to the latest release, when installed with install.sh
  tailserve help      Show this help
`

// version and commit are set by release builds with
// -ldflags "-X main.version=0.1.0 -X main.commit=<sha>"; empty, they fall back to what Go recorded.
var version, commit string

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		return
	}

	var err error
	switch command := os.Args[1]; command {
	case "start":
		err = start()
	case "stop":
		err = stop()
	case "status":
		flags := flag.NewFlagSet("status", flag.ExitOnError)
		showAll := flags.Bool("all", false, "also show the Services no Rule matches")
		_ = flags.Parse(os.Args[2:])
		err = printStatus(*showAll)
	case "allow":
		flags := flag.NewFlagSet("allow", flag.ExitOnError)
		port := flags.String("port", "", "a port or a range, such as 5173 or 5173-5199")
		process := flags.String("process", "", "a Process name, such as node")
		note := flags.String("note", "", "a reminder of what the Rule is for")
		_ = flags.Parse(os.Args[2:])
		err = allow(*port, *process, *note)
	case "deny":
		flags := flag.NewFlagSet("deny", flag.ExitOnError)
		port := flags.String("port", "", "the port or range of the Rule to remove")
		process := flags.String("process", "", "the Process name of the Rule to remove")
		_ = flags.Parse(os.Args[2:])
		err = deny(*port, *process)
	case "config":
		err = editConfig()
	case "version", "--version":
		flags := flag.NewFlagSet("version", flag.ExitOnError)
		includesDaemon := flags.Bool("daemon", false, "also show the version of the running tailserve")
		_ = flags.Parse(os.Args[2:])
		err = printVersion(*includesDaemon)
	case "update":
		err = updateTailserve()
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "tailserve: unknown command %q\n\n%s", command, usage)
		os.Exit(2)
	}
	if errors.Is(err, wizard.ErrCancelled) {
		fmt.Println("Cancelled: nothing changed.")
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tailserve:", err)
		os.Exit(1)
	}
}

// start runs tailserve in the foreground until Ctrl-C, a termination signal, or `tailserve stop`.
func start() error {
	configPath, err := config.Path()
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	err = daemon.Run(ctx, configPath, buildinfo.Current(version, commit).Version, log.New(os.Stdout, "", log.Ltime))
	if errors.Is(err, control.ErrAlreadyRunning) {
		return errors.New("tailserve is already running: run `tailserve status` to see what it serves")
	}
	return err
}

// printVersion prints the version of this binary and, when includesDaemon, of the running tailserve.
func printVersion(includesDaemon bool) error {
	fmt.Print(buildinfo.Current(version, commit))
	if !includesDaemon {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	snapshot, err := control.FetchSnapshot(ctx)
	switch {
	case errors.Is(err, control.ErrNotRunning):
		fmt.Println("Daemon: not running")
	case err != nil:
		return err
	default:
		// A tailserve older than this field answers without a version.
		fmt.Println("Daemon: " + cmp.Or(snapshot.Version, "unknown"))
	}
	return nil
}

// releaseVersionPattern matches the version of a release build, such as "0.3.0".
var releaseVersionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// updateTailserve replaces this tailserve with the latest release when install.sh
// installed it, and says how to update it otherwise.
func updateTailserve() error {
	executablePath, err := os.Executable()
	if err != nil {
		return err
	}
	if resolvedPath, err := filepath.EvalSymlinks(executablePath); err == nil {
		executablePath = resolvedPath
	}
	goBinFolder := filepath.Join(cmp.Or(os.Getenv("GOPATH"), filepath.Join(os.Getenv("HOME"), "go")), "bin")

	switch update.InstallMethodOf(executablePath, goBinFolder) {
	case update.Homebrew:
		fmt.Println("tailserve was installed with Homebrew: run `brew upgrade tailserve`.")
		return nil
	case update.Package:
		fmt.Println("tailserve was installed from a .deb or .rpm: install the new package from " + update.ReleasesURL + "/latest.")
		return nil
	case update.GoInstall:
		fmt.Println("tailserve was installed with Go: run `go install github.com/marcomontalbano/tailserve@latest`.")
		return nil
	}

	currentVersion := buildinfo.Current(version, commit).Version
	if !releaseVersionPattern.MatchString(currentVersion) {
		return fmt.Errorf("this is a development build (%s), not a release: build it again from the sources", currentVersion)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	latestVersion, err := update.LatestVersion(ctx, http.DefaultClient, update.ReleasesURL)
	if err != nil {
		return err
	}
	if latestVersion == currentVersion {
		fmt.Printf("tailserve %s is the latest version.\n", currentVersion)
		return nil
	}

	fmt.Printf("Updating tailserve %s to %s...\n", currentVersion, latestVersion)
	if err := update.Install(ctx, http.DefaultClient, update.ReleasesURL, latestVersion, runtime.GOOS, runtime.GOARCH, executablePath); err != nil {
		return err
	}
	fmt.Printf("Updated tailserve to %s.\n", latestVersion)

	statusCtx, statusCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer statusCancel()
	if _, err := control.FetchSnapshot(statusCtx); err == nil {
		fmt.Println("The running tailserve still runs the old version: run `tailserve stop`, then `tailserve start`.")
	}
	return nil
}

// stop asks the running tailserve to stop and waits until it has.
func stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := control.RequestStop(ctx); err != nil {
		return err
	}
	fmt.Println("tailserve stopped: nothing is served any more")
	return nil
}

// printStatus prints the Snapshot of the running tailserve or, when none runs,
// works out what it would serve. Rows no Rule matches are left out unless showAll is set.
func printStatus(showAll bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	snapshot, err := currentSnapshot(ctx)
	if err != nil {
		return err
	}
	return printSnapshot(snapshot, showAll)
}

// currentSnapshot returns the Snapshot of the running tailserve or, when none runs, works out what it would serve.
func currentSnapshot(ctx context.Context) (status.Snapshot, error) {
	snapshot, err := control.FetchSnapshot(ctx)
	if errors.Is(err, control.ErrNotRunning) {
		return describeWithoutTailserve(ctx)
	}
	return snapshot, err
}

// allow adds the Rule given by port, process and note or, when neither port nor
// process is given, asks which running Services to serve.
func allow(portText, process, note string) error {
	configPath, err := config.Path()
	if err != nil {
		return err
	}

	var rules []allowlist.Rule
	if portText == "" && process == "" {
		if note != "" {
			return errors.New("--note needs --port or --process")
		}
		if rules, err = chooseRulesToAdd(); err != nil {
			return err
		}
		if len(rules) == 0 {
			fmt.Println("Nothing chosen: nothing changed.")
			return nil
		}
	} else {
		rule, err := ruleFromFlags(portText, process)
		if err != nil {
			return err
		}
		rule.Note = note
		rules = []allowlist.Rule{rule}
	}

	hasAddedRule := false
	for _, rule := range rules {
		added, err := config.AddRule(configPath, rule)
		if err != nil {
			return err
		}
		if added {
			hasAddedRule = true
			fmt.Printf("Allowed %s.\n", rule)
		} else {
			fmt.Printf("Already allowed: %s.\n", rule)
		}
	}
	if hasAddedRule {
		printWhenItApplies()
	}
	return nil
}

// chooseRulesToAdd runs the allow wizard over the running Services that are not served yet.
func chooseRulesToAdd() ([]allowlist.Rule, error) {
	if err := requireTerminal("allow"); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snapshot, err := currentSnapshot(ctx)
	if err != nil {
		return nil, err
	}

	var unservedRows []status.Row
	for _, row := range snapshot.Rows {
		if row.State == status.NotAllowed || row.State == status.Locked {
			unservedRows = append(unservedRows, row)
		}
	}
	if len(unservedRows) == 0 {
		fmt.Println("Every running Service is already allowed.")
		return nil, nil
	}
	// An unreadable config marks no random ports: allow reports the config error when it writes the Rules.
	var randomPorts *allowlist.PortRange
	if configPath, err := config.Path(); err == nil {
		if loadedConfig, err := config.Load(configPath); err == nil {
			randomPorts = loadedConfig.Allowlist.RandomPorts
		}
	}
	return wizard.ChooseRulesToAdd(unservedRows, answersHTTPOf(unservedRows), randomPorts)
}

// answersHTTPOf checks every Service of rows for HTTP at once, so a few silent
// ports do not add up to a long wait, and returns a lookup of the answers.
func answersHTTPOf(rows []status.Row) func(discovery.Service) bool {
	answers := make([]bool, len(rows))
	var waitGroup sync.WaitGroup
	for index, row := range rows {
		waitGroup.Go(func() { answers[index] = httpcheck.AnswersHTTP(row.Service) })
	}
	waitGroup.Wait()

	type serviceKey struct {
		pid  int
		port uint16
	}
	answersByService := map[serviceKey]bool{}
	for index, row := range rows {
		answersByService[serviceKey{row.Service.PID, row.Service.Port}] = answers[index]
	}
	return func(service discovery.Service) bool {
		return answersByService[serviceKey{service.PID, service.Port}]
	}
}

// deny removes the Rule given by port and process or, when neither is given, asks which Rules to remove.
func deny(portText, process string) error {
	configPath, err := config.Path()
	if err != nil {
		return err
	}

	var isChosen func(allowlist.Rule) bool
	if portText == "" && process == "" {
		if err := requireTerminal("deny"); err != nil {
			return err
		}
		loadedConfig, err := config.Load(configPath)
		if err != nil {
			return err
		}
		list := loadedConfig.Allowlist
		if len(list.Rules) == 0 {
			fmt.Println("Nothing is allowed: there is no Rule to remove.")
			return nil
		}
		chosenRules, err := wizard.ChooseRulesToRemove(list.Rules)
		if err != nil {
			return err
		}
		isChosen = func(rule allowlist.Rule) bool {
			for _, chosenRule := range chosenRules {
				if config.SameRule(rule, chosenRule) {
					return true
				}
			}
			return false
		}
	} else {
		ruleToRemove, err := ruleFromFlags(portText, process)
		if err != nil {
			return err
		}
		isChosen = func(rule allowlist.Rule) bool { return config.SameRule(rule, ruleToRemove) }
	}

	removedRules, err := config.RemoveRules(configPath, isChosen)
	if err != nil {
		return err
	}
	if len(removedRules) == 0 {
		if portText != "" || process != "" {
			return errors.New("no Rule matches exactly these flags: run `tailserve deny` to pick from the list")
		}
		fmt.Println("Nothing chosen: nothing changed.")
		return nil
	}
	for _, rule := range removedRules {
		fmt.Printf("Removed %s.\n", rule)
	}
	printWhenItApplies()
	return nil
}

// ruleFromFlags builds the Rule that --port and --process describe.
func ruleFromFlags(portText, process string) (allowlist.Rule, error) {
	rule := allowlist.Rule{Process: process}
	if portText != "" {
		portRange, err := allowlist.ParsePortRange(portText)
		if err != nil {
			return rule, err
		}
		rule.Port = &portRange
	}
	return rule, nil
}

// printWhenItApplies says whether a running tailserve picks up a config change, or one has to be started.
func printWhenItApplies() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := control.FetchSnapshot(ctx); err == nil {
		fmt.Printf("The running tailserve applies it within %s.\n", daemon.PollInterval)
	} else {
		fmt.Println("Run `tailserve start` to serve the allowed Services.")
	}
}

// requireTerminal fails when stdin is not a terminal, where the wizard of command cannot ask anything.
func requireTerminal(command string) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return fmt.Errorf("`tailserve %s` without flags needs a terminal: pass --port or --process instead", command)
	}
	return nil
}

// editConfig opens the config file in $VISUAL or $EDITOR, creating it first if needed.
func editConfig() error {
	configPath, err := config.Path()
	if err != nil {
		return err
	}
	if _, err := config.EnsureFile(configPath); err != nil {
		return err
	}

	editor := cmp.Or(os.Getenv("VISUAL"), os.Getenv("EDITOR"), "vi")
	// The variable may carry arguments, such as "code --wait".
	editorWords := strings.Fields(editor)
	command := exec.Command(editorWords[0], append(editorWords[1:], configPath)...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("running %s: %w", editor, err)
	}

	if _, err := config.Load(configPath); err != nil {
		return fmt.Errorf("the config is invalid, so a running tailserve keeps the previous one: %w", err)
	}
	return nil
}

// describeWithoutTailserve builds the Snapshot `status` shows when tailserve is
// not running: every mapping is outside tailserve, and nothing allowed is Served.
func describeWithoutTailserve(ctx context.Context) (status.Snapshot, error) {
	services, err := (&discovery.LsofScanner{}).Scan(ctx)
	if err != nil {
		return status.Snapshot{}, err
	}

	snapshot := status.Snapshot{}
	list := allowlist.New(nil, nil)
	if snapshot.ConfigPath, err = config.Path(); err != nil {
		snapshot.ConfigError = err.Error()
	} else if loadedConfig, err := config.Load(snapshot.ConfigPath); err != nil {
		snapshot.ConfigError = err.Error()
	} else {
		list = loadedConfig.Allowlist
	}
	snapshot.RuleCount = len(list.Rules)

	serves, err := tailnet.ListServes(ctx, tailnet.NewClient())
	if err != nil {
		snapshot.TailscaleError = err.Error()
	}
	snapshot.Rows = status.Describe(services, list, serves, nil, "", httpcheck.NewChecker().AnswersHTTP)
	status.MarkNotServed(snapshot.Rows, "tailserve is not running")
	return snapshot, nil
}

func printSnapshot(snapshot status.Snapshot, showAll bool) error {
	if snapshot.Running {
		fmt.Printf("tailserve:  running (pid %d)\n", snapshot.PID)
		if snapshot.DashboardURL != "" {
			fmt.Println("Dashboard:  " + snapshot.DashboardURL)
		} else {
			fmt.Println("Dashboard:  not served: " + snapshot.DashboardError)
		}
		if snapshot.DashboardLocalURL != "" {
			fmt.Println("Local:      " + snapshot.DashboardLocalURL)
		}
		if snapshot.DashboardLocalError != "" {
			fmt.Println("            " + snapshot.DashboardLocalError)
		}
	} else {
		fmt.Println("tailserve:  not running")
	}

	if snapshot.ConfigError != "" {
		fmt.Println("Config:     error: " + snapshot.ConfigError)
	} else {
		fmt.Printf("Config:     %s (%d Rules)\n", snapshot.ConfigPath, snapshot.RuleCount)
	}
	if snapshot.TailscaleError != "" {
		fmt.Println("Tailscale:  " + snapshot.TailscaleError)
	} else {
		fmt.Println("Tailscale:  connected")
	}
	fmt.Println()

	var shownRows []status.Row
	notAllowedCount, randomPortCount := 0, 0
	for _, row := range snapshot.Rows {
		switch {
		case showAll:
		case row.State == status.NotAllowed:
			notAllowedCount++
			continue
		case row.State == status.RandomPort:
			randomPortCount++
			continue
		}
		shownRows = append(shownRows, row)
	}

	if len(shownRows) == 0 {
		fmt.Println("No Service is allowed or served.")
	} else {
		table := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(table, "PORT\tTOOL\tREPOSITORY\tPID\tSTATE\tDETAIL")
		for _, row := range shownRows {
			repositoryName := "-"
			if row.Service.Repository != nil {
				repositoryName = row.Service.Repository.Name
			}
			// A container port found through Docker has no PID: its process belongs to root.
			pid := "-"
			if row.Service.PID != 0 {
				pid = strconv.Itoa(row.Service.PID)
			}
			fmt.Fprintf(table, "%d\t%s\t%s\t%s\t%s\t%s\n",
				row.Service.Port, row.Service.ToolWithProcessName(), repositoryName, pid, row.State, row.Detail)
		}
		if err := table.Flush(); err != nil {
			return err
		}
	}

	if notAllowedCount > 0 {
		fmt.Printf("\n%d more Services are not allowed by any Rule: run `tailserve status --all` to list them.\n", notAllowedCount)
	}
	if randomPortCount > 0 {
		fmt.Printf("\n%d more Services run on ports the system picked at random, usually internal: run `tailserve status --all` to list them.\n", randomPortCount)
	}
	if snapshot.RuleCount == 0 && snapshot.ConfigError == "" {
		fmt.Println("\nNothing is allowed yet: run `tailserve allow` to pick the Services to serve.")
	}
	return nil
}
