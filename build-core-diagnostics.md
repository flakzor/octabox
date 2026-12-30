# build-core diagnostics run 52757711826
date: 2026-12-30T13:22:42Z
## version output (amd64)
=== strace run ===
timeout: the monitored command dumped core
strace-run done
10311 fstat(3, {st_mode=S_IFREG|0644, st_size=64008, ...}) = 0
10311 mmap(NULL, 71816, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f02a3c4b000
10311 mmap(0x7f02a3c4e000, 36864, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x3000) = 0x7f02a3c4e000
10311 mmap(0x7f02a3c57000, 8192, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xc000) = 0x7f02a3c57000
10311 mmap(0x7f02a3c59000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe000) = 0x7f02a3c59000
10311 mmap(0x7f02a3c5b000, 6280, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7f02a3c5b000
10311 close(3)                          = 0
10311 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libm.so.6", O_RDONLY|O_CLOEXEC) = 3
10311 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\0\0\0\0\0\0\0\0"..., 832) = 832
10311 fstat(3, {st_mode=S_IFREG|0644, st_size=952616, ...}) = 0
10311 mmap(NULL, 950296, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f02a3b62000
10311 mmap(0x7f02a3b72000, 520192, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x10000) = 0x7f02a3b72000
10311 mmap(0x7f02a3bf1000, 360448, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x8f000) = 0x7f02a3bf1000
10311 mmap(0x7f02a3c49000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe7000) = 0x7f02a3c49000
10311 close(3)                          = 0
10311 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libc.so.6", O_RDONLY|O_CLOEXEC) = 3
10311 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\220\243\2\0\0\0\0\0"..., 832) = 832
10311 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10311 fstat(3, {st_mode=S_IFREG|0755, st_size=2129424, ...}) = 0
10311 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10311 mmap(NULL, 2174352, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f02a3800000
10311 mmap(0x7f02a3828000, 1609728, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x28000) = 0x7f02a3828000
10311 mmap(0x7f02a39b1000, 323584, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1b1000) = 0x7f02a39b1000
10311 mmap(0x7f02a3a00000, 24576, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1ff000) = 0x7f02a3a00000
10311 mmap(0x7f02a3a06000, 52624, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7f02a3a06000
10311 close(3)                          = 0
10311 mmap(NULL, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS, -1, 0) = 0x7f02a3b60000
10311 arch_prctl(ARCH_SET_FS, 0x7f02a3b60d40) = 0
10311 set_tid_address(0x7f02a3b61010)   = 10311
10311 set_robust_list(0x7f02a3b61020, 24) = 0
10311 rseq(0x7f02a3b61660, 0x20, 0, 0x53053053) = 0
10311 mprotect(0x7f02a3a00000, 16384, PROT_READ) = 0
10311 mprotect(0x7f02a3c49000, 4096, PROT_READ) = 0
10311 mprotect(0x7f02a3c59000, 4096, PROT_READ) = 0
10311 mprotect(0x6e05000, 299008, PROT_READ) = 0
10311 mprotect(0x7f02a3ca7000, 8192, PROT_READ) = 0
10311 prlimit64(0, RLIMIT_STACK, NULL, {rlim_cur=16384*1024, rlim_max=RLIM64_INFINITY}) = 0
10311 munmap(0x7f02a3c5d000, 38836)     = 0
10311 --- SIGSEGV {si_signo=SIGSEGV, si_code=SI_KERNEL, si_addr=NULL} ---
10311 +++ killed by SIGSEGV (core dumped) +++
=== diag single: with_naive_outbound ===
diag-naive build ec=0
timeout: the monitored command dumped core
diag-naive run ec=139
=== diag single: with_usbip ===
diag-usbip build ec=0
sing-box version 1.14.12-extended-2.8.0-mieru3.41-localstats-upstream-sniff
SBX-TUN-START-DOWN-EXCL-V1

Environment: go1.26.4 linux/amd64
Tags: badlinkname,tfogo_checklinkname0,with_usbip
Revision: 4bf78d8293caa188e5fd87ff6d18774ce7b53625
CGO: enabled
diag-usbip run ec=0
=== diag single: with_openvpn ===
diag-openvpn build ec=0
sing-box version 1.14.12-extended-2.8.0-mieru3.41-localstats-upstream-sniff
SBX-TUN-START-DOWN-EXCL-V1

Environment: go1.26.4 linux/amd64
Tags: badlinkname,tfogo_checklinkname0,with_openvpn
Revision: 4bf78d8293caa188e5fd87ff6d18774ce7b53625
CGO: enabled
diag-openvpn run ec=0
timeout: the monitored command dumped core
VERSION_EXIT=139
## buildinfo
third_party/sing-box-extended/sing-box-amd64: go1.26.4
	path	github.com/sagernet/sing-box/cmd/sing-box
	mod	github.com/sagernet/sing-box	(devel)	
	dep	filippo.io/edwards25519	v1.2.0	h1:crnVqOiS4jqYleHd9vaKZ+HKtHfllngJIiOpNpoJsjo=
	dep	github.com/AdguardTeam/golibs	v0.32.7	h1:3dmGlAVgmvquCCwHsvEl58KKcRAK3z1UnjMnwSIeDH4=
