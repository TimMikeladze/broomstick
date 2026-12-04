#import <Foundation/Foundation.h>
#include <removefile.h>
#include <string.h>
#include <unistd.h>

char *move_to_trash(const char *path, char **error_text) {
	@autoreleasepool {
		NSURL *source = [NSURL fileURLWithFileSystemRepresentation:path
			isDirectory:NO relativeToURL:nil];
		NSURL *destination = nil;
		NSError *error = nil;
		if (![[NSFileManager defaultManager] trashItemAtURL:source
			resultingItemURL:&destination error:&error]) {
			const char *message = error.localizedDescription.UTF8String;
			*error_text = strdup(message ? message : "macOS refused the Trash operation");
			return NULL;
		}
		const char *result = destination.fileSystemRepresentation;
		return strdup(result ? result : "Finder Trash");
	}
}

int confirm_terminal(int fd) {
	return isatty(fd);
}

int remove_tree(int fd, const char *name, removefile_state_t state) {
	removefile_flags_t flags = REMOVEFILE_RECURSIVE;
	if (@available(macOS 27.0, *)) {
		// The recursive-slim flag occupies bit 11 in the macOS 27 ABI.
		flags = (removefile_flags_t)(1U << 11);
	}
	return removefileat(fd, name, state, flags);
}
