package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenFileCreatesParentAndAppends(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "app.log")
	f, err := OpenFile(path)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if err := f.WriteLine("第一行"); err != nil {
		t.Fatalf("WriteLine: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// 重新打开必须是追加而不是截断：重启后历史日志不能丢。
	f2, err := OpenFile(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if err := f2.WriteLine("第二行"); err != nil {
		t.Fatalf("WriteLine after reopen: %v", err)
	}
	_ = f2.Close()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	got := string(data)
	if !strings.Contains(got, "第一行\n") || !strings.Contains(got, "第二行\n") {
		t.Fatalf("日志内容不符，期望两行都在，实得 %q", got)
	}
	if strings.Count(got, "第一行") != 1 {
		t.Fatalf("首行被重复写入或截断：%q", got)
	}
}

func TestWriteLineAfterCloseFails(t *testing.T) {
	f, err := OpenFile(filepath.Join(t.TempDir(), "app.log"))
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := f.WriteLine("晚了"); err != os.ErrClosed {
		t.Fatalf("关闭后写入应返回 os.ErrClosed，实得 %v", err)
	}
	// 重复关闭必须安全：退出路径可能关两次。
	if err := f.Close(); err != nil {
		t.Fatalf("重复 Close: %v", err)
	}
	if f.Path() == "" {
		t.Fatalf("Path 不应为空")
	}
}
