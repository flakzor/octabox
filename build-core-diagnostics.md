# build-core diagnostics run 52744105218
date: 2026-12-30T11:57:45Z
## version output (amd64)
=== strace run ===
timeout: the monitored command dumped core
strace-run done
10334 fstat(3, {st_mode=S_IFREG|0644, st_size=64008, ...}) = 0
10334 mmap(NULL, 71816, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7fb039922000
10334 mmap(0x7fb039925000, 36864, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x3000) = 0x7fb039925000
10334 mmap(0x7fb03992e000, 8192, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xc000) = 0x7fb03992e000
10334 mmap(0x7fb039930000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe000) = 0x7fb039930000
10334 mmap(0x7fb039932000, 6280, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7fb039932000
10334 close(3)                          = 0
10334 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libm.so.6", O_RDONLY|O_CLOEXEC) = 3
10334 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\0\0\0\0\0\0\0\0"..., 832) = 832
10334 fstat(3, {st_mode=S_IFREG|0644, st_size=952616, ...}) = 0
10334 mmap(NULL, 950296, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7fb039839000
10334 mmap(0x7fb039849000, 520192, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x10000) = 0x7fb039849000
10334 mmap(0x7fb0398c8000, 360448, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x8f000) = 0x7fb0398c8000
10334 mmap(0x7fb039920000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe7000) = 0x7fb039920000
10334 close(3)                          = 0
10334 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libc.so.6", O_RDONLY|O_CLOEXEC) = 3
10334 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\220\243\2\0\0\0\0\0"..., 832) = 832
10334 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10334 fstat(3, {st_mode=S_IFREG|0755, st_size=2129424, ...}) = 0
10334 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10334 mmap(NULL, 2174352, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7fb039600000
10334 mmap(0x7fb039628000, 1609728, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x28000) = 0x7fb039628000
10334 mmap(0x7fb0397b1000, 323584, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1b1000) = 0x7fb0397b1000
10334 mmap(0x7fb039800000, 24576, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1ff000) = 0x7fb039800000
10334 mmap(0x7fb039806000, 52624, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7fb039806000
10334 close(3)                          = 0
10334 mmap(NULL, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS, -1, 0) = 0x7fb039837000
10334 arch_prctl(ARCH_SET_FS, 0x7fb039837d40) = 0
10334 set_tid_address(0x7fb039838010)   = 10334
10334 set_robust_list(0x7fb039838020, 24) = 0
10334 rseq(0x7fb039838660, 0x20, 0, 0x53053053) = 0
10334 mprotect(0x7fb039800000, 16384, PROT_READ) = 0
10334 mprotect(0x7fb039920000, 4096, PROT_READ) = 0
10334 mprotect(0x7fb039930000, 4096, PROT_READ) = 0
10334 mprotect(0x6e05000, 299008, PROT_READ) = 0
10334 mprotect(0x7fb03997e000, 8192, PROT_READ) = 0
10334 prlimit64(0, RLIMIT_STACK, NULL, {rlim_cur=16384*1024, rlim_max=RLIM64_INFINITY}) = 0
10334 munmap(0x7fb039934000, 38836)     = 0
10334 --- SIGSEGV {si_signo=SIGSEGV, si_code=SI_KERNEL, si_addr=NULL} ---
10334 +++ killed by SIGSEGV (core dumped) +++
=== diagnostic build without badlinkname/tfogo tags ===
diag build ec=0
timeout: the monitored command dumped core
diag run ec=139
timeout: the monitored command dumped core
VERSION_EXIT=139
## buildinfo
third_party/sing-box-extended/sing-box-amd64: go1.26.4
	path	github.com/sagernet/sing-box/cmd/sing-box
	mod	github.com/sagernet/sing-box	(devel)	
	dep	filippo.io/edwards25519	v1.2.0	h1:crnVqOiS4jqYleHd9vaKZ+HKtHfllngJIiOpNpoJsjo=
	dep	github.com/AdguardTeam/golibs	v0.32.7	h1:3dmGlAVgmvquCCwHsvEl58KKcRAK3z1UnjMnwSIeDH4=
