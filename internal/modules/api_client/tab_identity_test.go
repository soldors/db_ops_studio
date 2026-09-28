package api_client

import (
	"context"
	"strconv"
	"testing"
)

// 请求页签的定位键只有 ID：closeTab/switchTab 按 ID 取第一个匹配，tabChips 是一张
// 以 ID 为键的表。粗时钟下（本机实测连续 time.Now().UnixNano() 同值）连点「+」会造出
// 同 ID 的两页——关掉的是另一页，胶囊还会互相顶掉。这一组用例照 sql_query 里
// pageIDSeq 那条先例（§6.20.3）钉住它。

func TestAddTabIDsStayUniqueWithinATick(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	defer v.Shutdown(context.Background())

	const pages = 9 // NewView 自带一页，再点 8 次「+」
	for i := 0; i < pages-1; i++ {
		v.addTab()
	}
	if len(v.requestTabs) != pages {
		t.Fatalf("加了 %d 次后实有 %d 页", pages-1, len(v.requestTabs))
	}
	seen := make(map[string]int, pages)
	for i, page := range v.requestTabs {
		if page.ID == "" {
			t.Fatalf("第 %d 页 ID 为空", i)
		}
		if dup, ok := seen[page.ID]; ok {
			t.Fatalf("第 %d 页与第 %d 页同 ID（%s）：closeTab 会关掉先看到的那一页", i, dup, page.ID)
		}
		seen[page.ID] = i
	}
	// 后果层断言：胶囊表以 ID 为键，两页同 ID 时在 map 里顶掉彼此，
	// 于是屏上少一颗胶囊而页签还在——这比「ID 撞了」更早被用户看见。
	if len(v.tabChips) != pages {
		t.Fatalf("页签胶囊 %d 颗而实有 %d 页：同 ID 的两页互相顶掉了", len(v.tabChips), pages)
	}
}

// TestCloseTabRemovesExactlyTheChosenPage 正对照：三页各不同 ID 时，关中间那页
// 必须只带走中间那页，剩下的顺序与活动页都对得上。
func TestCloseTabRemovesExactlyTheChosenPage(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	defer v.Shutdown(context.Background())
	v.addTab()
	v.addTab()
	if len(v.requestTabs) != 3 {
		t.Fatalf("页数 = %d", len(v.requestTabs))
	}
	for i, page := range v.requestTabs {
		page.URL.SetText("u" + strconv.Itoa(i))
	}
	ids := []string{v.requestTabs[0].ID, v.requestTabs[1].ID, v.requestTabs[2].ID}

	v.active = 1
	v.closeTab(ids[1])

	if len(v.requestTabs) != 2 {
		t.Fatalf("关一页后剩 %d 页", len(v.requestTabs))
	}
	if v.requestTabs[0].ID != ids[0] || v.requestTabs[1].ID != ids[2] {
		t.Fatalf("剩下的两页不对: %+v", v.requestTabs)
	}
	if got := v.requestTabs[0].URL.Text(); got != "u0" {
		t.Fatalf("第一页的 URL 串了: %q", got)
	}
	if _, ok := v.tabChips[ids[1]]; ok {
		t.Fatal("被关掉那页的胶囊还挂在表上")
	}
	if v.active != 1 {
		t.Fatalf("活动页下标 = %d，期望仍指第 2 格（原第三页 u2）", v.active)
	}
}
