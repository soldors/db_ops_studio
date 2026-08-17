package ssh_terminal

import (
	"image/color"

	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

type terminalLine struct {
	text string
	col  color.NRGBA
}

// View 是模块 5 的 Gio 视图，布局对标 /doc/index.html 的 tab-ssh。
type View struct {
	Host     *components.SelectBox
	NodeChip *components.Chip
	SFTP     *components.Button
	Scripts  *components.Button

	MacroTop  *components.Chip
	MacroDF   *components.Chip
	MacroFree *components.Chip
	MacroTail *components.Chip

	SFTPOpen bool

	lines []terminalLine
}

// NewView 创建带原型示例数据的模块视图。
func NewView() *View {
	v := &View{
		Host: components.NewSelectBox([]string{
			"生产-Node01 (root@10.0.0.12)",
			"跳板机-Bastion (admin@10.0.0.2)",
		}, icons.IconServer),
		NodeChip: components.NewChip("Node01", icons.IconX),
		SFTP:     components.NewButton("SFTP 树", icons.IconFolder, components.ButtonTonal),
		Scripts:  components.NewButton("快捷脚本", icons.IconZap, components.ButtonTonal),

		MacroTop:  components.NewChip("top", ""),
		MacroDF:   components.NewChip("df -h", ""),
		MacroFree: components.NewChip("free -m", ""),
		MacroTail: components.NewChip("tail -f", ""),
	}
	v.Host.Highlight = true
	v.NodeChip.Selected = true
	v.SFTP.OnClick = func() { v.SFTPOpen = !v.SFTPOpen }

	v.lines = []terminalLine{
		{"Last login: Sun Aug 16 00:20:14 2026 from 192.168.1.50", color.NRGBA{R: 0x6C, G: 0x70, B: 0x86, A: 0xFF}},
		{"[root@prod-cluster-01 ~]# systemctl status db_tracker.service", theme.ColorOnSurface},
		{"● db_tracker.service - Realtime SQL Profiler Agent (Pure Go)", color.NRGBA{R: 0xCD, G: 0xD6, B: 0xF4, A: 0xFF}},
		{"   Loaded: loaded (/etc/systemd/system/db_tracker.service; enabled)", color.NRGBA{R: 0xCD, G: 0xD6, B: 0xF4, A: 0xFF}},
		{"   Active: active (running) since Sun 2026-08-16 00:00:00 CST; 30min ago", color.NRGBA{R: 0xA6, G: 0xE3, B: 0xA1, A: 0xFF}},
		{"[root@prod-cluster-01 ~]# _", theme.ColorOnSurface},
	}
	return v
}

func (v *View) syncProfiles() {
	v.Host.Options = config.ProfileNames(config.ProfilesByType(config.ProfileSSH))
	if v.Host.Selected >= len(v.Host.Options) {
		v.Host.Selected = 0
	}
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.syncProfiles()
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutBody(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutMacros(gtx, th) }),
	)
}

func (v *View) layoutToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					v.Host.Width = unit.Dp(240)
					return v.Host.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.NodeChip.Layout(gtx, th) }),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.SFTP.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Scripts.Layout(gtx, th) }),
			)
		}),
	)
}

func (v *View) layoutBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	children := []gio.FlexChild{
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutTerminal(gtx, th) }),
	}
	if v.SFTPOpen {
		children = append(children,
			gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSFTPDrawer(gtx, th) }),
		)
	}
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, children...)
}

func (v *View) layoutTerminal(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, color.NRGBA{R: 0x0A, G: 0x09, B: 0x0D, A: 0xFF}, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(14), Right: unit.Dp(14), Top: unit.Dp(14), Bottom: unit.Dp(14)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx, v.terminalChildren(th)...)
		})
	})
}

func (v *View) terminalChildren(th *theme.Theme) []gio.FlexChild {
	children := make([]gio.FlexChild, 0, len(v.lines))
	for _, line := range v.lines {
		line := line
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, line.text)
			lbl.Color = line.col
			lbl.TextSize = unit.Sp(13)
			return lbl.Layout(gtx)
		}))
	}
	return children
}

func (v *View) layoutSFTPDrawer(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(320)
	gtx.Constraints.Max.X = gtx.Constraints.Min.X
	return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								lbl := material.Body1(th.Theme, "SFTP /home/ops")
								lbl.Color = theme.ColorOnSurface
								lbl.TextSize = unit.Sp(12)
								return lbl.Layout(gtx)
							}),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								lbl := material.Body1(th.Theme, "⤢ 展开大视图")
								lbl.Color = theme.ColorPrimary
								lbl.TextSize = unit.Sp(11)
								return lbl.Layout(gtx)
							}),
						)
					})
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpRow(gtx, th, icons.IconFolder, "logs/", true) }),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpRow(gtx, th, icons.IconFolder, "scripts/", true) }),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpRow(gtx, th, icons.IconFile, "app.config", false) }),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.sftpRow(gtx, th, icons.IconFile, "db_tracker.service", false)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.sftpRow(gtx, th, icons.IconFile, "deploy_20260816.tar.gz", false)
					}),
				)
			}),
		)
	})
}

func (v *View) sftpRow(gtx gio.Context, th *theme.Theme, icon, name string, dir bool) gio.Dimensions {
	return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.IconText(gtx, th, icon, unit.Dp(14), theme.ColorOnSurfaceVariant, name, unit.Sp(11.5), theme.ColorOnSurfaceVariant, unit.Dp(8))
	})
}

func (v *View) layoutMacros(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "快捷执行:")
			lbl.Color = theme.ColorOutline
			lbl.TextSize = unit.Sp(11)
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.MacroTop.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.MacroDF.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.MacroFree.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.MacroTail.Layout(gtx, th) }),
	)
}
