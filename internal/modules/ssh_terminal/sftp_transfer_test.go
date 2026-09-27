package ssh_terminal

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"
)

// xferChunk 是 copyAware 的缓冲大小。源文件只要不超过一块，取消就会落在「写完
// 最后一块」之后而不是传输中途，下面的残骸闸门就成了空转，所以夹具都取 2 块多。
const xferChunk = 64 * 1024

// newLoopbackSFTP 起一个进程内的 SFTP 会话：net.Pipe 两头，一头跑 pkg/sftp 自带
// 的服务端（它直接读写本机目录，所以「远端路径」就是本机临时目录里的路径），另一
// 头交给真实引擎。之所以不拿假对象替掉 *sftp.Client：这次要验的正是 Create 之后出
// 错时远端残骸有没有被真删掉，删除的结果只能由真会话观察。
func newLoopbackSFTP(t *testing.T) (*SFTPEngine, string) {
	t.Helper()
	root := t.TempDir()
	pipeA, pipeB := net.Pipe()
	server, err := sftp.NewServer(pipeB)
	if err != nil {
		t.Fatalf("sftp.NewServer: %v", err)
	}
	go func() {
		_ = server.Serve()
	}()
	client, err := sftp.NewClientPipe(pipeA, pipeA)
	if err != nil {
		_ = server.Close()
		t.Fatalf("sftp.NewClientPipe: %v", err)
	}
	// 关会话的 Cleanup 比 t.TempDir 自己的清理后注册，因此先跑：Windows 上留着
	// 打开的句柄会让整片临时目录删不掉。
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
	})
	return &SFTPEngine{client: client}, root
}

// remoteOf 把「远端」条目名拼成两种写法：交给引擎的要正斜杠，测试自己核对本机
// 落点的要交给 os.Stat。
func remoteOf(t *testing.T, root, name string) (remote, local string) {
	t.Helper()
	local = filepath.Join(root, name)
	return filepath.ToSlash(local), local
}

func xferFiller(n int) []byte {
	buf := make([]byte, n)
	for i := range buf {
		buf[i] = byte('A' + i%26)
	}
	return buf
}

func TestUploadCancelLeavesNoPartialRemote(t *testing.T) {
	engine, root := newLoopbackSFTP(t)
	srcDir := t.TempDir()
	payload := xferFiller(2*xferChunk + 7)
	local := filepath.Join(srcDir, "his_push.dat")
	if err := os.WriteFile(local, payload, 0o600); err != nil {
		t.Fatalf("准备本地源文件失败: %v", err)
	}
	remote, remoteLocal := remoteOf(t, root, "his_push.dat")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var progressed int64
	// 进度回调是在 progressReader.Read 里同步跑的，在这里取消，copyAware 下一轮
	// 循环开头就会返回——此时至少一块数据已经写到远端，是真实的「传到一半被取消」。
	err := engine.UploadWithProgress(ctx, local, remote, func(done, total int64) {
		if done > progressed {
			progressed = done
		}
		cancel()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("取消上传返回 %v，想要 context.Canceled", err)
	}
	if progressed == 0 {
		t.Fatal("进度回调一次都没跑到：取消落在了任何字节写出之前，这道闸门什么也没验到")
	}
	if info, statErr := os.Stat(remoteLocal); statErr == nil {
		t.Fatalf("取消后远端留下 %d 字节的残骸 %s，想要文件整体不存在", info.Size(), remote)
	}
}

func TestUploadSuccessKeepsWholeRemoteFile(t *testing.T) {
	engine, root := newLoopbackSFTP(t)
	srcDir := t.TempDir()
	payload := xferFiller(2*xferChunk + 7)
	local := filepath.Join(srcDir, "his_push.dat")
	if err := os.WriteFile(local, payload, 0o600); err != nil {
		t.Fatalf("准备本地源文件失败: %v", err)
	}
	remote, remoteLocal := remoteOf(t, root, "his_push.dat")

	if err := engine.UploadWithProgress(context.Background(), local, remote, nil); err != nil {
		t.Fatalf("正常上传失败: %v", err)
	}
	got, err := os.ReadFile(remoteLocal)
	if err != nil {
		t.Fatalf("上传成功后远端文件不见了: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("远端内容与源不一致：源 %d 字节，远端 %d 字节", len(payload), len(got))
	}
}

func TestDownloadCancelLeavesNoPartialLocal(t *testing.T) {
	engine, root := newLoopbackSFTP(t)
	payload := xferFiller(2*xferChunk + 7)
	remote, remoteLocal := remoteOf(t, root, "remote_report.log")
	if err := os.WriteFile(remoteLocal, payload, 0o600); err != nil {
		t.Fatalf("准备远端源文件失败: %v", err)
	}
	dstDir := t.TempDir()
	local := filepath.Join(dstDir, "remote_report.log")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var progressed int64
	err := engine.DownloadWithProgress(ctx, remote, local, func(done, total int64) {
		if done > progressed {
			progressed = done
		}
		cancel()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("取消下载返回 %v，想要 context.Canceled", err)
	}
	if progressed == 0 {
		t.Fatal("进度回调一次都没跑到：取消落在了任何字节落盘之前，这道闸门什么也没验到")
	}
	if info, statErr := os.Stat(local); statErr == nil {
		t.Fatalf("取消后本地留下 %d 字节的残骸 %s，想要文件整体不存在", info.Size(), local)
	}
}

func TestDownloadSuccessKeepsWholeLocalFile(t *testing.T) {
	engine, root := newLoopbackSFTP(t)
	payload := xferFiller(2*xferChunk + 7)
	remote, remoteLocal := remoteOf(t, root, "remote_report.log")
	if err := os.WriteFile(remoteLocal, payload, 0o600); err != nil {
		t.Fatalf("准备远端源文件失败: %v", err)
	}
	dstDir := t.TempDir()
	local := filepath.Join(dstDir, "remote_report.log")

	if err := engine.DownloadWithProgress(context.Background(), remote, local, nil); err != nil {
		t.Fatalf("正常下载失败: %v", err)
	}
	got, err := os.ReadFile(local)
	if err != nil {
		t.Fatalf("下载成功后本地文件不见了: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("本地内容与源不一致：源 %d 字节，本地 %d 字节", len(payload), len(got))
	}
}
