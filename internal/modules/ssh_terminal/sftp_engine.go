package ssh_terminal

import (
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// FileEntry 是 SFTP 抽屉中的文件条目。
// ModTime 保留原始时间而不是格式化串：按「修改时间」排序要跨年份比较，
// "01-02 15:04" 这种无年份串会把 12 月的旧文件排到 1 月的新文件前面。
type FileEntry struct {
	Name    string
	IsDir   bool
	Size    int64
	ModTime time.Time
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
			Name:    info.Name(),
			IsDir:   info.IsDir(),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}
	return out, nil
}

// Stat 取远端单个条目的信息；用于上传前判断同名目标是否已存在。
func (e *SFTPEngine) Stat(remote string) (os.FileInfo, error) {
	if e == nil || e.client == nil {
		return nil, os.ErrInvalid
	}
	return e.client.Stat(remote)
}

// Download 将远端文件保存到本地（无进度回调）。
func (e *SFTPEngine) Download(ctx context.Context, remote, local string) error {
	return e.DownloadWithProgress(ctx, remote, local, nil)
}

// DownloadWithProgress 带进度回调的下载；ctx 取消即中止。中止时同样会删掉本地
// 那份被截断的目标，理由见 UploadWithProgress。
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

	pw := &progressWriter{w: dst, total: info.Size(), fn: onProgress}
	if err := copyAware(ctx, pw, src); err != nil {
		abandonTransfer(dst, os.Remove, local)
		return err
	}
	// Close 也可能失败（缓冲没刷出去、磁盘满），吞掉它就等于把一份没写全的本地
	// 文件说成下载完成。
	if err := dst.Close(); err != nil {
		abandonTransfer(dst, os.Remove, local)
		return fmt.Errorf("写入本地文件 %q 失败: %w", local, err)
	}
	return nil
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
// 中止或出错时会删掉已经建出来的远端目标：Create 一落地就把目标截断成 0 字节，
// 只返回错误的话，路径上会留一个名字正确、内容残缺的文件。下游按名字取用时不会
// 察觉——这条链路在医院里是推文件用的，静默的半个文件比失败更糟。
// 删掉不是回滚：树上传走「合并覆盖」语义，原内容在 Create 那一步就已经没了。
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

	pr := &progressReader{r: src, total: info.Size(), fn: onProgress}
	if err := copyAware(ctx, dst, pr); err != nil {
		abandonTransfer(dst, e.client.Remove, remote)
		return err
	}
	// Close 才真正把 SSH_FXP_close 发出去；链路在收尾时断掉的话，不读它的错误就
	// 等于把一份服务端没接住的远端文件报成上传成功。
	if err := dst.Close(); err != nil {
		abandonTransfer(dst, e.client.Remove, remote)
		return fmt.Errorf("关闭远端文件 %q 失败: %w", remote, err)
	}
	return nil
}

// abandonTransfer 收拾一次没写完的传输：先关句柄再删掉目标。顺序不能反——本地
// 下载在 Windows 上句柄未关时删除会返回 sharing violation，远端句柄未关时服务端
// 也可能拒删，残骸照样留在原地。删除本身的失败刻意不回报：调用方已经在收一个
// 更有意义的传输错误，这里再包一层只会把「为什么失败」冲掉。
func abandonTransfer(handle io.Closer, remove func(string) error, name string) {
	_ = handle.Close()
	_ = remove(name)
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

// RemoveTree 递归删除远端文件或目录：目录连同其中的全部内容一起删掉。
// 主流客户端（WinSCP / FileZilla）删除非空目录都是「确认后连内容一起删」，
// 而 SFTP 协议本身没有递归删除，只能自己按「最深的先删」的顺序走一遍。
func (e *SFTPEngine) RemoveTree(ctx context.Context, remote string) error {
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
		return e.client.Remove(remote)
	}
	var targets []deleteTarget
	walker := e.client.Walk(remote)
	for walker.Step() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := walker.Err(); err != nil {
			return fmt.Errorf("遍历远端目录 %q 失败: %w", walker.Path(), err)
		}
		info := walker.Stat()
		if info == nil {
			return fmt.Errorf("遍历远端目录 %q 返回空文件信息", walker.Path())
		}
		targets = append(targets, deleteTarget{path: path.Clean(walker.Path()), isDir: info.IsDir()})
	}
	if len(targets) == 0 {
		// 空目录：Walk 至少给出根，走到这里说明远端目录刚被别人删掉。
		return nil
	}
	for _, t := range deleteOrder(targets) {
		if err := ctx.Err(); err != nil {
			return err
		}
		var err error
		if t.isDir {
			err = e.client.RemoveDirectory(t.path)
		} else {
			err = e.client.Remove(t.path)
		}
		if err != nil {
			return fmt.Errorf("删除 %q 失败: %w", t.path, err)
		}
	}
	return nil
}

