package main

import (
	"path/filepath"
	"strings"
)

type rule struct {
	category string
	action   string
}

func makeRules(home string) map[string]rule {
	rules := map[string]rule{
		home:                               {"Home files", ""},
		"/System":                          {"macOS data", ""},
		"/Library":                         {"Shared Library", ""},
		"/Applications":                    {"Applications", ""},
		"/private":                         {"System files", ""},
		"/private/var/folders":             {"Temporary and per-user system caches", ""},
		"/private/var/tmp":                 {"Temporary and per-user system caches", ""},
		"/private/tmp":                     {"Temporary and per-user system caches", ""},
		"/private/var/db/diagnostics":      {"System logs", ""},
		"/private/var/log":                 {"System logs", ""},
		"/private/var/vm":                  {"Virtual memory", ""},
		"/opt":                             {"System tools", ""},
		"/usr":                             {"System tools", ""},
		"/opt/homebrew":                    {"Homebrew installations", ""},
		"/Library/Caches":                  {"Shared caches", ""},
		"/Library/Developer":               {"Apple developer data", ""},
		"/Library/Developer/CoreSimulator": {"Simulator runtimes", "simulator-runtimes"},
		"/Library/Developer/CoreSimulator/Images": {"Simulator runtimes", "simulator-runtimes"},
		"/Library/Updates":                        {"macOS updates", ""},
	}
	add := func(r rule, paths ...string) {
		for _, tail := range paths {
			rules[childPath(home, tail)] = r
		}
	}
	add(rule{"Projects", ""}, "workspace", "code", "Developer", "Projects", "src", "orca")
	add(rule{"Personal files", ""}, "Downloads", "Desktop", "Documents", "Pictures", "Movies", "Music")
	add(rule{"Trash", "trash"}, ".Trash")
	add(rule{"Applications", ""}, "Applications")
	add(rule{"App support and containers", ""}, "Library", "Library/Application Support", "Library/Containers", "Library/Group Containers")
	add(rule{"App caches", "app-cache"}, "Library/Caches")
	add(rule{"Developer caches", "tool-cache"}, ".cache", ".bun/install/cache", ".npm/_cacache", ".gradle/caches",
		".cargo/registry/cache", ".cargo/registry/src", ".cargo/registry/index", ".cargo/git", ".pub-cache",
		".nuget/packages", ".m2/repository", "Library/Caches/Homebrew", "Library/Caches/go-build",
		"Library/Caches/uv", "Library/Caches/pip", "Library/Caches/CocoaPods", "Library/Caches/ms-playwright",
		"Library/pnpm/store", "go/pkg/mod")
	add(rule{"Developer installations", ""}, ".bun", ".cargo", ".rustup", ".nvm", ".volta", ".local/share/mise",
		"Library/Android", ".android", "Library/pnpm", ".gradle", "go")
	add(rule{"Xcode build data", "xcode-build"}, "Library/Developer/Xcode/DerivedData")
	add(rule{"Xcode archives and device support", "xcode-archives"}, "Library/Developer/Xcode/Archives",
		"Library/Developer/Xcode/iOS DeviceSupport", "Library/Developer/Xcode/watchOS DeviceSupport")
	add(rule{"Apple developer data", ""}, "Library/Developer")
	add(rule{"Simulator devices", "simulator-devices"}, "Library/Developer/CoreSimulator/Devices")
	add(rule{"Virtual machines and containers", "vm-storage"}, "Library/Containers/com.docker.docker",
		".orbstack", ".colima", ".lima", ".utm", ".tart", ".tart/vms", ".tart/cache", ".tart/cache/OCIs", "Library/Application Support/OrbStack")
	add(rule{"Git worktrees", "worktree"}, ".codex/worktrees", ".local/share/opencode/worktree")
	add(rule{"Agent data", ""}, ".codex", ".claude", ".orca", ".local/share/opencode")
	add(rule{"iOS backups", "ios-backup"}, "Library/Application Support/MobileSync/Backup")
	add(rule{"Cloud sync", ""}, "Library/CloudStorage", "Library/Mobile Documents")
	add(rule{"App logs", "logs"}, "Library/Logs")
	add(rule{"Messages and attachments", ""}, "Library/Messages")
	add(rule{"Virtual machines and containers", "vm-storage"}, "Library/Group Containers/HUAQ24HBR6.dev.orbstack")
	add(rule{"Browser data", ""}, "Library/Application Support/Google/Chrome", "Library/Application Support/Firefox",
		"Library/Safari", "Library/Application Support/Arc", "Library/Application Support/Chromium",
		"Library/Application Support/Microsoft Edge", "Library/Application Support/BraveSoftware")
	return rules
}

func baseCategory(path, home string) string {
	if _, inside := relativeWithin(home, path); inside || path == home {
		return "Home files"
	}
	return "Other"
}

