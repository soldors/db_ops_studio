package api_client

import (
	"image/color"

	"gioui.org/font"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// View 是模块 4 的 Gio 视图，布局对标 /doc/index.html 的 tab-api。
type View struct {
	Env    *components.SelectBox
	Method *components.SelectBox
	URL    components.TextField
	Send   *components.Button

	BodyTab    *components.Chip
	HeadersTab *components.Chip
	ParamsTab  *components.Chip
	AuthTab    *components.Chip

	urlEditor widget.Editor
}

// NewView 创建带原型示例数据的模块视图。
func NewView() *View {
	v := &View{
		Env: components.NewSelectBox([]string{
			"PROD_GATEWAY (生产网关)",
			"TEST_ENV (测试集群)",
		}, icons.IconNetwork),
		Method: components.NewSelectBox([]string{"POST", "GET", "PUT", "DELETE"}, ""),
		URL:    components.TextField{Placeholder: "https://api.internal.corp/v2/auth/oauth/token"},
		Send:   components.NewButton("发送", icons.IconSend, components.ButtonFilled),

		BodyTab:    components.NewChip("Body (JSON)", ""),
		HeadersTab: components.NewChip("Headers (3)", ""),
		ParamsTab:  components.NewChip("Params", ""),
		AuthTab:    components.NewChip("Auth (Inherit)", ""),
	}
	v.Env.Highlight = true
	v.Method.Selected = 0
	v.BodyTab.Selected = true
	v.urlEditor = widget.Editor{SingleLine: true}
	v.urlEditor.SetText("https://api.internal.corp/v2/auth/oauth/token")
	return v
}

func (v *View) syncProfiles() {
	v.Env.Options = config.ProfileNames(config.ProfilesByType(config.ProfileAPI))
	if v.Env.Selected >= len(v.Env.Options) {
		v.Env.Selected = 0
	}
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.syncProfiles()
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutBody(gtx, th) }),
	)
}

func (v *View) layoutToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			v.Env.Width = unit.Dp(190)
			return v.Env.Layout(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			v.Method.Width = unit.Dp(90)
			return v.Method.Layout(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutURLField(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Send.Layout(gtx, th) }),
	)
}

func (v *View) layoutURLField(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(30)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	return components.Card(gtx, theme.ColorSurfaceContainerLow, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			ed := material.Editor(th.Theme, &v.urlEditor, "")
			ed.TextSize = unit.Sp(11.5)
			ed.Color = theme.ColorOnSurface
			return ed.Layout(gtx)
		})
	})
}

func (v *View) layoutBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Flexed(0.45, func(gtx gio.Context) gio.Dimensions { return v.layoutRequest(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout),
		gio.Flexed(0.55, func(gtx gio.Context) gio.Dimensions { return v.layoutResponse(gtx, th) }),
	)
}

func (v *View) layoutRequest(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.BodyTab.Layout(gtx, th) }),
							gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.HeadersTab.Layout(gtx, th) }),
							gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ParamsTab.Layout(gtx, th) }),
							gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.AuthTab.Layout(gtx, th) }),
						)
					})
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, color.NRGBA{R: 0x0D, G: 0x0C, B: 0x11, A: 0xFF}, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, `{
  "grant_type": "client_credentials",
  "client_id": "{{GLOBAL_CLIENT_ID}}",
  "client_secret": "{{GLOBAL_SECRET}}"
}`)
						lbl.Color = theme.ColorOnSurfaceVariant
						lbl.TextSize = unit.Sp(12)
						return lbl.Layout(gtx)
					})
				})
			}),
		)
	})
}

func (v *View) layoutResponse(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								lbl := material.Body1(th.Theme, "响应体 (Response)")
								lbl.Color = theme.ColorOnSurface
								lbl.TextSize = unit.Sp(12)
								lbl.Font.Weight = font.SemiBold
								return lbl.Layout(gtx)
							}),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
									gio.Rigid(func(gtx gio.Context) gio.Dimensions {
										return (components.Badge{Text: "200 OK", Kind: components.BadgeSuccess}).Layout(gtx, th)
									}),
									gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout),
									gio.Rigid(func(gtx gio.Context) gio.Dimensions {
										lbl := material.Body1(th.Theme, "耗时: 38ms")
										lbl.Color = theme.ColorOnSurfaceVariant
										lbl.TextSize = unit.Sp(11)
										return lbl.Layout(gtx)
									}),
									gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout),
									gio.Rigid(func(gtx gio.Context) gio.Dimensions {
										lbl := material.Body1(th.Theme, "大小: 1.2 KB")
										lbl.Color = theme.ColorOnSurfaceVariant
										lbl.TextSize = unit.Sp(11)
										return lbl.Layout(gtx)
									}),
								)
							}),
						)
					})
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, color.NRGBA{R: 0x0D, G: 0x0C, B: 0x11, A: 0xFF}, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, `{
  "code": 0,
  "message": "success",
  "data": {
    "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6...",
    "token_type": "Bearer",
    "expires_in": 7200
  }
}`)
						lbl.Color = theme.ColorOnSurfaceVariant
						lbl.TextSize = unit.Sp(12)
						return lbl.Layout(gtx)
					})
				})
			}),
		)
	})
}
