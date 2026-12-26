"""Apply the HarmonyOS PC ABI changes to a fresh GNU libc 2.44 tree."""
from pathlib import Path
import sys

root = Path(sys.argv[1])
linux = 'sysdeps/unix/sysv/linux/'


def replace(file, old, new):
    path = root / file
    text = path.read_text()
    if text.count(old) != 1:
        raise RuntimeError(f"Unexpected GNU libc sources in {file}")
    path.write_text(text.replace(old, new))


# Reserve the entire address range with no access. File-backed executable
# mappings must end at the boundary of their signed executable segment.
file = 'elf/dl-map-segments.h'
s = (root / file).read_text()
a = s.index('  if (__glibc_likely (c->mapalign')
b = s.index('  ElfW(Addr) map_start =', a)
replace(file, s[a:b], '''  size_t alignment = MAX (c->mapalign, GLRO(dl_pagesize));
  if (maplength > SIZE_MAX - alignment)
    return (ElfW(Addr)) MAP_FAILED;
  ElfW(Addr) maplen = maplength + alignment;
''')
replace(file, 'ALIGN_UP (map_start, c->mapalign)', 'ALIGN_UP (map_start, alignment)')
replace(file, 'maplength, c->prot,', 'c->mapend - c->mapstart, c->prot,')

# Use the existing libc fallback paths on the HongMeng kernel.
for name, marker in [('clone-internal.c', '  int saved_errno = errno;'),
                     ('spawni.c', '  args.use_clone3 = true;')]:
    replace(linux + name, '#ifdef HAVE_CLONE3_WRAPPER\n' + marker,
            '#if 0 /* HarmonyOS uses clone.  */\n' + marker)

file = 'sysdeps/nptl/dl-tunables.list'
s = (root / file).read_text()
block = s[s.index('    rseq {'):s.index('    stack_hugetlb {')]
replace(file, block, block.replace('default: 1', 'default: 0'))
replace('io/closefrom.c', 'int r = __close_range (l, ~0U, 0);', 'int r = -1;')
replace(linux + 'epoll_pwait2.c', '#include <sys/epoll.h>', '#include <sys/epoll.h>\n#include <errno.h>')
replace(linux + 'epoll_pwait2.c',
        'return SYSCALL_CANCEL (epoll_pwait2, fd, ev, maxev, tmo, s, __NSIG_BYTES);',
        '__set_errno (ENOSYS);\n  return -1;')
# Applications also ask syscall() directly about optional Linux interfaces.
replace(linux + 'aarch64/syscall.S', 'ENTRY (syscall)', '''ENTRY (syscall)
    cmp w0, #__NR_clone3
    b.eq 2f
    cmp w0, #__NR_close_range
    b.eq 2f
    cmp w0, #__NR_rseq
    b.eq 2f
    cmp w0, #__NR_epoll_pwait2
    b.ne 3f
2:  mov x0, #-38
    b 1f
3:''')

# The PC terminal exposes classic TCGETS/TCSETS, but rejects TCGETS2
# with EACCES even on a working tty. The ARM64 kernel's legacy struct
# is the prefix of termios2 without the two explicit speed fields.
for source in ('isatty.c', 'isatty_nostatus.c', 'tcgetattr.c'):
    replace(linux + source, 'ioctl, fd, TCGETS2, &k_termios',
            'ioctl, fd, TCGETS, &k_termios')
replace(linux + 'tcgetattr.c', 'struct termios2 k_termios;',
        'struct termios2 k_termios = { 0 };')
# Retain the extended interface for speeds the legacy ABI cannot encode.
replace(linux + 'tcsetattr.c', 'if (__ASSUME_TERMIOS2 ||',
        'if (')
