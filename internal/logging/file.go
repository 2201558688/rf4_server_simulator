package logging

import (
	"os"
	"path/filepath"
	"sync"
)

// File 是按行追加的日志文件。
//
// 为什么不用 bufio：进程可能被强杀（launcher 用 Process.Kill 停子进程），
// 缓冲区里的行会整批丢失。这里每次写都直接落到句柄，崩溃最多丢正在写的那一行。
// 写失败不 panic，返回错误让调用方决定是否降级为只写 stdout。
type File struct {
	mu   sync.Mutex
	f    *os.File
	path string
}

// OpenFile 打开（不存在则创建）日志文件，父目录不存在时一并创建。
// 返回错误时调用方应保留 stdout 输出并记录一次失败，而不是阻止进程启动。
func OpenFile(path string) (*File, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	return &File{f: f, path: path}, nil
}

// WriteLine 追加一行（自动补换行）。句柄已关闭时返回 os.ErrClosed。
func (l *File) WriteLine(line string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return os.ErrClosed
	}
	_, err := l.f.WriteString(line + "\n")
	return err
}

// Path 返回文件路径（空接收者安全）。
func (l *File) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// Close 关闭句柄；重复调用安全。
func (l *File) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}
