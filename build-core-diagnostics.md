# build-core diagnostics run 52748859763
date: 2026-12-30T12:34:46Z
## version output (amd64)
=== strace run ===
timeout: the monitored command dumped core
strace-run done
10093 fstat(3, {st_mode=S_IFREG|0644, st_size=64008, ...}) = 0
10093 mmap(NULL, 71816, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7fee52910000
10093 mmap(0x7fee52913000, 36864, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x3000) = 0x7fee52913000
10093 mmap(0x7fee5291c000, 8192, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xc000) = 0x7fee5291c000
10093 mmap(0x7fee5291e000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe000) = 0x7fee5291e000
10093 mmap(0x7fee52920000, 6280, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7fee52920000
10093 close(3)                          = 0
10093 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libm.so.6", O_RDONLY|O_CLOEXEC) = 3
10093 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\0\0\0\0\0\0\0\0"..., 832) = 832
10093 fstat(3, {st_mode=S_IFREG|0644, st_size=952616, ...}) = 0
10093 mmap(NULL, 950296, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7fee52827000
10093 mmap(0x7fee52837000, 520192, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x10000) = 0x7fee52837000
10093 mmap(0x7fee528b6000, 360448, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x8f000) = 0x7fee528b6000
10093 mmap(0x7fee5290e000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe7000) = 0x7fee5290e000
10093 close(3)                          = 0
10093 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libc.so.6", O_RDONLY|O_CLOEXEC) = 3
10093 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\220\243\2\0\0\0\0\0"..., 832) = 832
10093 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10093 fstat(3, {st_mode=S_IFREG|0755, st_size=2129424, ...}) = 0
10093 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10093 mmap(NULL, 2174352, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7fee52600000
10093 mmap(0x7fee52628000, 1609728, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x28000) = 0x7fee52628000
10093 mmap(0x7fee527b1000, 323584, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1b1000) = 0x7fee527b1000
10093 mmap(0x7fee52800000, 24576, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1ff000) = 0x7fee52800000
10093 mmap(0x7fee52806000, 52624, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7fee52806000
10093 close(3)                          = 0
10093 mmap(NULL, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS, -1, 0) = 0x7fee52825000
10093 arch_prctl(ARCH_SET_FS, 0x7fee52825d40) = 0
10093 set_tid_address(0x7fee52826010)   = 10093
10093 set_robust_list(0x7fee52826020, 24) = 0
10093 rseq(0x7fee52826660, 0x20, 0, 0x53053053) = 0
10093 mprotect(0x7fee52800000, 16384, PROT_READ) = 0
10093 mprotect(0x7fee5290e000, 4096, PROT_READ) = 0
10093 mprotect(0x7fee5291e000, 4096, PROT_READ) = 0
10093 mprotect(0x6e05000, 299008, PROT_READ) = 0
10093 mprotect(0x7fee5296c000, 8192, PROT_READ) = 0
10093 prlimit64(0, RLIMIT_STACK, NULL, {rlim_cur=16384*1024, rlim_max=RLIM64_INFINITY}) = 0
10093 munmap(0x7fee52922000, 38396)     = 0
10093 --- SIGSEGV {si_signo=SIGSEGV, si_code=SI_KERNEL, si_addr=NULL} ---
10093 +++ killed by SIGSEGV (core dumped) +++
=== diagnostic D: clang + GNU ld (bfd), full tags ===
diagD build ec=1
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(aesni-gcm-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(aesni-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(ghash-ssse3-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(ghash-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(rdrand-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(rsaz-avx2-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(sha1-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(sha256-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(sha512-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(vpaes-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(x86_64-mont-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(x86_64-mont5-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(fiat_p256_adx_mul.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(fiat_p256_adx_sqr.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(md5-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(chacha-x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(chacha20_poly1305_x86_64-linux.o)(.eh_frame); no .eh_frame_hdr table will be created
/usr/bin/ld.bfd: error in /home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(huf_decompress_amd64.o)(.eh_frame); no .eh_frame_hdr table will be created
clang: error: linker command failed with exit code 1 (use -v to see invocation)

env: ‘/tmp/sing-box-diagD’: No such file or directory
diagD run ec=127
=== diagnostic E: clang + lld, tags without with_quic (no cronet) ===
diagE build ec=0
timeout: the monitored command dumped core
diagE run ec=139
timeout: the monitored command dumped core
VERSION_EXIT=139
## buildinfo
third_party/sing-box-extended/sing-box-amd64: go1.26.4
	path	github.com/sagernet/sing-box/cmd/sing-box
	mod	github.com/sagernet/sing-box	(devel)	
	dep	filippo.io/edwards25519	v1.2.0	h1:crnVqOiS4jqYleHd9vaKZ+HKtHfllngJIiOpNpoJsjo=
	dep	github.com/AdguardTeam/golibs	v0.32.7	h1:3dmGlAVgmvquCCwHsvEl58KKcRAK3z1UnjMnwSIeDH4=