func selectRule(rules map[string]rule, path, name, parentCategory string) rule {
	if matched, ok := rules[path]; ok {
		return matched
	}
	if r, ok := rules[filepath.Dir(path)]; ok {
		// Report individual children of stores so the plan can show an older
		// child of a recently modified parent.
		switch r.action {
		case "app-cache", "tool-cache", "xcode-build", "worktree", "simulator-devices", "ios-backup", "trash", "logs":
			return r
		}
	}
	if name == ".git" && (parentCategory == "Projects" || parentCategory == "Home files" || parentCategory == "Git worktrees") {
		return rule{"Git metadata", ""}
	}
	if parentCategory == "Projects" || parentCategory == "Home files" || parentCategory == "Git worktrees" {
		switch name {
		case "node_modules", ".next", ".turbo", ".vite", ".parcel-cache", ".svelte-kit", ".astro",
			".venv", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".dart_tool", ".gradle", ".cxx", "cdk.out":
			return rule{"Project builds and dependencies", "build"}
		}
	}
	if parentCategory == "Other" {
		for ancestor := filepath.Dir(path); ancestor != "/"; ancestor = filepath.Dir(ancestor) {
			if r, ok := rules[ancestor]; ok {
				return rule{r.category, ""}
			}
		}
	}
	if filepath.Dir(path) == "/private/tmp" || filepath.Dir(path) == "/private/var/tmp" {
		return rule{parentCategory, "system-temp"}
	}
	if parentCategory == "Temporary and per-user system caches" && strings.HasPrefix(path, "/private/var/folders/") &&
		strings.Count(path, "/") == 6 && (name == "C" || name == "T" || name == "0" || name == "X") {
		return rule{parentCategory, "system-temp"}
	}
	if parentCategory == "Temporary and per-user system caches" && strings.HasPrefix(path, "/private/var/folders/") &&
		strings.Count(path, "/") == 7 {
		return rule{parentCategory, "system-temp"}
	}
	return rule{parentCategory, ""}
}

func rootCategory(rules map[string]rule, path, home string) string {
	category := baseCategory(path, home)
	for ancestor := path; ancestor != "/"; ancestor = filepath.Dir(ancestor) {
		if r, ok := rules[ancestor]; ok {
			return r.category
		}
	}
	return category
}

func relativeWithin(root, path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, strings.TrimSuffix(root, "/")+"/")
	return rest, ok && rest != ""
}

func fileRule(name, category string) string {
	if category == "Cloud sync" {
		return category
	}
	switch {
	case strings.HasPrefix(name, "swapfile"), name == "sleepimage":
		if category == "Virtual memory" || category == "System files" {
			return "Virtual memory"
		}
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".qcow2", ".vmdk", ".vhdx":
		return "Virtual machines and containers"
	case ".xip", ".dmg", ".ipsw", ".iso", ".pkg":
		switch category {
		case "Personal files", "Home files", "Projects", "Temporary and per-user system caches":
			return "Installers and disk images"
		}
	case ".log", ".ips", ".crash", ".trace":
		switch category {
		case "Personal files", "Home files", "App logs", "System files", "Temporary and per-user system caches", "Agent data":
			return "Logs and diagnostics"
		}
	}
	return category
}

func fileAction(name, category string) string {
	switch category {
	case "Installers and disk images":
		return "installer"
	case "Logs and diagnostics":
		return "logs"
	case "Virtual machines and containers":
		return "vm-storage"
	case "Trash":
		return "trash"
	}
	if strings.HasSuffix(name, ".simruntime") {
		return "simulator-runtimes"
	}
	return ""
}

var actionAdvice = map[string]string{
	"app-cache":          "Quit the app and use its cache controls.",
	"tool-cache":         "Use the owning tool's cache or prune command.",
	"build":              "Verify the project can regenerate this directory.",
	"cargo-build":        "Check active Cargo builds. Preview an explicit cargo clean --target-dir for this directory.",
	"worktree":           "Check git status and git worktree list, then remove through Git or the worktree manager.",
	"xcode-build":        "Review the project in Xcode's Derived Data directory.",
	"xcode-archives":     "Review archives and device support in Xcode.",
	"simulator-devices":  "Review devices with xcrun simctl list devices and remove selected devices through Xcode or simctl.",
	"simulator-runtimes": "Review installed runtimes in Xcode settings with Components.",
	"vm-storage":         "Check the owner app's disk usage. Compact or prune from the app.",
	"system-temp":        "Identify the owner and check open files before using the app's cleanup command.",
	"ios-backup":         "Review backup dates in Finder's Manage Backups.",
	"installer":          "Verify the installer is available if needed again.",
	"logs":               "Review the log owner and retention settings.",
	"trash":              "Review Trash in Finder before emptying it.",
}
