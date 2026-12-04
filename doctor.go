package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

type diskInfo struct {
	Filesystem             string `json:"FilesystemName"`
	VolumeUUID             string
	DeviceIdentifier       string
	APFSContainerReference string
	APFSSnapshot           bool
}

type apfsVolume struct {
	DeviceIdentifier string
	Name             string
	Roles            []string
	CapacityInUse    int64
	Snapshots        []apfsSnapshot
	SnapshotError    string `json:",omitempty"`
}

type apfsContainer struct {
	ContainerReference string
	CapacityCeiling    int64
	CapacityFree       int64
	Volumes            []apfsVolume
}

type apfsSnapshot struct {
	SnapshotName            string
	SnapshotXID             uint64
	Purgeable               bool
	LimitingContainerShrink bool
}

type unlinkedFile struct {
	Path         string `json:"path"`
	PID          int    `json:"pid"`
	LogicalBytes int64  `json:"logical_bytes"`
}

type unlinkedReport struct {
	Count        int            `json:"count"`
	LogicalBytes int64          `json:"logical_bytes"`
	Largest      []unlinkedFile `json:"largest"`
	Error        string         `json:"error,omitempty"`
}

type doctorReport struct {
	Root       string         `json:"root"`
	Space      space          `json:"space"`
	Filesystem string         `json:"filesystem"`
	Container  *apfsContainer `json:"apfs_container,omitempty"`
	Unlinked   unlinkedReport `json:"open_unlinked"`
	Errors     []string       `json:"errors,omitempty"`
}

func plist(ctx context.Context, result any, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "/usr/sbin/diskutil", args...).CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("diskutil %s: %s (%w)", strings.Join(args, " "), strings.TrimSpace(string(data)), err)
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", "-")
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("decode diskutil plist: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return json.Unmarshal(out, result)
}

func inspectDisk(ctx context.Context, root string) (diskInfo, error) {
	var info diskInfo
	mount, err := filesystemMount(root)
	if err != nil {
		return info, err
	}
	err = plist(ctx, &info, "info", "-plist", mount)
	return info, err
}

func doctor(ctx context.Context, root string) (*doctorReport, error) {
	root, err := canonicalDir(root)
	if err != nil {
		return nil, err
	}
	capacity, err := fsSpace(root)
	if err != nil {
		return nil, err
	}
	report := &doctorReport{Root: root, Space: capacity}
	info, err := inspectDisk(ctx, root)
	if err != nil {
		report.Errors = append(report.Errors, err.Error())
	} else {
		report.Filesystem = info.Filesystem
		if info.APFSContainerReference != "" {
			report.Container, err = inspectContainer(ctx, info.APFSContainerReference)
			if err != nil {
				report.Errors = append(report.Errors, err.Error())
			}
		}
	}
	lsofCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var diagnostics bytes.Buffer
	cmd := exec.CommandContext(lsofCtx, "/usr/sbin/lsof", "-nP", "-F0pftDiksn", "+L1")
	cmd.Stderr = &diagnostics
	out, err := cmd.Output()
	report.Unlinked = parseUnlinked(out)
	if lsofCtx.Err() != nil {
		report.Unlinked.Error = lsofCtx.Err().Error()
	} else if err != nil && (len(out) > 0 || diagnostics.Len() > 0 || !isNoLsofMatches(err)) {
		report.Unlinked.Error = fmt.Sprintf("%v %s", err, strings.TrimSpace(diagnostics.String()))
	}
	return report, nil
}

func isNoLsofMatches(err error) bool {
	exit, ok := err.(*exec.ExitError)
	return ok && exit.ExitCode() == 1
}

func inspectContainer(ctx context.Context, name string) (*apfsContainer, error) {
	var output struct{ Containers []apfsContainer }
	if err := plist(ctx, &output, "apfs", "list", "-plist", name); err != nil {
		return nil, err
	}
	boot, _ := inspectDisk(ctx, "/")
	for i := range output.Containers {
		container := &output.Containers[i]
		if container.ContainerReference != name {
			continue
		}
		for v := range container.Volumes {
			volume := &container.Volumes[v]
			var snapshots struct{ Snapshots []apfsSnapshot }
			snapshotTarget := volume.DeviceIdentifier
			if boot.APFSContainerReference == name && boot.APFSSnapshot && slices.Contains(volume.Roles, "System") {
				if suffix, ok := strings.CutPrefix(boot.DeviceIdentifier, volume.DeviceIdentifier+"s"); ok {
					if _, err := strconv.Atoi(suffix); err == nil {
						snapshotTarget = "/"
					}
				}
			}
			if err := plist(ctx, &snapshots, "apfs", "listSnapshots", "-plist", snapshotTarget); err != nil {
				volume.SnapshotError = err.Error()
			}
			volume.Snapshots = snapshots.Snapshots
		}
		return container, nil
	}
	return nil, fmt.Errorf("APFS container %q missing from diskutil output", name)
}

func parseUnlinked(data []byte) unlinkedReport {
	type identity struct{ device, inode uint64 }
	files := make(map[identity]unlinkedFile)
	var file unlinkedFile
	var pid int
	var device, inode uint64
	var kind, links string
	flush := func() {
		if kind == "REG" && links == "0" && inode != 0 && device != 0 {
			key := identity{device, inode}
			prev, ok := files[key]
			if !ok || prev.LogicalBytes < file.LogicalBytes {
				files[key] = file
			}
		}
		device, inode, kind, links = 0, 0, "", ""
		file = unlinkedFile{PID: pid}
	}
	for len(data) > 0 {
		var field []byte
		field, data, _ = bytes.Cut(data, []byte{0})
		field = bytes.TrimLeft(field, "\n")
		if len(field) == 0 {
			continue
		}
		value := string(field[1:])
		switch field[0] {
		case 'p':
			flush()
			pid, _ = strconv.Atoi(value)
		case 'f':
			flush()
		case 'D':
			device, _ = strconv.ParseUint(value, 0, 64)
		case 'i':
			inode, _ = strconv.ParseUint(value, 10, 64)
		case 'k':
			links = value
		case 's':
			file.LogicalBytes, _ = strconv.ParseInt(value, 10, 64)
		case 't':
			kind = value
		case 'n':
			file.Path = value
		}
	}
	flush()
	result := unlinkedReport{Count: len(files)}
	for _, f := range files {
		result.LogicalBytes += f.LogicalBytes
		result.Largest = append(result.Largest, f)
	}
	slices.SortFunc(result.Largest, func(a, b unlinkedFile) int {
		if a.LogicalBytes == b.LogicalBytes {
			return strings.Compare(a.Path, b.Path)
		}
		if a.LogicalBytes > b.LogicalBytes {
			return -1
		}
		return 1
	})
	result.Largest = result.Largest[:min(len(result.Largest), 10)]
	return result
}
