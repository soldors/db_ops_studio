package ssh_terminal

import (
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// FileEntry 是 SFTP 抽屉中的文件条目。
type FileEntry struct {
	Name  string
	IsDir bool
	Size  int64
	MTime string
}

// ProgressFunc 传输进度回调：done/total 字节数。可能在后台 goroutine 触发。
type ProgressFunc func(done, total int64)

// SFTPEngine 基于 golang.org/x/crypto/ssh + github.com/pkg/sftp。
type SFTPEngine struct {
	client *sftp.Client
}

// NewSFTPEngine 从已建立的 SSH 客户端创建 SFTP 会话。
func NewSFTPEngine(sshClient *ssh.Client) (*SFTPEngine, error) {
	client, err := sftp.NewClient(sshClient)
	if err != nil {
		return nil, err
	}
	return &SFTPEngine{client: client}, nil
}

// Close 关闭 SFTP 会话。
func (e *SFTPEngine) Close() error {
	if e == nil || e.client == nil {
		return nil
	}
	return e.client.Close()
}

// RealPath 解析远端路径为绝对路径（用于确定登录后主目录）。
func (e *SFTPEngine) RealPath(p string) (string, error) {
	if e == nil || e.client == nil {
		return "", os.ErrInvalid
	}
	return e.client.RealPath(p)
}

// List 列出目录内容。
func (e *SFTPEngine) List(ctx context.Context, dir string) ([]FileEntry, error) {
	if e == nil || e.client == nil {
		return nil, os.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	infos, err := e.client.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := make([]FileEntry, 0, len(infos))
	for _, info := range infos {
		out = append(out, FileEntry{
			Name:  info.Name(),
			IsDir: info.IsDir(),
			Size:  info.Size(),
			MTime: info.ModTime().Format("01-02 15:04"),
		})
	}
	return out, nil
}

// Download 将远端文件保存到本地（无进度回调）。
func (e *SFTPEngine) Download(ctx context.Context, remote, local string) error {
	return e.DownloadWithProgress(ctx, remote, local, nil)
}

// DownloadWithProgress 带进度回调的下载；ctx 取消即中止。
func (e *SFTPEngine) DownloadWithProgress(ctx context.Context, remote, local string, onProgress ProgressFunc) error {
	if e == nil || e.client == nil {
		return os.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := e.client.Stat(remote)
	if err != nil {
		return err
	}
	src, err := e.client.Open(remote)
	if err != nil {
		return err
	}
	defer src.Close()

	if err := os.MkdirAll(filepath.Dir(local), 0o700); err != nil {
		return err
	}
	dst, err := os.Create(local)
	if err != nil {
		return err
	}
	defer dst.Close()

	pw := &progressWriter{w: dst, total: info.Size(), fn: onProgress}
	return copyAware(ctx, pw, src)
}

// DownloadTree 将远端文件或目录下载到本地路径。
// 目录会保留所选目录这一层，并递归创建本地子目录。
func (e *SFTPEngine) DownloadTree(ctx context.Context, remote, local string) error {
	return e.DownloadTreeWithProgress(ctx, remote, local, nil)
}

// DownloadTreeWithProgress 递归下载远端文件/目录，并以整个目录树为总量回报进度。
// 目录下载先统计文件总大小，再使用 Walk 逐项传输，避免进度条在传输中途反复跳变。
func (e *SFTPEngine) DownloadTreeWithProgress(ctx context.Context, remote, local string, onProgress ProgressFunc) error {
	if e == nil || e.client == nil {
		return os.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := e.client.Stat(remote)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return e.DownloadWithProgress(ctx, remote, local, onProgress)
	}
	if err := os.MkdirAll(local, 0o700); err != nil {
		return err
	}

	total, err := e.treeSize(ctx, remote)
	if err != nil {
		return err
	}
	if onProgress != nil {
		onProgress(0, total)
	}

	root := path.Clean(remote)
	var done int64
	walker := e.client.Walk(remote)
	for walker.Step() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := walker.Err(); err != nil {
			return fmt.Errorf("遍历远端目录 %q 失败: %w", walker.Path(), err)
		}
		entryInfo := walker.Stat()
		if entryInfo == nil {
			return fmt.Errorf("遍历远端目录 %q 返回空文件信息", walker.Path())
		}

		rel, err := remoteRelativePath(root, path.Clean(walker.Path()))
		if err != nil {
			return fmt.Errorf("计算远端相对路径失败: %w", err)
		}
		if rel == "." {
			continue
		}
		if rel == ".." || strings.HasPrefix(rel, "../") {
			return fmt.Errorf("远端路径越界: %q", walker.Path())
		}
		localPath := filepath.Join(local, filepath.FromSlash(rel))
		if entryInfo.IsDir() {
			if err := os.MkdirAll(localPath, 0o700); err != nil {
				return err
			}
			continue
		}

		baseDone := done
		if err := e.DownloadWithProgress(ctx, walker.Path(), localPath, func(fileDone, _ int64) {
			if onProgress != nil {
				onProgress(baseDone+fileDone, total)
			}
		}); err != nil {
			return fmt.Errorf("下载远端文件 %q 失败: %w", walker.Path(), err)
		}
		done += entryInfo.Size()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if onProgress != nil {
		onProgress(total, total)
	}
	return nil
}

func (e *SFTPEngine) treeSize(ctx context.Context, root string) (int64, error) {
	var total int64
	walker := e.client.Walk(root)
	for walker.Step() {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if err := walker.Err(); err != nil {
			return 0, fmt.Errorf("遍历远端目录 %q 失败: %w", walker.Path(), err)
		}
		info := walker.Stat()
		if info != nil && !info.IsDir() {
			total += info.Size()
		}
	}
	return total, nil
}

// remoteRelativePath calculates a relative path with POSIX separators. The
// remote SFTP namespace uses '/', even when the local build target is Windows,
// so filepath.Rel must not be used here.
func remoteRelativePath(root, target string) (string, error) {
	root = path.Clean(root)
	target = path.Clean(target)
	if target == root {
		return ".", nil
	}
	if root == "." {
		if path.IsAbs(target) {
			return "", fmt.Errorf("目标不在相对根目录内")
		}
		if strings.HasPrefix(target, "../") || target == ".." {
			return "", fmt.Errorf("目标不在根目录内")
		}
		return target, nil
	}
	prefix := root + "/"
	if root == "/" {
		prefix = "/"
	}
	if !strings.HasPrefix(target, prefix) {
		return "", fmt.Errorf("目标不在根目录内")
	}
	return strings.TrimPrefix(target, prefix), nil
}

// Upload 将本地文件上传到远端（无进度回调）。
func (e *SFTPEngine) Upload(ctx context.Context, local, remote string) error {
	return e.UploadWithProgress(ctx, local, remote, nil)
}

// UploadWithProgress 带进度回调的上传；ctx 取消即中止。
func (e *SFTPEngine) UploadWithProgress(ctx context.Context, local, remote string, onProgress ProgressFunc) error {
	if e == nil || e.client == nil {
		return os.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	src, err := os.Open(local)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return err
	}

	dst, err := e.client.Create(remote)
	if err != nil {
		return err
	}
	defer dst.Close()

	pr := &progressReader{r: src, total: info.Size(), fn: onProgress}
	return copyAware(ctx, dst, pr)
}

// CreateFile 创建一个空的远端文件；如果目标已存在则返回错误，不覆盖原文件。
func (e *SFTPEngine) CreateFile(remote string) error {
	if e == nil || e.client == nil {
		return os.ErrInvalid
	}
	f, err := e.client.OpenFile(remote, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	return f.Close()
}

// CreateDirectory 在远端当前目录创建一个文件夹。
func (e *SFTPEngine) CreateDirectory(remote string) error {
	if e == nil || e.client == nil {
		return os.ErrInvalid
	}
	return e.client.Mkdir(remote)
}

// Rename 重命名远端文件或文件夹。
func (e *SFTPEngine) Rename(oldRemote, newRemote string) error {
	if e == nil || e.client == nil {
		return os.ErrInvalid
	}
	return e.client.Rename(oldRemote, newRemote)
}

// Remove 删除远端文件或空目录。
func (e *SFTPEngine) Remove(path string, isDir bool) error {
	if e == nil || e.client == nil {
		return os.ErrInvalid
	}
	if isDir {
		return e.client.RemoveDirectory(path)
	}
	return e.client.Remove(path)
}

// copyAware 在拷贝过程中响应 ctx 取消。
func copyAware(ctx context.Context, dst io.Writer, src io.Reader) error {
	buf := make([]byte, 64*1024)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return werr
			}
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return rerr
		}
	}
}

// progressWriter 包装写出端并回报进度。
type progressWriter struct {
	w     io.Writer
	done  int64
	total int64
	fn    ProgressFunc
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.done += int64(n)
	if p.fn != nil {
		p.fn(p.done, p.total)
	}
	return n, err
}

// progressReader 包装读出端并回报进度。
type progressReader struct {
	r     io.Reader
	done  int64
	total int64
	fn    ProgressFunc
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.fn != nil && n > 0 {
		p.fn(p.done, p.total)
	}
	return n, err
}
