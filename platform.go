package main

/*
#cgo LDFLAGS: -framework Foundation
#include <errno.h>
#include <fcntl.h>
#include <removefile.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/attr.h>
#include <sys/mount.h>
#include <sys/stat.h>
#include <sys/vnode.h>
#include <unistd.h>

static int open_dir(int parent, const char *path) {
	int fd;
	do {
		fd = openat(parent, path, O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC);
	} while (fd < 0 && errno == EINTR);
	return fd;
}

static int open_marker(int parent, const char *name) {
	return openat(parent, name, O_RDONLY | O_NOFOLLOW | O_NONBLOCK | O_CLOEXEC);
}

static int bulk_attrs(int fd, void *buf, size_t size) {
	struct attrlist attrs = {
		.bitmapcount = ATTR_BIT_MAP_COUNT,
		.commonattr = ATTR_CMN_RETURNED_ATTRS | ATTR_CMN_ERROR | ATTR_CMN_NAME |
			ATTR_CMN_OBJTYPE | ATTR_CMN_MODTIME | ATTR_CMN_FLAGS | ATTR_CMN_FILEID,
		.dirattr = ATTR_DIR_MOUNTSTATUS | ATTR_DIR_ALLOCSIZE | ATTR_DIR_DATALENGTH,
		.fileattr = ATTR_FILE_LINKCOUNT | ATTR_FILE_TOTALSIZE | ATTR_FILE_ALLOCSIZE,
		.forkattr = ATTR_CMNEXT_PRIVATESIZE,
	};
	return getattrlistbulk(fd, &attrs, buf, size, FSOPT_ATTR_CMN_EXTENDED);
}

typedef struct {
	uint64_t ino;
	int64_t size, blocks, mtime;
	uint32_t mode, nlink;
} entry_stat;

static int stat_entry(int fd, const char *name, entry_stat *result) {
	struct stat st;
	int status;
	do {
		status = fstatat(fd, name, &st, AT_SYMLINK_NOFOLLOW);
	} while (status < 0 && errno == EINTR);
	if (status < 0) {
		return -1;
	}
	*result = (entry_stat){st.st_ino, st.st_size, st.st_blocks, st.st_mtimespec.tv_sec,
		st.st_mode, st.st_nlink};
	return 0;
}

static int verify_entry(int fd, const char *name, int32_t dev, uint64_t inode, uint32_t generation) {
	struct stat st;
	if (fstatat(fd, name, &st, AT_SYMLINK_NOFOLLOW) < 0) {
		return -1;
	}
	if (st.st_dev != dev || st.st_ino != inode || st.st_gen != generation) {
		errno = ESTALE;
		return -1;
	}
	return 0;
}

static int rename_entry(int from_fd, const char *from, int to_fd, const char *to) {
	return renameatx_np(from_fd, from, to_fd, to, RENAME_EXCL);
}

int remove_tree(int fd, const char *name, removefile_state_t state);
char *move_to_trash(const char *path, char **error_text);
int confirm_terminal(int fd);
*/
import "C"

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

type entry struct {
	name       string
	size       bytesUsed
	inode      uint64
	modified   int64
	links      uint32
	kind       uint32
	mount      bool
	firmlink   bool
	statNeeded bool
	errno      syscall.Errno
}

const (
	atCurrent = C.AT_FDCWD
	kindDir   = C.VDIR
	kindFile  = C.VREG
	kindLink  = C.VLNK
)

