#include <removefile.h>

int remove_tree(int fd, const char *name, removefile_state_t state) {
	removefile_flags_t flags = REMOVEFILE_RECURSIVE;
	if (@available(macOS 27.0, *)) {
		// The recursive-slim flag occupies bit 11 in the macOS 27 ABI.
		flags = (removefile_flags_t)(1U << 11);
	}
	return removefileat(fd, name, state, flags);
}
