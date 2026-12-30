# build-core diagnostics run 52753015165
date: 2026-12-30T12:56:24Z
## version output (amd64)
=== strace run ===
timeout: the monitored command dumped core
strace-run done
10122 fstat(3, {st_mode=S_IFREG|0644, st_size=64008, ...}) = 0
10122 mmap(NULL, 71816, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7fc166f71000
10122 mmap(0x7fc166f74000, 36864, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x3000) = 0x7fc166f74000
10122 mmap(0x7fc166f7d000, 8192, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xc000) = 0x7fc166f7d000
10122 mmap(0x7fc166f7f000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe000) = 0x7fc166f7f000
10122 mmap(0x7fc166f81000, 6280, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7fc166f81000
10122 close(3)                          = 0
10122 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libm.so.6", O_RDONLY|O_CLOEXEC) = 3
10122 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\0\0\0\0\0\0\0\0"..., 832) = 832
10122 fstat(3, {st_mode=S_IFREG|0644, st_size=952616, ...}) = 0
10122 mmap(NULL, 950296, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7fc166e88000
10122 mmap(0x7fc166e98000, 520192, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x10000) = 0x7fc166e98000
10122 mmap(0x7fc166f17000, 360448, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x8f000) = 0x7fc166f17000
10122 mmap(0x7fc166f6f000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe7000) = 0x7fc166f6f000
10122 close(3)                          = 0
10122 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libc.so.6", O_RDONLY|O_CLOEXEC) = 3
10122 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\220\243\2\0\0\0\0\0"..., 832) = 832
10122 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10122 fstat(3, {st_mode=S_IFREG|0755, st_size=2129424, ...}) = 0
10122 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10122 mmap(NULL, 2174352, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7fc166c00000
10122 mmap(0x7fc166c28000, 1609728, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x28000) = 0x7fc166c28000
10122 mmap(0x7fc166db1000, 323584, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1b1000) = 0x7fc166db1000
10122 mmap(0x7fc166e00000, 24576, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1ff000) = 0x7fc166e00000
10122 mmap(0x7fc166e06000, 52624, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7fc166e06000
10122 close(3)                          = 0
10122 mmap(NULL, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS, -1, 0) = 0x7fc166e86000
10122 arch_prctl(ARCH_SET_FS, 0x7fc166e86d40) = 0
10122 set_tid_address(0x7fc166e87010)   = 10122
10122 set_robust_list(0x7fc166e87020, 24) = 0
10122 rseq(0x7fc166e87660, 0x20, 0, 0x53053053) = 0
10122 mprotect(0x7fc166e00000, 16384, PROT_READ) = 0
10122 mprotect(0x7fc166f6f000, 4096, PROT_READ) = 0
10122 mprotect(0x7fc166f7f000, 4096, PROT_READ) = 0
10122 mprotect(0x6e05000, 299008, PROT_READ) = 0
10122 mprotect(0x7fc166fcd000, 8192, PROT_READ) = 0
10122 prlimit64(0, RLIMIT_STACK, NULL, {rlim_cur=16384*1024, rlim_max=RLIM64_INFINITY}) = 0
10122 munmap(0x7fc166f83000, 38396)     = 0
10122 --- SIGSEGV {si_signo=SIGSEGV, si_code=SI_KERNEL, si_addr=NULL} ---
10122 +++ killed by SIGSEGV (core dumped) +++
=== diag H1: first half of feature tags ===
diagH1 build ec=0
sing-box version 1.14.12-extended-2.8.0-mieru3.41-localstats-upstream-sniff
SBX-TUN-START-DOWN-EXCL-V1

Environment: go1.26.4 linux/amd64
Tags: badlinkname,tfogo_checklinkname0,with_gvisor,with_dhcp,with_wireguard,with_utls,with_acme,with_clash_api,with_tailscale,with_masque,with_mtproxy,with_trusttunnel,with_call
Revision: 2edf3907e25b84634e788502af64a73a3b085247
CGO: enabled
diagH1 run ec=0
=== diag H2: second half of feature tags ===
diagH2 build ec=0
timeout: the monitored command dumped core
diagH2 run ec=139
timeout: the monitored command dumped core
VERSION_EXIT=139
## buildinfo
third_party/sing-box-extended/sing-box-amd64: go1.26.4
	path	github.com/sagernet/sing-box/cmd/sing-box
	mod	github.com/sagernet/sing-box	(devel)	
	dep	filippo.io/edwards25519	v1.2.0	h1:crnVqOiS4jqYleHd9vaKZ+HKtHfllngJIiOpNpoJsjo=
	dep	github.com/AdguardTeam/golibs	v0.32.7	h1:3dmGlAVgmvquCCwHsvEl58KKcRAK3z1UnjMnwSIeDH4=