func openDir(parent int, path string) (*os.File, error) {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	fd, err := C.open_dir(C.int(parent), name)
	if fd < 0 {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}

func statEntry(fd int, name string) entry {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	var st C.entry_stat
	result, err := C.stat_entry(C.int(fd), cName, &st)
	e := entry{name: name}
	if result < 0 {
		e.errno = err.(syscall.Errno)
		return e
	}
	switch st.mode & C.S_IFMT {
	case C.S_IFDIR:
		e.kind = kindDir
	case C.S_IFREG:
		e.kind = kindFile
	case C.S_IFLNK:
		e.kind = kindLink
	}
	e.size = bytesUsed{Allocated: int64(st.blocks) * 512, Logical: int64(st.size)}
	e.inode, e.links, e.modified = uint64(st.ino), uint32(st.nlink), int64(st.mtime)
	return e
}

var native = binary.NativeEndian

// The returned attribute set describes fields actually packed. Timespec and
// 64-bit sizes occupy four-byte-aligned fields in the Darwin attrlist ABI.
func unpackEntry(record []byte) (entry, error) {
	if len(record) < 32 {
		return entry{}, errors.New("short attrlist record")
	}
	common := native.Uint32(record[4:])
	directory := native.Uint32(record[12:])
	file := native.Uint32(record[16:])
	extended := native.Uint32(record[20:])
	position := 24
	var result entry
	if common&C.ATTR_CMN_ERROR != 0 {
		result.errno = syscall.Errno(native.Uint32(record[position:]))
		position += 4
	}
	if common&C.ATTR_CMN_NAME == 0 || len(record)-position < 8 {
		return result, errors.New("missing attrlist name")
	}
	start := position + int(int32(native.Uint32(record[position:])))
	length := int(native.Uint32(record[position+4:]))
	if start < position+8 || length < 1 || start > len(record) || length > len(record)-start || record[start+length-1] != 0 {
		return result, errors.New("invalid attrlist name")
	}
	result.name = string(record[start : start+length-1])
	data := record[position+8 : start]
	u32 := func() uint32 {
		if len(data) < 4 {
			data = nil
			result.statNeeded = true
			return 0
		}
		n := native.Uint32(data)
		data = data[4:]
		return n
	}
	u64 := func() uint64 {
		if len(data) < 8 {
			data = nil
			result.statNeeded = true
			return 0
		}
		n := native.Uint64(data)
		data = data[8:]
		return n
	}
	if common&C.ATTR_CMN_OBJTYPE != 0 {
		result.kind = u32()
	}
	if common&C.ATTR_CMN_MODTIME != 0 {
		result.modified = int64(u64())
		u64() // nanoseconds
	}
	if common&C.ATTR_CMN_FLAGS != 0 {
		result.firmlink = u32()&C.SF_FIRMLINK != 0
	}
	if common&C.ATTR_CMN_FILEID != 0 {
		result.inode = u64()
	}
	if directory&C.ATTR_DIR_MOUNTSTATUS != 0 {
		result.mount = u32()&C.DIR_MNTSTATUS_MNTPOINT != 0
	}
	if directory&C.ATTR_DIR_ALLOCSIZE != 0 {
		result.size.Allocated = int64(u64())
	}
	if directory&C.ATTR_DIR_DATALENGTH != 0 {
		result.size.Logical = int64(u64())
	}
	if file&C.ATTR_FILE_LINKCOUNT != 0 {
		result.links = u32()
	}
	if file&C.ATTR_FILE_TOTALSIZE != 0 {
		result.size.Logical = int64(u64())
	}
	if file&C.ATTR_FILE_ALLOCSIZE != 0 {
		result.size.Allocated = int64(u64())
	}
	if extended&C.ATTR_CMNEXT_PRIVATESIZE != 0 {
		private := int64(u64())
		if result.kind == kindFile && private >= 0 && private <= result.size.Allocated {
			result.size.Private, result.size.PrivateCoverage = private, result.size.Allocated
		}
	}
	required := uint32(C.ATTR_CMN_OBJTYPE | C.ATTR_CMN_MODTIME | C.ATTR_CMN_FILEID)
	if common&required != required || result.kind == kindFile &&
		file&(C.ATTR_FILE_LINKCOUNT|C.ATTR_FILE_TOTALSIZE|C.ATTR_FILE_ALLOCSIZE) != C.ATTR_FILE_LINKCOUNT|C.ATTR_FILE_TOTALSIZE|C.ATTR_FILE_ALLOCSIZE {
		result.statNeeded = true
	}
	return result, nil
}

func readBulk(ctx context.Context, dir *os.File, buffer []byte, dst []entry) ([]entry, error) {
	fd := C.int(dir.Fd())
	return readBulkPages(ctx, buffer, dst, func() (int, error) {
		n, err := C.bulk_attrs(fd, unsafe.Pointer(&buffer[0]), C.size_t(len(buffer)))
		return int(n), err
	})
}

func readBulkPages(ctx context.Context, buffer []byte, dst []entry, fetch func() (int, error)) ([]entry, error) {
	for {
		if err := ctx.Err(); err != nil {
			return dst, err
		}
		n, err := fetch()
		if n < 0 && err == syscall.EINTR {
			continue
		}
		if n < 0 {
			return dst, err
		}
		if n == 0 {
			return dst, nil
		}
		records := buffer
		for range n {
			if len(records) < 4 {
				return dst, errors.New("truncated attrlist buffer")
			}
			size := int(native.Uint32(records))
			if size < 32 || size > len(records) {
				return dst, errors.New("invalid attrlist record length")
			}
			e, err := unpackEntry(records[:size])
			if err != nil {
				return dst, err
			}
			dst = append(dst, e)
			records = records[size:]
		}
	}
}

func readFallback(ctx context.Context, dir *os.File, dst []entry) ([]entry, error) {
	fd := int(dir.Fd())
	for {
		if err := ctx.Err(); err != nil {
			return dst, err
		}
		names, err := dir.Readdirnames(256)
		for _, name := range names {
			dst = append(dst, statEntry(fd, name))
		}
		if err == io.EOF {
			return dst, nil
		}
		if err != nil {
			return dst, err
		}
	}
}

func markerLine(dir *os.File, name string) []byte {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	fd, _ := C.open_marker(C.int(dir.Fd()), cName)
	if fd < 0 {
		return nil
	}
	marker := os.NewFile(uintptr(fd), name)
	defer marker.Close()
	if info, err := marker.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	var buf [4096]byte
	n, _ := marker.Read(buf[:])
	line, _, _ := bytes.Cut(buf[:n], []byte{'\n'})
	return line
}

func linkedCheckout(dir *os.File) bool {
	target, ok := bytes.CutPrefix(markerLine(dir, ".git"), []byte("gitdir: "))
	if !ok {
		return false
	}
	return bytes.Contains([]byte(filepath.ToSlash(filepath.Clean(string(target)))), []byte("/worktrees/"))
}

func taggedCache(dir *os.File) bool {
	return bytes.Equal(bytes.TrimSpace(markerLine(dir, "CACHEDIR.TAG")), []byte(
		"Signature: 8a477f597d28d172789f06886806bc55"))
}

func fsSpace(path string) (space, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return space{}, err
	}
	return space{
		Total:     int64(st.Blocks) * int64(st.Bsize),
		Available: int64(st.Bavail) * int64(st.Bsize),
	}, nil
}

