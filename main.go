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
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const usage = `Usage: broomstick [command] [options]

  tui        Browse storage in the terminal (interactive default)
  scan       Measure a volume or directory and optionally save a baseline
  doctor     Inspect APFS capacity, snapshots and open unlinked files
  compare    Show growth between two saved scans
  plan       Rank cleanup candidates from a saved scan or a fresh scan
  agent      Print a read-only JSON report of disk usage and cleanup candidates
  delete     Preview one path and optionally remove it permanently
  queue      Review or change the list of paths queued for cleanup
  skill      Print the bundled Claude Code and Codex skill
  version    Print the version and check for a newer release

Run broomstick skill install to add the skill to Claude Code and Codex.
In a new session, ask "Use Broomstick to find space I can free."
Run broomstick and press 9 to review the paths you approved.

Run broomstick <command> --help for options.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "broomstick:", display(err.Error()))
			os.Exit(1)
		}
	}
}

func defaultRoot() string {
	if file, err := os.Stat(dataRoot); err == nil && file.IsDir() {
		return dataRoot
	}
	return "/"
}

func run(ctx context.Context, args []string, out, stderr io.Writer) error {
	if len(args) == 0 && interactive(out) {
		return runTUI(ctx, nil, out, stderr)
	}
	if len(args) > 0 {
		switch args[0] {
		case "help", "-h", "--help":
			fmt.Fprint(out, usage)
			return nil
		case "version", "--version", "-v":
			return runVersion(ctx, out)
		case "tui":
			return runTUI(ctx, args[1:], out, stderr)
		case "scan":
			return runScan(ctx, args[1:], out, stderr, false)
		case "plan":
			return runScan(ctx, args[1:], out, stderr, true)
		case "agent":
			return runAgent(ctx, args[1:], out, stderr)
		case "queue":
			return runQueue(ctx, args[1:], out, stderr)
		case "skill":
			return runSkill(args[1:], out, stderr)
		case "compare":
			return runCompare(args[1:], out, stderr)
		case "doctor":
			flags := newFlags("doctor", "broomstick doctor [options]", stderr)
			root := flags.String("root", defaultRoot(), "report on the volume containing this directory")
			jsonOutput := flags.Bool("json", false, "write JSON")
			if err := parseFlags(flags, args[1:], 0); err != nil {
				return err
			}
			report, err := doctor(ctx, *root)
			if err != nil {
				return err
			}
			if *jsonOutput {
				return json.NewEncoder(out).Encode(report)
			}
			writeDoctor(out, report)
			return nil
		case "delete":
			return runDelete(ctx, args[1:], out, stderr)
		default:
			if !strings.HasPrefix(args[0], "-") {
				return fmt.Errorf("unknown command %q. Run broomstick --help", args[0])
			}
			// Bare options run scan, except --no-scan, which only the TUI takes.
			if interactive(out) && slices.ContainsFunc(args, func(a string) bool {
				return a == "--no-scan" || a == "-no-scan" || strings.HasPrefix(a, "--no-scan=") || strings.HasPrefix(a, "-no-scan=")
			}) {
				return runTUI(ctx, args, out, stderr)
			}
		}
	}
	return runScan(ctx, args, out, stderr, false)
}

func newFlags(command, syntax string, w io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(w)
	flags.Usage = func() {
		fmt.Fprintln(w, "Usage:", syntax)
		flags.PrintDefaults()
	}
	return flags
}

func parseFlags(flags *flag.FlagSet, args []string, count int) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != count {
		flags.Usage()
		return fmt.Errorf("expected %d positional argument(s)", count)
	}
	return nil
}

func runScan(ctx context.Context, args []string, out, stderr io.Writer, plan bool) error {
	name := "scan"
	if plan {
		name = "plan"
	}
	flags := newFlags(name, "broomstick "+name+" [options]", stderr)
	root := flags.String("root", defaultRoot(), "directory to scan, including hidden entries")
	top := flags.Int("top", 15, "rows per ranking")
	depth := flags.Int("depth", 5, "directory levels to report, with full traversal at any depth")
	minMB := flags.Int64("min-mb", 64, "minimum size in decimal MB for file rankings and cleanup candidates")
	jsonOutput := flags.Bool("json", false, "write JSON")
	progress := flags.Bool("progress", false, "show periodically how many entries have been visited")
	var from, save, action, rank string
	var days int
	if plan {
		flags.StringVar(&from, "from", "", "use a saved scan")
		flags.StringVar(&action, "action", "", "filter to an action such as cargo-build, worktree or tool-cache")
		flags.StringVar(&rank, "rank", "private", "rank candidates by private or allocated bytes")
		flags.IntVar(&days, "days", 7, "minimum age in calendar days based on newest modification, or 0 for any age")
	} else {
		flags.StringVar(&save, "save", "", "save a new private JSON snapshot, compressed for .gz paths")
	}
	if err := parseFlags(flags, args, 0); err != nil {
		return err
	}
	if *top < 1 || *top > 10000 || *depth < 0 || *depth > 1000 || *minMB < 0 || *minMB > 9_000_000_000_000 ||
		days < 0 || days > 36500 {
		return errors.New("invalid --top, --depth, --min-mb or --days")
	}

	if plan && rank != "private" && rank != "allocated" {
		return errors.New("--rank must be private or allocated")
	}
	if action != "" && actionAdvice[action] == "" {
		return fmt.Errorf("unknown cleanup action %q", action)
	}
	var report *scanReport
	var err error
	if from != "" {
		report, err = loadScan(from)
	} else {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return homeErr
		}
		opts := scanOptions{Root: *root, Home: home, Depth: *depth, Top: *top, MinBytes: *minMB * 1_000_000}
		if info, infoErr := inspectDisk(ctx, *root); infoErr == nil {
			opts.VolumeID = info.VolumeUUID
		}
		if file, ok := stderr.(*os.File); *progress || ok && terminal(file) {
			opts.Progress = func(entries int64, path string) {
				fmt.Fprintf(stderr, "%d entries  %s\n", entries, display(path))
			}
		}
		report, err = scan(ctx, opts)
	}
	if err != nil {
		return err
	}
	if save != "" {
		if err := saveScan(save, report); err != nil {
			return fmt.Errorf("save %s: %w", save, err)
		}
		fmt.Fprintln(stderr, "Saved", display(save))
	}
	if plan {
		items := planItems(report, days, *top, time.Now(), action, rank)
		if *jsonOutput {
			return json.NewEncoder(out).Encode(items)
		}
		fmt.Fprintf(out, "%s | scan %s | candidates at least %s and %d days old\n",
			display(report.Root), report.Started.Format("2006-01-02 15:04"),
			humanBytes(report.MinBytes), days)
		if len(items) == 0 {
			fmt.Fprintln(out, "No matching cleanup candidates.")
		}
		writeItems(out, "Cleanup review", items, *top, true)
		return nil
	}
	if *jsonOutput {
		return json.NewEncoder(out).Encode(report)
	}
	writeScan(out, report, *top)
	return nil
}

func runCompare(args []string, out, stderr io.Writer) error {
	flags := newFlags("compare", "broomstick compare [options] OLD.json NEW.json", stderr)
	top := flags.Int("top", 15, "rows per ranking")
	jsonOutput := flags.Bool("json", false, "write JSON")
	if err := parseFlags(flags, args, 2); err != nil {
		return err
	}
	if *top < 1 || *top > 10000 {
		return errors.New("--top must be between 1 and 10000")
	}
	old, err := loadScan(flags.Arg(0))
	if err != nil {
		return err
	}
	newer, err := loadScan(flags.Arg(1))
	if err != nil {
		return err
	}
	delta, err := compareScans(old, newer)
	if err != nil {
		return err
	}
	if *jsonOutput {
		return json.NewEncoder(out).Encode(delta)
	}
	writeDelta(out, delta, *top)
	return nil
}

func localRemovalPath(path string) string {
	path = alias(path)
	if tmpPath, ok := strings.CutPrefix(path, "/tmp/"); ok {
		path = "/private/tmp/" + tmpPath
	}
	return path
}

func deletionTarget(input, home string) (string, os.FileInfo, error) {
	path, err := filepath.Abs(input)
	if err != nil {
		return "", nil, err
	}
	path = localRemovalPath(path)
	rel, ok := relativeWithin(home, path)
	if !ok && filepath.Dir(path) != "/private/tmp" {
		return "", nil, errors.New("choose a home directory item or a direct child of /private/tmp")
	}
	rel = strings.ToLower(rel)
	top, _, _ := strings.Cut(rel, "/")
	if slices.Contains([]string{".trash", ".ssh", ".gnupg", ".git"}, top) ||
		slices.Contains([]string{"applications", "desktop", "documents", "downloads", "library",
			"movies", "music", "pictures", "code", "workspace", "orca"}, rel) ||
		rel == "library/cloudstorage" || strings.HasPrefix(rel, "library/cloudstorage/") ||
		rel == "library/mobile documents" || strings.HasPrefix(rel, "library/mobile documents/") {
		return "", nil, errors.New("choose an individual local item outside protected or cloud-synced paths")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", nil, err
	}
	if resolved != path {
		return "", nil, errors.New("choose the local item directly without symlinks")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", nil, err
	}
	homeInfo, err := os.Stat(home)
	if err != nil {
		return "", nil, err
	}
	st, homeSt := info.Sys().(*syscall.Stat_t), homeInfo.Sys().(*syscall.Stat_t)
	if int(st.Uid) != os.Geteuid() || st.Dev != homeSt.Dev ||
		(!info.IsDir() && !info.Mode().IsRegular()) {
		return "", nil, errors.New("choose a directory or regular file you own on your home volume")
	}
	return path, info, nil
}

func runDelete(ctx context.Context, args []string, out, stderr io.Writer) error {
	flags := newFlags("delete", "broomstick delete [--apply] [--measure] PATH", stderr)
	apply := flags.Bool("apply", false, "confirm on a terminal and permanently delete")
	measure := flags.Bool("measure", false, "scan the directory for a fresh size estimate")
	if err := parseFlags(flags, args, 1); err != nil {
		return err
	}
	if *apply && !terminal(os.Stdin) {
		return errors.New("--apply requires an interactive terminal")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	home, err = canonicalDir(home)
	if err != nil {
		return err
	}
	home = alias(home)
	history := historyDir(home)
	if err := recoverDeletion(history); err != nil {
		fmt.Fprintln(stderr, err)
	}
	path, identity, err := deletionTarget(flags.Arg(0), home)
	if err != nil {
		return err
	}
	size := humanBytes(identity.Sys().(*syscall.Stat_t).Blocks*512) + " allocated"
	if identity.IsDir() {
		size = "directory"
	}
	if identity.IsDir() && *measure {
		report, scanErr := scan(ctx, scanOptions{Root: path, Home: home})
		if scanErr != nil {
			return scanErr
		}
		size = humanBytes(report.Total.Allocated) + " allocated"
		if len(report.Issues) != 0 {
			fmt.Fprintln(out, "Directory measurement is partial.")
		}
	}
	fmt.Fprintf(out, "Permanent deletion preview   %s   %s\n", size, display(path))
	if !*apply {
		return nil
	}
	fmt.Fprint(out, "Type delete to permanently delete this item: ")
	reply, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil || strings.TrimSpace(reply) != "delete" {
		return errors.New("confirmation canceled")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := deleteConfirmed(ctx, path, home, history, identity); err != nil {
		return err
	}
	fmt.Fprintf(out, "Deleted %s\n", display(path))
	if err := forgetInSavedScan(history, path); err != nil {
		fmt.Fprintln(stderr, "Saved scan not updated:", err)
	}
	return nil
}

// forgetInSavedScan takes a deleted path out of the newest saved scan that
// covers it and records the new free space, so the TUI and queue add see the
// deletion without a rescan. The size comes off only when the scan listed the
// path; an unlisted path is below the scan's size cutoffs.
func forgetInSavedScan(history, path string) error {
	saved, report, err := newestSavedScan(history)
	if err != nil {
		return nil
	}
	if _, ok := relativeWithin(localRemovalPath(report.Root), path); !ok {
		return nil
	}
	var deleted []item
	if it, ok := findScanItem(report, path); ok {
		deleted = append(deleted, it)
	}
	var available *int64
	if capacity, err := fsSpace(report.Root); err == nil {
		available = &capacity.Available
	}
	return replaceScan(saved, withoutDeleted(report, deleted, map[string]struct{}{path: {}}, available))
}
