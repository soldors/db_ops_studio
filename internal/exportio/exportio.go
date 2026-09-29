// Package exportio 是「导出落盘」这一格的共用件：写进**目标同目录**的临时件，
// 只有全程成功才改名替换目标。
//
// 为什么是一颗单独的包而不是各家各写一份：§6.22.5 ① 记的正是这个形状——SQL 结果导出的
// 三格式已经走这条纪律（§6.20.20／§6.20.21），而两个跟踪页（MSSQL／Oracle Profiler）
// 还在就地 `os.Create`。同一条纪律有两份实现就会长成"导出改两次"，所以五处落盘**同调这一颗**。
//
// 与配置文件那颗的分工：`config.writeAtomicFile`（§6.22.1）拿的是整份内存字节、不吃 ctx，
// 因为配置就是"一次算完整份再落"；这一颗拿的是闭包，为的是流式写出（几十万人级的结果集
// 不能先在内存里攒整份），并让**每一笔**写都受 ctx 管。
package exportio

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

// WriteAtomic 把一次导出写进目标同目录的临时件，只有全程成功才改名替换目标（口径 ②）。
//
// 为什么不是"取消时把这一份删掉"（SFTP 那条做法）：保存框带 OFN_OVERWRITEPROMPT
// （`local_folder_windows.go:226`）＝覆盖已有文件是被允许的操作，而就地的
// `os.Create`/`SaveAs` 在**建文件那一刻**已经把用户原有的一份截断了；那时再删，
// 没收掉的是用户本来存在的那份。
// 仓里同一条纪律的现成件是 `config.writeAtomicFile`（§6.22.1），形状照它。
//
// 两处顺序都是硬的：
//   - 成功侧**先 Sync、再 Close、再 Rename**：改名换上去的得是落稳的内容。
//   - 失败侧**先 Close、再 Remove**：Windows 上句柄还开着就删是 sharing violation，
//     残骸照样留在原地（`sftp_engine.go:318-327` 的 abandonTransfer 把这条写在注释里）。
//
// 临时件必须建在目标**同目录**：跨卷时 Windows 的改名直接失败，同卷改名才是原子的
// （`os.Rename` 走 MoveFileEx＋MOVEFILE_REPLACE_EXISTING，能替换已存在的目标）。
// 代价如实写明：进程被强杀会在目标目录留下 `.dbops-export-*.tmp`，
// 与 §6.22.1 对配置文件同一个已接受取舍（未闭合 ④）。
//
// ctx 这一格是 §6.20.21 加的：闭包拿到的不是 `*os.File` 而是包了一层的 Sink，
// 所以"行写完之后的那一段"（XLSX 的整本 zip）也一笔一笔受 ctx 管；闭包顺利返回之后
// 还有一道检查排在 Sync 之前，那是改名之前能拦住的最后一格。
//
// 调用方负责决定「谁能掐这颗 ctx」：SQL 那三家掐在保存框那一轮，两个跟踪页从 §6.27 起掐在
// 界面那颗按钮上（忙时「导出」换成「取消导出」）。这一颗只管「ctx 停了就别再往下写、也别改名」，
// 所以它拿到的每一颗 ctx 都必须真的有人能掐——传 `context.Background()` 等于把这一格关掉。
func WriteAtomic(ctx context.Context, path string, write func(w *Sink) error) (err error) {
	if err = probeTarget(path); err != nil {
		return err
	}
	tmp, terr := os.CreateTemp(filepath.Dir(path), TempPattern)
	if terr != nil {
		return terr
	}
	tmpPath := tmp.Name()
	closed := false
	closeHandle := func() error {
		if closed {
			return nil
		}
		closed = true
		return tmp.Close()
	}
	defer func() {
		// 先关句柄再删：Windows 上删一个还开着的文件会失败，残骸就留在目标目录里。
		if cerr := closeHandle(); cerr != nil && err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(tmpPath)
		}
	}()
	if err = write(&Sink{ctx: ctx, f: tmp}); err != nil {
		return err
	}
	// 内容全写完了、还没 Sync/改名：取消能拦住的最后一格（§6.20.21）。
	// 这一道排在 Sync **之前**而不是之后——把一次已经停下来的写变成"落盘一半再撤"没有意义。
	if err = ctx.Err(); err != nil {
		return err
	}
	// 这三步的顺序是硬的，不是风格：Sync 必须在 Close 之前（关掉再 Sync 交回 file already closed，
	// 成功侧整个废掉），改名必须在 Close 之后（Windows 拒绝对还开着句柄的文件改名，报「被另一进程使用」）。
	// 两条都是 §6.22.7 那批变异实测回来的，不是推理出来的。
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = closeHandle(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// Sink 是临时件外面那一层「先看 ctx 再落笔」的写入目标（§6.20.21）。
//
// 为什么要包这一层：SQL 那三家写完行之后剩下的那段长活儿是 XLSX 的 zip——`File.Write` 里面
// archive/zip 一路 `io.Copy`，那是 excelize 自己的循环，我们没有接缝能把 ctx 递进去。
// 把保护放在**写目标**这一侧，zip 的每一笔都必须经过它，"取消最晚停在哪"才真的推到改名之前；
// 代价是一笔写在途时掐取消，它落完当前这一笔才报错（archive/zip 的写入粒度，不是我们的）。
//
// 返回的是 `ctx.Err()` 本体而不是包装错：分类那颗 `exportWasInterrupted` 按"同一颗 ctx 上
// 有没有错"判档（口径 ③），把错原样交回比造一个新错更好读。
type Sink struct {
	ctx context.Context
	f   *os.File
}

func (s *Sink) Write(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.f.Write(p)
}

// Name 让闸门能按临时件自己的路径去验"它建在目标同目录"，生产路径上不读它。
func (s *Sink) Name() string { return s.f.Name() }

// TempPattern 是导出临时件的名字形状：`*` 由 os.CreateTemp 填随机数。
// 前缀点号让它不混进"看着像导出结果"的文件里，`.tmp` 让它一眼就是半份东西。
const TempPattern = ".dbops-export-*.tmp"

// probeTarget 在动手之前试开一下最终目标，**不带** O_TRUNC（带了就把"探一下"变成"删一遍"）。
//
// 为什么要有这一颗：口径 ② 把失败推迟到了改名那一步，而"目标还开在 Excel 里"这种
// 最常见的失败，改动前是**开写就报**、改动后要等整份写完才报。探一下把它拉回前面。
// 探到能写**不等于**改得动（共享模式是另一回事），改名那一步的错照样如实回报。
// 目标还不存在时没有可探的，直接放行——创建它本来就是这一格的正当用途。
func probeTarget(path string) error {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	return f.Close()
}