// deleteTarget 是删除队列里的一项。带上 isDir 是因为 FXP_DELETE 与
// FXP_REMOVE（rmdir）是两个请求：把子目录当成文件删，OpenSSH 之外不少实现会
// 直接回 Failure，而标志位在 Walk 那一趟就顺手拿到了，不必回头再 Stat。
type deleteTarget struct {
	path  string
	isDir bool
}

// deleteOrder 把 Walk 收集到的条目排成「先删最里面的」。
// 按深度降序、同深度按路径降序即可保证任何父节点都排在它自己的子节点之后；
// 排序而不是依赖遍历顺序，是因为 Walk 的字典序会在 a 与 a/b/c 之间插入 a2。
func deleteOrder(targets []deleteTarget) []deleteTarget {
	out := append([]deleteTarget(nil), targets...)
	sort.SliceStable(out, func(i, j int) bool {
		di, dj := strings.Count(out[i].path, "/"), strings.Count(out[j].path, "/")
		if di != dj {
			return di > dj
		}
		return out[i].path > out[j].path
	})
	return out
}

// UploadTreeWithProgress 上传本地文件或目录。目录会递归创建远端子目录，
// 并保留所选目录这一层（与 DownloadTree 对称）。
func (e *SFTPEngine) UploadTreeWithProgress(ctx context.Context, localRoot, remoteRoot string, onProgress ProgressFunc) error {
	if e == nil || e.client == nil {
		return os.ErrInvalid
	}
	info, err := os.Stat(localRoot)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return e.UploadWithProgress(ctx, localRoot, remoteRoot, onProgress)
	}
	total, err := localTreeSize(localRoot)
	if err != nil {
		return err
	}
	if err := e.client.MkdirAll(remoteRoot); err != nil {
		return err
	}
	if onProgress != nil {
		onProgress(0, total)
	}
	var done int64
	walkErr := filepath.Walk(localRoot, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, rerr := filepath.Rel(localRoot, p)
		if rerr != nil {
			return rerr
		}
		if rel == "." {
			return nil
		}
		remote := joinRemote(remoteRoot, filepath.ToSlash(rel))
		if fi.IsDir() {
			return e.client.MkdirAll(remote)
		}
		if !fi.Mode().IsRegular() {
			return nil
		}
		baseDone := done
		if uerr := e.UploadWithProgress(ctx, p, remote, func(fileDone, _ int64) {
			if onProgress != nil {
				onProgress(baseDone+fileDone, total)
			}
		}); uerr != nil {
			return fmt.Errorf("上传本地文件 %q 失败: %w", p, uerr)
		}
		done += fi.Size()
		return nil
	})
	if walkErr != nil {
		return walkErr
	}
	if onProgress != nil {
		onProgress(total, total)
	}
	return nil
}

func localTreeSize(root string) (int64, error) {
	var total int64
	err := filepath.Walk(root, func(_ string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if fi.Mode().IsRegular() {
			total += fi.Size()
		}
		return nil
	})
	return total, err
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
