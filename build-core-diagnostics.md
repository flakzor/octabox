# build-core diagnostics run 52751097189
date: 2026-12-30T12:46:40Z
## version output (amd64)
=== strace run ===
timeout: the monitored command dumped core
strace-run done
10309 fstat(3, {st_mode=S_IFREG|0644, st_size=64008, ...}) = 0
10309 mmap(NULL, 71816, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f62fd349000
10309 mmap(0x7f62fd34c000, 36864, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x3000) = 0x7f62fd34c000
10309 mmap(0x7f62fd355000, 8192, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xc000) = 0x7f62fd355000
10309 mmap(0x7f62fd357000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe000) = 0x7f62fd357000
10309 mmap(0x7f62fd359000, 6280, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7f62fd359000
10309 close(3)                          = 0
10309 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libm.so.6", O_RDONLY|O_CLOEXEC) = 3
10309 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\0\0\0\0\0\0\0\0"..., 832) = 832
10309 fstat(3, {st_mode=S_IFREG|0644, st_size=952616, ...}) = 0
10309 mmap(NULL, 950296, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f62fd260000
10309 mmap(0x7f62fd270000, 520192, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x10000) = 0x7f62fd270000
10309 mmap(0x7f62fd2ef000, 360448, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x8f000) = 0x7f62fd2ef000
10309 mmap(0x7f62fd347000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe7000) = 0x7f62fd347000
10309 close(3)                          = 0
10309 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libc.so.6", O_RDONLY|O_CLOEXEC) = 3
10309 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\220\243\2\0\0\0\0\0"..., 832) = 832
10309 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10309 fstat(3, {st_mode=S_IFREG|0755, st_size=2129424, ...}) = 0
10309 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10309 mmap(NULL, 2174352, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f62fd000000
10309 mmap(0x7f62fd028000, 1609728, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x28000) = 0x7f62fd028000
10309 mmap(0x7f62fd1b1000, 323584, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1b1000) = 0x7f62fd1b1000
10309 mmap(0x7f62fd200000, 24576, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1ff000) = 0x7f62fd200000
10309 mmap(0x7f62fd206000, 52624, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7f62fd206000
10309 close(3)                          = 0
10309 mmap(NULL, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS, -1, 0) = 0x7f62fd25e000
10309 arch_prctl(ARCH_SET_FS, 0x7f62fd25ed40) = 0
10309 set_tid_address(0x7f62fd25f010)   = 10309
10309 set_robust_list(0x7f62fd25f020, 24) = 0
10309 rseq(0x7f62fd25f660, 0x20, 0, 0x53053053) = 0
10309 mprotect(0x7f62fd200000, 16384, PROT_READ) = 0
10309 mprotect(0x7f62fd347000, 4096, PROT_READ) = 0
10309 mprotect(0x7f62fd357000, 4096, PROT_READ) = 0
10309 mprotect(0x6e05000, 299008, PROT_READ) = 0
10309 mprotect(0x7f62fd3a5000, 8192, PROT_READ) = 0
10309 prlimit64(0, RLIMIT_STACK, NULL, {rlim_cur=16384*1024, rlim_max=RLIM64_INFINITY}) = 0
10309 munmap(0x7f62fd35b000, 38396)     = 0
10309 --- SIGSEGV {si_signo=SIGSEGV, si_code=SI_KERNEL, si_addr=NULL} ---
10309 +++ killed by SIGSEGV (core dumped) +++
=== diag F: clang + bfd, no with_quic ===
diagF build ec=1
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(fiat_p256_adx_mul.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(fiat_p256_adx_sqr.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(md5-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(chacha-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(chacha20_poly1305_x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(huf_decompress_amd64.o)(.eh_frame); no .eh_frame_hdr table will be created
clang: error: linker command failed with exit code 1 (use -v to see invocation)

env: ‘/tmp/sing-box-diagF’: No such file or directory
diagF run ec=127
=== diag F2: clang + bfd + --no-eh-frame-hdr, full tags ===
diagF2 build ec=1
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(fiat_p256_adx_mul.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(fiat_p256_adx_sqr.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(md5-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(chacha-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(chacha20_poly1305_x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(huf_decompress_amd64.o)(.eh_frame); no .eh_frame_hdr table will be created
clang: error: linker command failed with exit code 1 (use -v to see invocation)

env: ‘/tmp/sing-box-diagF2’: No such file or directory
diagF2 run ec=127
=== diag G: clang + lld, NO feature tags ===
diagG build ec=0
sing-box version 1.14.12-extended-2.8.0-mieru3.41-localstats-upstream-sniff
SBX-TUN-START-DOWN-EXCL-V1

Environment: go1.26.4 linux/amd64
Tags: badlinkname,tfogo_checklinkname0
Revision: 1ad9d01b07113a657cd87c6a93299cc1105945c1
CGO: enabled
diagG run ec=0
timeout: the monitored command dumped core
VERSION_EXIT=139
## buildinfo
third_party/sing-box-extended/sing-box-amd64: go1.26.4
	path	github.com/sagernet/sing-box/cmd/sing-box
	mod	github.com/sagernet/sing-box	(devel)	
	dep	filippo.io/edwards25519	v1.2.0	h1:crnVqOiS4jqYleHd9vaKZ+HKtHfllngJIiOpNpoJsjo=
	dep	github.com/AdguardTeam/golibs	v0.32.7	h1:3dmGlAVgmvquCCwHsvEl58KKcRAK3z1UnjMnwSIeDH4=
