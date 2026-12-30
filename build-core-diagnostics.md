# build-core diagnostics run 52754570589
date: 2026-12-30T13:05:35Z
## version output (amd64)
=== strace run ===
timeout: the monitored command dumped core
strace-run done
10111 fstat(3, {st_mode=S_IFREG|0644, st_size=64008, ...}) = 0
10111 mmap(NULL, 71816, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f408520d000
10111 mmap(0x7f4085210000, 36864, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x3000) = 0x7f4085210000
10111 mmap(0x7f4085219000, 8192, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xc000) = 0x7f4085219000
10111 mmap(0x7f408521b000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe000) = 0x7f408521b000
10111 mmap(0x7f408521d000, 6280, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7f408521d000
10111 close(3)                          = 0
10111 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libm.so.6", O_RDONLY|O_CLOEXEC) = 3
10111 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\0\0\0\0\0\0\0\0"..., 832) = 832
10111 fstat(3, {st_mode=S_IFREG|0644, st_size=952616, ...}) = 0
10111 mmap(NULL, 950296, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f4085124000
10111 mmap(0x7f4085134000, 520192, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x10000) = 0x7f4085134000
10111 mmap(0x7f40851b3000, 360448, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x8f000) = 0x7f40851b3000
10111 mmap(0x7f408520b000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe7000) = 0x7f408520b000
10111 close(3)                          = 0
10111 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libc.so.6", O_RDONLY|O_CLOEXEC) = 3
10111 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\220\243\2\0\0\0\0\0"..., 832) = 832
10111 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10111 fstat(3, {st_mode=S_IFREG|0755, st_size=2129424, ...}) = 0
10111 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10111 mmap(NULL, 2174352, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f4084e00000
10111 mmap(0x7f4084e28000, 1609728, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x28000) = 0x7f4084e28000
10111 mmap(0x7f4084fb1000, 323584, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1b1000) = 0x7f4084fb1000
10111 mmap(0x7f4085000000, 24576, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1ff000) = 0x7f4085000000
10111 mmap(0x7f4085006000, 52624, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7f4085006000
10111 close(3)                          = 0
10111 mmap(NULL, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS, -1, 0) = 0x7f4085122000
10111 arch_prctl(ARCH_SET_FS, 0x7f4085122d40) = 0
10111 set_tid_address(0x7f4085123010)   = 10111
10111 set_robust_list(0x7f4085123020, 24) = 0
10111 rseq(0x7f4085123660, 0x20, 0, 0x53053053) = 0
10111 mprotect(0x7f4085000000, 16384, PROT_READ) = 0
10111 mprotect(0x7f408520b000, 4096, PROT_READ) = 0
10111 mprotect(0x7f408521b000, 4096, PROT_READ) = 0
10111 mprotect(0x6e05000, 299008, PROT_READ) = 0
10111 mprotect(0x7f4085269000, 8192, PROT_READ) = 0
10111 prlimit64(0, RLIMIT_STACK, NULL, {rlim_cur=16384*1024, rlim_max=RLIM64_INFINITY}) = 0
10111 munmap(0x7f408521f000, 38396)     = 0
10111 --- SIGSEGV {si_signo=SIGSEGV, si_code=SI_KERNEL, si_addr=NULL} ---
10111 +++ killed by SIGSEGV (core dumped) +++
=== diag H2a: sudoku,cloudflared,naive,usbip,openvpn ===
diagH2a build ec=0
timeout: the monitored command dumped core
diagH2a run ec=139
=== diag H2b: openconnect,manager,admin_panel,profiler,v2ray_api ===
diagH2b build ec=0
sing-box version 1.14.12-extended-2.8.0-mieru3.41-localstats-upstream-sniff
SBX-TUN-START-DOWN-EXCL-V1

Environment: go1.26.4 linux/amd64
Tags: badlinkname,tfogo_checklinkname0,with_openconnect,with_manager,with_admin_panel,with_profiler,with_v2ray_api
Revision: 25a872d29bd194830ae53cf8d9398234145c7fdd
CGO: enabled
diagH2b run ec=0
timeout: the monitored command dumped core
VERSION_EXIT=139
## buildinfo
third_party/sing-box-extended/sing-box-amd64: go1.26.4
	path	github.com/sagernet/sing-box/cmd/sing-box
	mod	github.com/sagernet/sing-box	(devel)	
	dep	filippo.io/edwards25519	v1.2.0	h1:crnVqOiS4jqYleHd9vaKZ+HKtHfllngJIiOpNpoJsjo=
	dep	github.com/AdguardTeam/golibs	v0.32.7	h1:3dmGlAVgmvquCCwHsvEl58KKcRAK3z1UnjMnwSIeDH4=
