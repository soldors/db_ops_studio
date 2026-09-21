// Package version stores the application delivery version in one place.
package version

// Current is the visible application version for this delivery build.
// 后缀 -ui 标记这是 UI 重构副本，与冻结的发布基线（20260903a）区分；
// 副本回并基线时改回基线号并递增日期后缀。
const Current = "20260903a-ui"
