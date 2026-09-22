package version

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// semverRe 是 semver.org 官方正则的 Go 版。留全而不是只查「像不像 x.y.z」，因为
// `1.01.0`、`1.0.0-01` 这类带前导零的写法肉眼看不出问题，却会被任何按 SemVer
// 比较的工具判非法。
var semverRe = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)` +
	`(?:-(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*` +
	`)?(?:\+(?:[0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$`)

func TestCurrentIsSemVerWithCopyMarker(t *testing.T) {
	if !semverRe.MatchString(Current) {
		t.Fatalf("version.Current=%q 不是合法的 SemVer 2.0.0 版本号", Current)
	}
	// 副本必须带 build metadata：窗口标题是辨认「跑的是哪一份产物」的唯一入口，
	// 少了它，副本与冻结基线的产物在标题上完全同形。
	if !strings.Contains(Current, "+ui") {
		t.Fatalf("version.Current=%q 缺副本标记 +ui，会与冻结基线的产物同名", Current)
	}
	if strings.HasPrefix(Current, "0.") {
		t.Errorf("版本号仍是 0.x：基线追认为 1.0.0 之后不该回到 0 段")
	}
}

// TestDocRecordsCurrentVersion 把「文档跟着版本号一起改」变成一条会失败的检查：
// 第九节的产物表要写明当前这份号，漏改就红。
func TestDocRecordsCurrentVersion(t *testing.T) {
	const doc = `../../doc/DEVELOPMENT.md`
	raw, err := os.ReadFile(doc)
	if err != nil {
		t.Fatalf("read %s: %v", doc, err)
	}
	if !strings.Contains(string(raw), Current) {
		t.Errorf("doc/DEVELOPMENT.md 里找不到 %q：改版本号必须同步第九节产物表与第〇节的副本定位", Current)
	}
}
