package theme

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 用法级闸门：**文字墨色不得直接取 ColorPrimary。**
//
// 这条规矩是 2026-09-23 抬弱化档时被逼出来的。ColorPrimary（深 #3B82F6 / 浅 #2563EB）
// 是**填充色**——它设计给实心按钮配白字（5.17:1），拿来当文字在深色底上只有
// 4.67~5.00、在浅色底上只有 4.39~4.72，比抬完之后的弱化灰还淡。于是所有「用主色
// 标记状态」的文字（排序表头、设置选中项、SFTP 目录名、面包屑标题、收藏星）
// 都跟相邻的灰字比出**反转**：标记态反而更淡。
//
// 修法是统一的：文字走 ColorOnPrimaryContainer（全 6 个强调色 × 2 板 × 3 种底上
// 最小 5.50，且恒定比弱化灰与 ColorPrimary 更醒目，由 TestPrimaryInkOutranksPlainInk
// 守），图标 / 边框 / 滑块 / 光标继续用 ColorPrimary。
//
// 为什么必须扫源码：色板闸门只看**取值**，看不见**哪个 token 被用在哪**上——上一轮
// 对比度全部达标、语义却错了，正是这个盲区。新写的视图不会登记进任何清单，
// 只有全量扫描拦得住（同一教条见 components/dialog_button_gate_test.go）。
//
// 覆盖边界（有意为之）：按**标识符**判定。`lbl`/`label`/`arrow` 恒为文字；
// `textCol`/`titleCol` 是本工程里两个只用于文字的变量名。`ink`/`col`/`iconCol`/`fg`
// 归图标与状态类（它们只要 3:1，何况 `fg` 在 home 与 shell 里正是「未监控」「导航
// 未激活」这类合理的弱化档文字），不在此闸门范围内。
var primaryTextInk = regexp.MustCompile(`(lbl|label|arrow)\.Color = theme\.ColorPrimary\b|(textCol|titleCol) = theme\.ColorPrimary\s*$`)

// anyTextInk 是上面那条正则的「全色」版本，只用来证明扫描真的扫到了东西。
var anyTextInk = regexp.MustCompile(`(lbl|label|arrow)\.Color = theme\.Color\w+|(textCol|titleCol) = theme\.Color\w+`)

func TestTextInkNeverUsesFillColor(t *testing.T) {
	root := filepath.Join("..", "..")
	var files, assignments int
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "third_party" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(raw)
		files++
		assignments += len(anyTextInk.FindAllString(src, -1))
		for _, m := range primaryTextInk.FindAllString(src, -1) {
			t.Errorf("%s: %q —— 文字墨色不得用 ColorPrimary（填充色），请改 ColorOnPrimaryContainer",
				path, strings.TrimSpace(m))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	// 两条防哑兜底：目录结构或标识符改名之后，上面可能一个文件都扫不到、
	// 一个赋值都不匹配，于是闸门静默全绿——比没有闸门更糟。
	if files < 40 {
		t.Fatalf("只扫到 %d 个 .go 文件，目录结构或遍历根已变", files)
	}
	if assignments < 30 {
		t.Fatalf("只匹配到 %d 处文字墨色赋值，正则或标识符命名已变", assignments)
	}
}
