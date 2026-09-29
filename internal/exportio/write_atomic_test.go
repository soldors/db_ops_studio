package exportio

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 本文件是「原子落盘」这一格的闸门。这五条原先住在 sql_query 家（§6.20.20 的 G1／G2、
// §6.20.21 的 G10／G11／G14），helper 抽成共用包之后跟着搬过来——闸门留在别人家里，
// 就变成"生产这颗坏了、住在别人家的闸门照绿"（§6.23 那条「闸门不许在自己家里重抄生产接线」的反面）。
//
// 分工跟着搬清楚：
//   - 这一家钉 helper 本体（临时件的位置与名字、失败不碰目标、sink 掐笔、尾检查、早探）。
//   - sql_query 家钉三家格式函数与界面（G3～G9）、XLSX 的 zip 段真经过 sink（G12）、
//     以及三处接线文本（G13）。
//   - 两个跟踪页各家钉自己的接线与「掐了不落盘」（§6.22.5 ① 那一刀）。
//
// 三条都是进程内、不连库、不需要凭据。

// listDir 列出目录里的文件名，供"什么都没留下／只剩一份"这类判据。
func listDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读目录 %s: %v", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// G1：口径 ② 的全部价值——写失败碰不到目标。
//
// 三段按顺序长在一起：目标不存在时失败＝**什么都没有**；目标已存在时失败＝**旧内容原样**
// （"取消就把这一份删掉"那种做法会在第二段把用户原来那份一起没收）；成功＝目标换成新内容。
// 第三段是正对照：前两段说的"没变"必须由一段"变了"来证明不是恒绿。
func TestWriteAtomicReplacesOnlyOnSuccess(t *testing.T) {
	dir := t.TempDir()
	boom := errors.New("write: no space left on device")

	// ① 目标还不存在 ＋ fn 失败 ⇒ 目录里一个文件都没有（既没有目标，也没有临时件）。
	absent := filepath.Join(dir, "还不存在的.csv")
	err := WriteAtomic(context.Background(), absent, func(w *Sink) error {
		if _, err := w.Write([]byte("半份")); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("目标不存在时失败交回 err = %v，期望 %v", err, boom)
	}
	if left := listDir(t, dir); len(left) != 0 {
		t.Fatalf("失败后目录里剩 %v，期望空（半份文件与临时件都不许留）", left)
	}

	// ② 目标已有内容 ＋ fn 失败 ⇒ 旧内容一个字都不动。
	target := filepath.Join(dir, "out.csv")
	if err := os.WriteFile(target, []byte("旧的一份"), 0o600); err != nil {
		t.Fatal(err)
	}
	err = WriteAtomic(context.Background(), target, func(w *Sink) error {
		if _, err := w.Write([]byte("新的一份")); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("fn 失败时交回 err = %v，期望 %v", err, boom)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "旧的一份" {
		t.Fatalf("写失败后目标内容 = %q，期望保持旧的一份（口径 ②：失败碰不到目标）", raw)
	}
	if left := listDir(t, dir); len(left) != 1 || left[0] != "out.csv" {
		t.Fatalf("写失败后目录里剩 %v，期望只剩目标一份（临时件要收掉）", left)
	}

	// ③ 成功 ⇒ 换成新内容，且仍然只有一份。
	if err := WriteAtomic(context.Background(), target, func(w *Sink) error {
		_, err := w.Write([]byte("新的一份"))
		return err
	}); err != nil {
		t.Fatalf("成功那一档: %v", err)
	}
	if raw, err := os.ReadFile(target); err != nil || string(raw) != "新的一份" {
		t.Fatalf("成功后目标 = %q / err=%v，期望「新的一份」", raw, err)
	}
	if left := listDir(t, dir); len(left) != 1 {
		t.Fatalf("成功后目录里剩 %v，期望只剩目标一份", left)
	}
}

// G2：临时件必须与目标**同卷**——跨卷时 Windows 的改名直接失败，同卷改名才是原子的
// （os.Rename 走 MoveFileEx＋MOVEFILE_REPLACE_EXISTING，连"目标已存在"都不用先删）。
//
// 读的是 helper 交给 fn 的那只手的手柄名，它是真 CreateTemp 出来的路径，不是测试另算一份。
func TestWriteAtomicKeepsTempOnSameVolume(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "out.csv")
	var tmpPath string
	if err := WriteAtomic(context.Background(), target, func(w *Sink) error {
		tmpPath = w.Name()
		_, err := w.Write([]byte("内容"))
		return err
	}); err != nil {
		t.Fatalf("写出: %v", err)
	}
	if got := filepath.Dir(tmpPath); got != dir {
		t.Fatalf("临时件建在 %q，期望与目标同目录 %q", got, dir)
	}
	base := filepath.Base(tmpPath)
	if !strings.HasPrefix(base, ".dbops-export-") || !strings.HasSuffix(base, ".tmp") {
		t.Fatalf("临时件名字 = %q，期望 %q 这个形状（一眼可辨是半份东西）", base, TempPattern)
	}
}

// G10：Sink 那一层——掐了之后**一笔都不再落到磁盘**，而不是"落下去再报错"。
//
// 三条判据的分工：① 掐之前那笔必须真的落下去（正对照，否则"下层字节没涨"是恒绿）；
// ② 掐之后返回的是 ctx 的错本体（调用方那颗分类只看这一颗 ctx，换成别的值界面就报成
// "导出失败"而不是"已取消导出"）；
// ③ 掐之后下层文件大小一个字都不涨——钉的是"检查排在落笔之前"，
// 把顺序写反（先写下去再返回错）的变异只有这一条抓得住。
func TestSinkRefusesWritesAfterCancel(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sink.bin")
	tmp, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	sink := &Sink{ctx: ctx, f: tmp}

	if _, err := sink.Write([]byte("第一笔")); err != nil {
		_ = tmp.Close()
		t.Fatalf("没掐之前 Write 交回 err = %v，期望 nil", err)
	}
	cancel()
	n, err := sink.Write([]byte("第二笔不该落盘"))
	cerr := tmp.Close()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("掐之后 Write 交回 (n=%d, err=%v)，期望 context.Canceled", n, err)
	}
	if n != 0 {
		t.Fatalf("掐之后 Write 报的字节数 = %d，期望 0（半笔都不该算写成功）", n)
	}
	if cerr != nil {
		t.Fatal(cerr)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "第一笔" {
		t.Fatalf("掐之后下层内容 = %q，期望仍是「第一笔」——检查必须排在落笔之前", raw)
	}
}

// G11：取消排在**闭包顺利返回之后**——四格里只有 helper 那道尾检查覆盖的一格。
//
// 与 sql_query 家 G9 的分工要写清：G9 把取消排在最后一次进度回调上，那一档由各格式
// "Flush 之前"那道接住，尾检查此后再生效的机会是零；这里让闭包**成功返回**（各家那道都
// 走过去了）再掐 ctx，于是拦得住的只剩 WriteAtomic 里排在 Sync 之前这一道——把这道删掉的
// 变异只有这条红。
//
// 目标先放一份旧内容：这一格若漏拦，改名会把旧的顶掉，那正是口径 ② 要防的那件事。
func TestCancelBetweenWriteAndSyncStillBlocksRename(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "out.csv")
	if err := os.WriteFile(target, []byte("旧的一份"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := WriteAtomic(ctx, target, func(w *Sink) error {
		if _, err := w.Write([]byte("新的一份")); err != nil {
			return err
		}
		// 内容全落进临时件、闭包正要顺利返回——这是取消还能拦住的最后一格。
		cancel()
		return nil
	})
	if err == nil {
		t.Fatal("闭包返回后掐了 ctx，WriteAtomic 却报成功（尾检查没拦住改名）")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("交回的错 = %v，期望是 ctx 的错（分类那颗按「已取消」报，不报成磁盘失败）", err)
	}
	raw, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(raw) != "旧的一份" {
		t.Fatalf("取消后目标内容 = %q，期望仍是「旧的一份」（尾检查必须排在改名之前）", raw)
	}
	if left := listDir(t, dir); len(left) != 1 || left[0] != "out.csv" {
		t.Fatalf("取消后目录里剩 %v，期望只剩旧的那份（临时件要收掉）", left)
	}
}

// G14：早探——目标已存在又写不动时，**动手之前**就失败，而不是整份写完在改名那一步才报。
//
// 这一条是 §6.20.21 那批的变异计划当场逼出来的：`probeTarget` 是 §6.20.20 加的，而当时九条
// 闸门**没有一条钉它**（把整颗 probe 删掉，G1～G9 全绿）。它管的是最常见的失败形状"目标还开在
// Excel 里"，删掉的后果不是报错变了，而是**报错的时机**从"没动手"挪到"整份写完＋留下临时件"。
// 判据因此不能只看"交回错"，必须看**闭包有没有被调过**：被调过就说明已经动手了。
//
// 只读档靠 Windows 的 read-only 属性（Go 建文件时按 perm 位设，之后 O_WRONLY 打开报
// ACCESS_DENIED）——本工具只出 Windows 产物，这里不假装跨平台。
func TestWriteAtomicProbesTargetBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "locked.csv")
	if err := os.WriteFile(target, []byte("旧的一份"), 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(target, 0o600) })

	var calls int
	err := WriteAtomic(context.Background(), target, func(w *Sink) error {
		calls++
		_, e := w.Write([]byte("新的一份"))
		return e
	})
	if err == nil {
		t.Fatal("目标是只读的，WriteAtomic 却报成功")
	}
	if calls != 0 {
		t.Fatalf("闭包被调了 %d 次，期望 0——早探必须排在动手之前（临时件都不该建出来）", calls)
	}
	if left := listDir(t, dir); len(left) != 1 || left[0] != "locked.csv" {
		t.Fatalf("探到写不动之后目录里剩 %v，期望只剩那一份只读的旧文件", left)
	}
	raw, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(raw) != "旧的一份" {
		t.Fatalf("目标内容 = %q，期望仍是「旧的一份」", raw)
	}
}
