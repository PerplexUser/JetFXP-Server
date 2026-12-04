/* Build-host-only adapter for NSIS/glibc tmpfile().
 * Keep compiler scratch files inside the explicitly writable TMPDIR.
 * Not linked into or shipped with the Windows application/installer.
 * MIT, Copyright (c) 2026 Michael Lappenbusch.
 */
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>
#include <errno.h>
#include <string.h>

static FILE *scoped_tempfile(void) {
    const char *directory = getenv("TMPDIR");
    if (!directory || !*directory) { errno = EINVAL; return NULL; }
    char *name = NULL;
    if (asprintf(&name, "%s/jetfxp-nsis-XXXXXX", directory) < 0) return NULL;
    int fd = mkstemp(name); /* owner-only 0600 */
    if (fd < 0) { free(name); return NULL; }
    if (unlink(name) != 0) { close(fd); free(name); return NULL; }
    free(name);
    FILE *file = fdopen(fd, "w+b");
    if (!file) close(fd);
    return file;
}
FILE *tmpfile(void) { return scoped_tempfile(); }
FILE *tmpfile64(void) { return scoped_tempfile(); }
