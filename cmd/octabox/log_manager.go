package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// logManager is shared by the web process and the supervised core. All writes,
// rotations and clears take the same lock; no process keeps an archived inode.
// A logging failure never kills the tunnel: the error is exposed in the UI.
type logManager struct {
	mu          sync.Mutex
	path        string
	size        int64
	files       int
	disabled    bool
	lastError   string
	policyError string
}

func logParameters(s Settings) (int64, int, error) {
	size, count := s.LogMaxSizeMB, s.LogMaxFiles
	if size == 0 {
		size = 5
	}
	if count == 0 {
		count = 2
	}
	if size < 1 || size > 50 {
		return 0, 0, fmt.Errorf("размер файла журнала: от 1 до 50 МиБ")
	}
	if count < 1 || count > 10 {
		return 0, 0, fmt.Errorf("количество файлов журнала: от 1 до 10")
	}
	return int64(size) << 20, count, nil
}
func newLogManager(s Settings) *logManager { m := &logManager{}; m.Configure(s); return m }
func (m *logManager) Configure(s Settings) {
	size, count, e := logParameters(s)
	m.mu.Lock()
	defer m.mu.Unlock()
	if e != nil {
		m.policyError = e.Error()
		return
	}
	m.path = s.LogFile
	m.size = size
	m.files = count
	m.disabled = s.LogLevel == "none"
	m.policyError = ""
	if m.path == "" {
		m.policyError = "путь журнала не задан"
		return
	}
	record := func(e error) {
		if e != nil && !os.IsNotExist(e) && m.policyError == "" {
			m.policyError = e.Error()
		}
	}
	for i := count; i <= 9; i++ {
		record(os.Remove(fmt.Sprintf("%s.%d", m.path, i)))
	}
	for i := 0; i < count; i++ {
		path := m.path
		if i > 0 {
			path = fmt.Sprintf("%s.%d", path, i)
		}
		record(trimLogFile(path, size))
	}
}
func (m *logManager) Error() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.policyError != "" {
		return m.policyError
	}
	return m.lastError
}

// Keep the newest bytes when lowering a limit. Move data forward in fixed-size
// chunks, so memory use is bounded and running logging never follows symlinks.
func trimLogFile(path string, max int64) error {
	fd, e := syscall.Open(path, syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0600)
	if e != nil {
		return e
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return e
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("журнал не является обычным файлом: %s", path)
	}
	if st.Size() <= max {
		return nil
	}
	src := st.Size() - max
	var dst int64
	buf := make([]byte, 32*1024)
	for dst < max {
		n := int64(len(buf))
		if n > max-dst {
			n = max - dst
		}
		nr, e := f.ReadAt(buf[:int(n)], src+dst)
		if e != nil && e != io.EOF {
			return e
		}
		if nr != int(n) {
			return io.ErrUnexpectedEOF
		}
		nw, e := f.WriteAt(buf[:nr], dst)
		if e != nil {
			return e
		}
		if nw != nr {
			return io.ErrShortWrite
		}
		dst += int64(nr)
	}
	return f.Truncate(max)
}
func (m *logManager) openCurrent(flags int) (*os.File, error) {
	fd, e := syscall.Open(m.path, flags|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0600)
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(fd), m.path)
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() {
		f.Close()
		if e == nil {
			e = fmt.Errorf("журнал не является обычным файлом")
		}
		return nil, e
	}
	return f, nil
}
func (m *logManager) rotate() error {
	if m.files == 1 {
		return os.Remove(m.path)
	}
	last := fmt.Sprintf("%s.%d", m.path, m.files-1)
	if e := os.Remove(last); e != nil && !os.IsNotExist(e) {
		return e
	}
	for i := m.files - 2; i >= 1; i-- {
		old := fmt.Sprintf("%s.%d", m.path, i)
		dst := fmt.Sprintf("%s.%d", m.path, i+1)
		if e := os.Rename(old, dst); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	return os.Rename(m.path, m.path+".1")
}
func (m *logManager) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	total := len(p)
	if m.disabled || total == 0 {
		return total, nil
	}
	if m.path == "" || m.size <= 0 || m.files < 1 {
		m.lastError = "журнал не настроен"
		return total, nil
	}
	if e := os.MkdirAll(filepath.Dir(m.path), 0755); e != nil {
		m.lastError = e.Error()
		return total, nil
	}
	for len(p) > 0 {
		f, e := m.openCurrent(syscall.O_CREAT | syscall.O_WRONLY | syscall.O_APPEND)
		if e != nil {
			m.lastError = e.Error()
			return total, nil
		}
		st, e := f.Stat()
		if e != nil {
			f.Close()
			m.lastError = e.Error()
			return total, nil
		}
		if st.Size() >= m.size {
			f.Close()
			if e = m.rotate(); e != nil {
				m.lastError = e.Error()
				return total, nil
			}
			continue
		}
		n := int64(len(p))
		if n > m.size-st.Size() {
			n = m.size - st.Size()
		}
		written, e := f.Write(p[:int(n)])
		closeErr := f.Close()
		if e == nil {
			e = closeErr
		}
		if e != nil || written != int(n) {
			if e == nil {
				e = io.ErrShortWrite
			}
			m.lastError = e.Error()
			return total, nil
		}
		p = p[written:]
	}
	m.lastError = ""
	return total, nil
}

// Clear only current log and the bounded set of archive suffixes; keep inode
// paths protected against symlinks and do not touch unrelated/uninstall files.
func (m *logManager) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.path == "" {
		return fmt.Errorf("путь журнала не задан")
	}
	f, e := m.openCurrent(syscall.O_WRONLY | syscall.O_TRUNC)
	if e == nil {
		e = f.Close()
	}
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	for i := 1; i <= 9; i++ {
		if e := os.Remove(fmt.Sprintf("%s.%d", m.path, i)); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	m.lastError = ""
	m.policyError = ""
	return nil
}
