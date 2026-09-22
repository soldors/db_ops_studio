package components

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 弹窗动作区的成对约定：取消/关闭一侧带 IconX，确认一侧带 IconCheck，动词只写在
// 弹窗标题里（「确认关闭查询页」+「确认」，不让标题和按钮各说一遍）。
// 扫源码而不是逐弹窗断言字段，是因为新弹窗不会登记在清单上，只有全量扫描拦得住。
var dialogButton = regexp.MustCompile(`NewButton\("([^"]+)", (icons\.Icon\w+|"")`)

func TestDialogButtonLabelsAndIconsFollowConvention(t *testing.T) {
	root := filepath.Join("..", "..")
	var matched int
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range dialogButton.FindAllStringSubmatch(string(raw), -1) {
			label, icon := m[1], m[2]
			if !isDialogActionLabel(label) {
				continue
			}
			matched++
			if icon == "" {
				t.Errorf("%s: NewButton(%q, \"\") 缺图标——取消/关闭用 icons.IconX，确认用 icons.IconCheck", path, label)
			}
			if strings.HasPrefix(label, "确认") && label != "确认" {
				t.Errorf("%s: NewButton(%q, ...) 应写成 \"确认\"，动词交给弹窗标题", path, label)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	// 断言扫到了东西：正则或目录结构一动就哑掉的闸门，比没有闸门更糟。
	if matched < 10 {
		t.Fatalf("只匹配到 %d 个弹窗按钮，源码结构或正则已变", matched)
	}
}

// isDialogActionLabel 只认弹窗动作区会出现的那几个词。「取消执行」这类带宾语的
// 词不在名单里——它是停止动作，用什么图标由所在模块决定。
func isDialogActionLabel(label string) bool {
	switch label {
	case "取消", "关闭", "确认", "应用", "保存":
		return true
	}
	return false
}
