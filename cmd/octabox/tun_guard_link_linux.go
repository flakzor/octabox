package main

import (
	"encoding/binary"
	"fmt"
	"net"
	"syscall"
	"time"
)

// tunGuardLinkChange only changes IFF_UP on the exact, previously observed
// interface index. It never performs a name-based shell command. The caller
// must hold the application configuration lock and revalidate ownership.
func tunGuardLinkChange(name string, index int, up bool) error {
	if name == "" || index <= 0 {
		return fmt.Errorf("invalid interface identity")
	}
	before, err := net.InterfaceByIndex(index)
	if err != nil || before.Name != name {
		return fmt.Errorf("interface identity changed")
	}
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, syscall.NETLINK_ROUTE)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	if err = syscall.Bind(fd, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return err
	}
	timeout := syscall.NsecToTimeval((2 * time.Second).Nanoseconds())
	if err = syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &timeout); err != nil {
		return err
	}
	// nlmsghdr + ifinfomsg, all integer fields use native byte order.
	msg := make([]byte, 32)
	binary.NativeEndian.PutUint32(msg[0:4], uint32(len(msg)))
	binary.NativeEndian.PutUint16(msg[4:6], syscall.RTM_NEWLINK)
	binary.NativeEndian.PutUint16(msg[6:8], syscall.NLM_F_REQUEST|syscall.NLM_F_ACK)
	binary.NativeEndian.PutUint32(msg[8:12], 1)
	msg[16] = syscall.AF_UNSPEC
	binary.NativeEndian.PutUint32(msg[20:24], uint32(index))
	if up {
		binary.NativeEndian.PutUint32(msg[24:28], syscall.IFF_UP)
	}
	binary.NativeEndian.PutUint32(msg[28:32], syscall.IFF_UP)
	if err = syscall.Sendto(fd, msg, 0, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return err
	}
	buf := make([]byte, 8192)
	for {
		n, from, e := syscall.Recvfrom(fd, buf, 0)
		if e != nil {
			return e
		}
		sender, ok := from.(*syscall.SockaddrNetlink)
		if !ok || sender.Pid != 0 {
			continue
		}
		replies, e := syscall.ParseNetlinkMessage(buf[:n])
		if e != nil {
			return e
		}
		for _, r := range replies {
			if r.Header.Seq != 1 || r.Header.Type != syscall.NLMSG_ERROR {
				continue
			}
			if len(r.Data) < 4 {
				return fmt.Errorf("short netlink acknowledgement")
			}
			code := int32(binary.NativeEndian.Uint32(r.Data[:4]))
			if code != 0 {
				return syscall.Errno(-code)
			}
			after, e := net.InterfaceByIndex(index)
			if e != nil || after.Name != name {
				return fmt.Errorf("interface identity changed after operation")
			}
			if (after.Flags&net.FlagUp != 0) != up {
				return fmt.Errorf("interface state verification failed")
			}
			return nil
		}
	}
}
