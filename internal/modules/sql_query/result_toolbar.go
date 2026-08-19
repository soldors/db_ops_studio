package sql_query

import (
	"sort"
	"strconv"
	"strings"

	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/theme"
)

func resultTitleFromSQL(sqlText string) string {
	upper := strings.ToUpper(sqlText)
	from := strings.Index(upper, " FROM ")
	if from < 0 {
		return "结果集"
	}
	tail := strings.TrimSpace(sqlText[from+6:])
	if tail == "" {
		return "结果集"
	}
	if fields := strings.Fields(tail); len(fields) > 0 {
		name := strings.Trim(fields[0], "[]\"`")
		return name
	}
	return "结果集"
}

func resultSortOptions(columns []ResultColumn) []string {
	options := []string{"默认排序"}
	for _, column := range columns {
		if column.Name != "" {
			options = append(options, column.Name)
		}
	}
	return options
}

func (v *View) changeResultPage(delta int) {
	page := v.currentPage()
	if page == nil || delta == 0 {
		return
	}
	rows := filteredResultRows(page)
	pageSize := resultPageSize(page, len(rows))
	if pageSize <= 0 {
		page.ResultPage = 0
		return
	}
	pageCount := (len(rows) + pageSize - 1) / pageSize
	page.ResultPage += delta
	if page.ResultPage < 0 {
		page.ResultPage = 0
	}
	if page.ResultPage >= pageCount {
		page.ResultPage = pageCount - 1
	}
}

func filteredResultRows(page *QueryPage) []components.Row {
	if page == nil {
		return nil
	}
	filter := strings.ToLower(strings.TrimSpace(page.ResultFilter.Editor.Text()))
	if filter == "" {
		return append([]components.Row(nil), page.AllRows...)
	}
	rows := make([]components.Row, 0, len(page.AllRows))
	for _, row := range page.AllRows {
		for _, cell := range row.Cells {
			if strings.Contains(strings.ToLower(cell), filter) {
				rows = append(rows, row)
				break
			}
		}
	}
	return rows
}

func resultPageSize(page *QueryPage, total int) int {
	if page == nil || page.ResultPageSize == nil {
		return total
	}
	option := page.ResultPageSize.Current()
	if option == "全部" || option == "" {
		return total
	}
	size, err := strconv.Atoi(option)
	if err != nil || size <= 0 {
		return total
	}
	return size
}

func (v *View) applyResultControls(page *QueryPage) (shown, total, pages int) {
	if page == nil || page.Grid == nil {
		return 0, 0, 0
	}
	rows := filteredResultRows(page)
	if page.ResultSort != nil && page.ResultSort.Selected > 0 {
		column := page.ResultSort.Selected - 1
		sort.SliceStable(rows, func(i, j int) bool {
			return strings.ToLower(rows[i].Cell(column+1)) < strings.ToLower(rows[j].Cell(column+1))
		})
	}
	total = len(rows)
	pageSize := resultPageSize(page, total)
	if pageSize <= 0 {
		page.Grid.Rows = nil
		page.ResultPage = 0
		return 0, total, 0
	}
	pages = (total + pageSize - 1) / pageSize
	if pages == 0 {
		page.ResultPage = 0
		page.Grid.Rows = nil
		return 0, total, 0
	}
	if page.ResultPage < 0 {
		page.ResultPage = 0
	}
	if page.ResultPage >= pages {
		page.ResultPage = pages - 1
	}
	start := page.ResultPage * pageSize
	end := start + pageSize
	if end > total {
		end = total
	}
	page.Grid.Rows = rows[start:end]
	return end - start, total, pages
}

func (v *View) layoutResultToolbar(gtx gio.Context, th *theme.Theme, page *QueryPage, shown, total, pages int) gio.Dimensions {
	return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							lbl := material.Body1(th.Theme, page.ResultTitle)
							lbl.Color = theme.ColorOnSurface
							lbl.TextSize = unit.Sp(10.5)
							lbl.MaxLines = 1
							return lbl.Layout(gtx)
						}),
						gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return page.ResultFilter.Layout(gtx, th) }),
					)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return page.ResultSort.Layout(gtx, th) }),
						gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return page.ResultPageSize.Layout(gtx, th) }),
						gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.resultRefresh.Layout(gtx, th) }),
						gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.resultPrev.Layout(gtx, th) }),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.resultNext.Layout(gtx, th) }),
						gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							text := "0/0"
							if pages > 0 {
								text = strconv.Itoa(page.ResultPage+1) + "/" + strconv.Itoa(pages)
							}
							lbl := material.Body1(th.Theme, text+" · "+strconv.Itoa(shown)+"/"+strconv.Itoa(total))
							lbl.Color = theme.ColorOutline
							lbl.TextSize = unit.Sp(10)
							return lbl.Layout(gtx)
						}),
					)
				}),
			)
		})
	})
}
