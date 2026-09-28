// Package version stores the application delivery version in one place.
package version

// Current is the visible application version for this delivery build.
//
// 语义化版本（SemVer 2.0.0）：MAJOR 不兼容 / MINOR 向后兼容的新功能 / PATCH 只修 bug。
// 每次产出可交付构建（`bash build.sh` 刷新 bin/）都必须递增其中一档，规则见
// doc/DEVELOPMENT.md 的 8.4。
//
// `+ui` 是 SemVer 的 build metadata：它不参与版本优先级比较，专门用来标「这是 UI 重构
// 副本这条产物线」，与冻结的发布基线区分开（基线的日期标记 20260903a 追认为 1.0.0）。
// 用 `-ui` 是错的——那是 prerelease（预发布候选）语义，而副本是一条长期并行的产品线。
const Current = "1.20.0+ui"