func moveToTrash(path string) (string, error) {
	input := C.CString(path)
	defer C.free(unsafe.Pointer(input))
	var failure *C.char
	result := C.move_to_trash(input, &failure)
	if failure != nil {
		defer C.free(unsafe.Pointer(failure))
		return "", errors.New(C.GoString(failure))
	}
	if result == nil {
		return "", fmt.Errorf("Trash returned no destination")
	}
	defer C.free(unsafe.Pointer(result))
	return C.GoString(result), nil
}

func terminal(file *os.File) bool {
	return C.confirm_terminal(C.int(file.Fd())) != 0
}

func filesystemMount(path string) (string, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return "", err
	}
	buf := make([]byte, 0, len(st.Mntonname))
	for _, b := range st.Mntonname {
		if b == 0 {
			break
		}
		buf = append(buf, byte(b))
	}
	return string(buf), nil
}

func verifyEntry(dir *os.File, name string, identity *syscall.Stat_t) error {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	result, err := C.verify_entry(C.int(dir.Fd()), cName, C.int32_t(identity.Dev),
		C.uint64_t(identity.Ino), C.uint32_t(identity.Gen))
	if result < 0 {
		return err
	}
	return nil
}

func renameEntry(from *os.File, source string, to *os.File, destination string) error {
	cSource, cDestination := C.CString(source), C.CString(destination)
	defer C.free(unsafe.Pointer(cSource))
	defer C.free(unsafe.Pointer(cDestination))
	result, err := C.rename_entry(C.int(from.Fd()), cSource, C.int(to.Fd()), cDestination)
	if result < 0 {
		return err
	}
	return nil
}

func removeTree(ctx context.Context, dir *os.File, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	state, err := C.removefile_state_alloc()
	if state == nil {
		return err
	}
	defer C.removefile_state_free(state)
	canceled := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		C.removefile_cancel(state)
		close(canceled)
	})
	result, err := C.remove_tree(C.int(dir.Fd()), cName, state)
	if !stop() {
		<-canceled
	}
	if result < 0 {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return nil
}
