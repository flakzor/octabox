# build-core diagnostics run 52746710644
date: 2026-12-30T12:20:51Z
## version output (amd64)
=== strace run ===
timeout: the monitored command dumped core
strace-run done
10108 fstat(3, {st_mode=S_IFREG|0644, st_size=64008, ...}) = 0
10108 mmap(NULL, 71816, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f9c23589000
10108 mmap(0x7f9c2358c000, 36864, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x3000) = 0x7f9c2358c000
10108 mmap(0x7f9c23595000, 8192, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xc000) = 0x7f9c23595000
10108 mmap(0x7f9c23597000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe000) = 0x7f9c23597000
10108 mmap(0x7f9c23599000, 6280, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7f9c23599000
10108 close(3)                          = 0
10108 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libm.so.6", O_RDONLY|O_CLOEXEC) = 3
10108 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\0\0\0\0\0\0\0\0"..., 832) = 832
10108 fstat(3, {st_mode=S_IFREG|0644, st_size=952616, ...}) = 0
10108 mmap(NULL, 950296, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f9c234a0000
10108 mmap(0x7f9c234b0000, 520192, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x10000) = 0x7f9c234b0000
10108 mmap(0x7f9c2352f000, 360448, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x8f000) = 0x7f9c2352f000
10108 mmap(0x7f9c23587000, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0xe7000) = 0x7f9c23587000
10108 close(3)                          = 0
10108 openat(AT_FDCWD, "/lib/x86_64-linux-gnu/libc.so.6", O_RDONLY|O_CLOEXEC) = 3
10108 read(3, "\177ELF\2\1\1\3\0\0\0\0\0\0\0\0\3\0>\0\1\0\0\0\220\243\2\0\0\0\0\0"..., 832) = 832
10108 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10108 fstat(3, {st_mode=S_IFREG|0755, st_size=2129424, ...}) = 0
10108 pread64(3, "\6\0\0\0\4\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0@\0\0\0\0\0\0\0"..., 784, 64) = 784
10108 mmap(NULL, 2174352, PROT_READ, MAP_PRIVATE|MAP_DENYWRITE, 3, 0) = 0x7f9c23200000
10108 mmap(0x7f9c23228000, 1609728, PROT_READ|PROT_EXEC, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x28000) = 0x7f9c23228000
10108 mmap(0x7f9c233b1000, 323584, PROT_READ, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1b1000) = 0x7f9c233b1000
10108 mmap(0x7f9c23400000, 24576, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_DENYWRITE, 3, 0x1ff000) = 0x7f9c23400000
10108 mmap(0x7f9c23406000, 52624, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_FIXED|MAP_ANONYMOUS, -1, 0) = 0x7f9c23406000
10108 close(3)                          = 0
10108 mmap(NULL, 8192, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS, -1, 0) = 0x7f9c2349e000
10108 arch_prctl(ARCH_SET_FS, 0x7f9c2349ed40) = 0
10108 set_tid_address(0x7f9c2349f010)   = 10108
10108 set_robust_list(0x7f9c2349f020, 24) = 0
10108 rseq(0x7f9c2349f660, 0x20, 0, 0x53053053) = 0
10108 mprotect(0x7f9c23400000, 16384, PROT_READ) = 0
10108 mprotect(0x7f9c23587000, 4096, PROT_READ) = 0
10108 mprotect(0x7f9c23597000, 4096, PROT_READ) = 0
10108 mprotect(0x6e05000, 299008, PROT_READ) = 0
10108 mprotect(0x7f9c235e5000, 8192, PROT_READ) = 0
10108 prlimit64(0, RLIMIT_STACK, NULL, {rlim_cur=16384*1024, rlim_max=RLIM64_INFINITY}) = 0
10108 munmap(0x7f9c2359b000, 38396)     = 0
10108 --- SIGSEGV {si_signo=SIGSEGV, si_code=SI_KERNEL, si_addr=NULL} ---
10108 +++ killed by SIGSEGV (core dumped) +++
=== diagnostic build B: gcc -m64 + GNU ld, full tags ===
diagB build ec=1
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(buffer.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(engine.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(runnables.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(url_request.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(cronet.idl_impl_interface.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(cronet.idl_impl_struct.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(bidirectional_stream_c.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(hash_value.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(cert_verify_proc.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(cert_verify_proc_builtin.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(cert_verify_result.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(crl_set.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(ct_log_verifier.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(ct_log_verifier_util.o)' is incompatible with i386:x86-64 output
/usr/bin/ld: unknown architecture of input file `/home/runner/go/pkg/mod/github.com/sagernet/cronet-go/lib/linux_amd64@v0.0.0-20261126082848-2767273ce7ab/libcronet.a(ct_policy_enforcer.o)' is incompatible with i386:x86-64 output
env: ‘/tmp/sing-box-diagB’: No such file or directory
diagB run ec=127
=== diagnostic build C: pure Go CGO_ENABLED=0 ===
diagC build ec=1
env: ‘/tmp/sing-box-diagC’: No such file or directory
diagC run ec=127
timeout: the monitored command dumped core
VERSION_EXIT=139
## buildinfo
third_party/sing-box-extended/sing-box-amd64: go1.26.4
	path	github.com/sagernet/sing-box/cmd/sing-box
	mod	github.com/sagernet/sing-box	(devel)	
	dep	filippo.io/edwards25519	v1.2.0	h1:crnVqOiS4jqYleHd9vaKZ+HKtHfllngJIiOpNpoJsjo=
	dep	github.com/AdguardTeam/golibs	v0.32.7	h1:3dmGlAVgmvquCCwHsvEl58KKcRAK3z1UnjMnwSIeDH4=
