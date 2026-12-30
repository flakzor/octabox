# build-core diagnostics run 52756074192
date: 2026-12-30T13:15:14Z
## version output (amd64)
=== strace run ===
timeout: the monitored command dumped core
strace-run done
10151 fstat(3, {st_mode=S_IFREG|0644, st_size=64008, ...}) = 0
10151 mmap(NULL, 71816, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f2bd564d000
10151 mmap(0x7f2bd5650000, 36864, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x3000) = 0x7f2bd5650000
10151 mmap(0x7f2bd5659000, 8192, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xc000) = 0x7f2bd5659000
10151 mmap(0x7f2bd565b000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe000) = 0x7f2bd565b000
10151 mmap(0x7f2bd565d000, 6280, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7f2bd565d000
10151 close(3)                          = 0
10151 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libm.so.6", O_RDONLY|O_CLOEXEC) = 3
10151 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\0\0\0\0\0\0\0\0"..., 832) = 832
10151 fstat(3, {st_mode=S_IFREG|0644, st_size=952616, ...}) = 0
10151 mmap(NULL, 950296, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f2bd5564000
10151 mmap(0x7f2bd5574000, 520192, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x10000) = 0x7f2bd5574000
10151 mmap(0x7f2bd55f3000, 360448, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x8f000) = 0x7f2bd55f3000
10151 mmap(0x7f2bd564b000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe7000) = 0x7f2bd564b000
10151 close(3)                          = 0
10151 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libc.so.6", O_RDONLY|O_CLOEXEC) = 3
10151 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\220\243\2\0\0\0\0\0"..., 832) = 832
10151 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10151 fstat(3, {st_mode=S_IFREG|0755, st_size=2129424, ...}) = 0
10151 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10151 mmap(NULL, 2174352, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f2bd5200000
10151 mmap(0x7f2bd5228000, 1609728, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x28000) = 0x7f2bd5228000
10151 mmap(0x7f2bd53b1000, 323584, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1b1000) = 0x7f2bd53b1000
10151 mmap(0x7f2bd5400000, 24576, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1ff000) = 0x7f2bd5400000
10151 mmap(0x7f2bd5406000, 52624, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7f2bd5406000
10151 close(3)                          = 0
10151 mmap(NULL, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS, -1, 0) = 0x7f2bd5562000
10151 arch_prctl(ARCH_SET_FS, 0x7f2bd5562d40) = 0
10151 set_tid_address(0x7f2bd5563010)   = 10151
10151 set_robust_list(0x7f2bd5563020, 24) = 0
10151 rseq(0x7f2bd5563660, 0x20, 0, 0x53053053) = 0
10151 mprotect(0x7f2bd5400000, 16384, PROT_READ) = 0
10151 mprotect(0x7f2bd564b000, 4096, PROT_READ) = 0
10151 mprotect(0x7f2bd565b000, 4096, PROT_READ) = 0
10151 mprotect(0x6e05000, 299008, PROT_READ) = 0
10151 mprotect(0x7f2bd56a9000, 8192, PROT_READ) = 0
10151 prlimit64(0, RLIMIT_STACK, NULL, {rlim_cur=16384*1024, rlim_max=RLIM64_INFINITY}) = 0
10151 munmap(0x7f2bd565f000, 38396)     = 0
10151 --- SIGSEGV {si_signo=SIGSEGV, si_code=SI_KERNEL, si_addr=NULL} ---
10151 +++ killed by SIGSEGV (core dumped) +++
=== diag H2a1: sudoku,cloudflared ===
diagH2a1 build ec=0
sing-box version 1.14.12-extended-2.8.0-mieru3.41-localstats-upstream-sniff
SBX-TUN-START-DOWN-EXCL-V1

Environment: go1.26.4 linux/amd64
Tags: badlinkname,tfogo_checklinkname0,with_sudoku,with_cloudflared
Revision: b7c8187f0cb66555659bb5b468efdcc20165c96e
CGO: enabled
diagH2a1 run ec=0
=== diag H2a2: naive,usbip,openvpn ===
diagH2a2 build ec=0
timeout: the monitored command dumped core
diagH2a2 run ec=139
timeout: the monitored command dumped core
VERSION_EXIT=139
## buildinfo
third_party/sing-box-extended/sing-box-amd64: go1.26.4
	path	github.com/sagernet/sing-box/cmd/sing-box
	mod	github.com/sagernet/sing-box	(devel)	
	dep	filippo.io/edwards25519	v1.2.0	h1:crnVqOiS4jqYleHd9vaKZ+HKtHfllngJIiOpNpoJsjo=
	dep	github.com/AdguardTeam/golibs	v0.32.7	h1:3dmGlAVgmvquCCwHsvEl58KKcRAK3z1UnjMnwSIeDH4=
