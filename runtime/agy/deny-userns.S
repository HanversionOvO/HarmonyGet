// ARM64, stack-based three-argument syscall interface.
// Reject CLONE_NEWUSER before issuing a kernel request. Preserve ordinary
// syscalls and return EPERM via the existing negative errno convention.
.text
ldp x8, x0, [sp,#8]
ldp x1, x2, [sp,#24]
cmp x8, #220
b.ne 1f
tbnz x0,#28,3f
1:
mov x3,xzr
mov x4,xzr
mov x5,xzr
svc #0
cmn x0,#4095
b.lo 2f
4:
mov x4,#-1
neg x0,x0
stp x4,x0,[sp,#40]
ret
2:
stp x0,xzr,[sp,#40]
ret
3:
mov x0,#-1
b 4b
nop
