package ssh_terminal

import (
	"context"
	"io"
	"os"
	"path/filepath"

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
	infos, err := e.client.ReadDir(dir)
	if err != nil {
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

// Upload 将本地文件上传到远端（无进度回调）。
func (e *SFTPEngine) Upload(ctx context.Context, local, remote string) error {
	return e.UploadWithProgress(ctx, local, remote, nil)
}

// UploadWithProgress 带进度回调的上传；ctx 取消即中止。
func (e *SFTPEngine) UploadWithProgress(ctx context.Context, local, remote string, onProgress ProgressFunc) error {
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

// Remove 删除远端文件或空目录。
func (e *SFTPEngine) Remove(path string, isDir bool) error {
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
