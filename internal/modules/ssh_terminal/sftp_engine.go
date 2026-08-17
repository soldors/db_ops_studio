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
			MTime: info.ModTime().Format("2006-01-02 15:04"),
		})
	}
	return out, nil
}

// Download 将远端文件保存到本地。
func (e *SFTPEngine) Download(ctx context.Context, remote, local string) error {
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

	_, err = io.Copy(dst, src)
	return err
}

// Upload 将本地文件上传到远端。
func (e *SFTPEngine) Upload(ctx context.Context, local, remote string) error {
	src, err := os.Open(local)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := e.client.Create(remote)
	if err != nil {
		return err
	}
	defer dst.Close()

	_, err = io.Copy(dst, src)
	return err
}
