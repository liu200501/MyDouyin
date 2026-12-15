package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *app) openVideoFilter() {
	a.videoFilterOpen = true
	a.videoFilterEdit = -1
	a.videoFilterErr = ""
}

func (a *app) newVideoFilterRule() {
	a.videoFilterDraft = videoFilterRule{
		Enable: true,
		Scope:  videoFilterScopeAll,
		Field:  videoFilterFieldDesc,
		Op:     videoFilterOpContains,
	}
	a.videoFilterEdit = -2
	a.videoFilterErr = ""
}

func (a *app) editVideoFilterRule(i int) {
	if i < 0 || i >= len(a.videoFilterRules) {
		return
	}
	a.videoFilterDraft = a.videoFilterRules[i]
	a.videoFilterEdit = i
	a.videoFilterErr = ""
}

func (a *app) saveVideoFilterRule() {
	rule := a.videoFilterDraft
	rule.Name = strings.TrimSpace(rule.Name)
	rule.Scope = strings.TrimSpace(rule.Scope)
	if rule.Scope == "" {
		rule.Scope = videoFilterScopeAll
	}
	rule.Value = strings.TrimSpace(rule.Value)
	rule.Remarks = strings.TrimSpace(rule.Remarks)
	if errText := videoFilterRuleError(rule); errText != "" {
		a.videoFilterErr = errText
		return
	}
	if a.videoFilterEdit >= 0 && a.videoFilterEdit < len(a.videoFilterRules) {
		a.videoFilterRules[a.videoFilterEdit] = rule
	} else {
		a.videoFilterRules = append(a.videoFilterRules, rule)
	}
	a.videoFilterEdit = -1
	a.videoFilterErr = ""
	a.videoFilterChanged()
	a.toast = "已保存视频过滤规则"
}

func (a *app) deleteVideoFilterRule(i int) {
	if i < 0 || i >= len(a.videoFilterRules) {
		return
	}
	a.videoFilterRules = append(a.videoFilterRules[:i], a.videoFilterRules[i+1:]...)
	a.videoFilterChanged()
	a.toast = "已删除视频过滤规则"
}

func (a *app) videoFilterDialog(c *ui.Context) {
	if !a.videoFilterOpen {
		return
	}
	w, h := c.Size()
	ui.DialogBase(c.Key("video-filter"), &a.videoFilterOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.5))
		panel.Width(min(float32(640), w-32)).MaxHeight(min(float32(640), h-32)).Padding(18, 20).Gap(10).Radius(16).
			AlignItems(ui.Stretch).Background(pal.popover).Border(1, pal.popoverBd).
			Shadow(0, 18, 44, -10, pal.cardShadow).Label(tl("视频过滤"))
		ui.Row(c.Key("vf-head")).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("视频过滤")).FontSize(16).FontWeight(700).TextColor(pal.strong).Grow(1)
			enabled := a.videoFilterOn
			if ui.Switch(c.Key("vf-master"), &enabled).Label(tl("启用视频过滤")).Changed() {
				a.setVideoFilterOn(enabled)
			}
			if iconButton(c.Key("vf-close"), iconClose, 16, pal.muted, "关闭").Clicked() {
				a.videoFilterOpen = false
			}
		})
		ui.Box(c).Height(1).Background(pal.hairline)
		ui.Scroll(c.Key("vf-scroll")).Grow(1).MinHeight(0).Children(func() {
			if a.videoFilterEdit != -1 {
				a.videoFilterForm(c)
				return
			}
			a.videoFilterList(c)
		})
	})
}

func (a *app) videoFilterList(c *ui.Context) {
	ui.Row(c.Key("vf-toolbar")).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl(fmt.Sprintf("共 %d 条规则", len(a.videoFilterRules)))).FontSize(12).TextColor(pal.muted).Grow(1)
		if ui.Button(c.Key("vf-add"), tl("添加规则")).Clicked() {
			a.newVideoFilterRule()
		}
	})
	if len(a.videoFilterRules) == 0 {
		ui.Text(c, tl("还没有视频过滤规则")).FontSize(12.5).TextColor(pal.muted).Margin(8, 4, 8, 4)
	} else {
		deleteAt := -1
		for i := 0; i < len(a.videoFilterRules); i++ {
			if a.videoFilterRuleRow(c, i) {
				deleteAt = i
				break
			}
		}
		if deleteAt >= 0 {
			a.deleteVideoFilterRule(deleteAt)
		}
	}
	ui.Text(c, tl("规则会立即从当前列表移除命中的视频；删除或关闭规则后需要重新打开列表才会恢复")).FontSize(11).TextColor(pal.faint).Margin(6, 4, 2, 2)
}

func (a *app) videoFilterRuleRow(c *ui.Context, i int) bool {
	rule := a.videoFilterRules[i]
	deleted := false
	ui.Column(c.Key(fmt.Sprintf("vf-rule-%d", i))).Padding(10, 12).Radius(10).Gap(7).
		Background(pal.raised).Border(1, pal.cardBorder).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			enabled := rule.Enable
			if ui.Switch(c.Key(fmt.Sprintf("vf-rule-enable-%d", i)), &enabled).Label(tl("启用规则")).Changed() {
				a.videoFilterRules[i].Enable = enabled
				a.videoFilterChanged()
			}
			ui.Column(c).Gap(2).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				ui.Text(c, rawStr(rule.Name)).FontSize(13).FontWeight(600).TextColor(pal.text).MaxLines(1)
				ui.Text(c, tl(videoFilterRuleSummary(rule))).FontSize(11.5).TextColor(pal.muted).MaxLines(2)
			})
			if ui.Button(c.Key(fmt.Sprintf("vf-rule-edit-%d", i)), tl("编辑")).Clicked() {
				a.editVideoFilterRule(i)
			}
			if ui.Button(c.Key(fmt.Sprintf("vf-rule-delete-%d", i)), tl("删除")).Clicked() {
				deleted = true
			}
		})
	})
	return deleted
}

func (a *app) videoFilterForm(c *ui.Context) {
	rule := &a.videoFilterDraft
	ui.Row(c.Key("vf-form-head")).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl(onOff(a.videoFilterEdit >= 0, "编辑视频过滤规则", "添加视频过滤规则"))).FontSize(14).FontWeight(600).TextColor(pal.strong).Grow(1)
		if ui.Button(c.Key("vf-form-cancel"), tl("取消")).Clicked() {
			a.videoFilterEdit = -1
			a.videoFilterErr = ""
		}
	})

	ui.Row(c.Key("vf-form-name-row")).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl("规则名称")).FontSize(12).TextColor(pal.muted).Width(70)
		ui.TextInputBase(c.Key("vf-form-name"), &rule.Name).Bind(&a.videoFilterNameBox).Grow(1).
			Placeholder(tl("例如：不想看的作者")).FontSize(12.5).Label(tl("规则名称"))
	})

	ui.Row(c.Key("vf-form-scope-row")).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl("作用范围")).FontSize(12).TextColor(pal.muted).Width(70)
		labels := make([]string, len(videoFilterScopeOptions))
		for i, opt := range videoFilterScopeOptions {
			labels[i] = opt.label
		}
		scopeLabel := videoFilterOptionLabel(videoFilterScopeOptions, rule.Scope)
		if trSelect(c.Key("vf-form-scope"), &scopeLabel, labels).Width(150).Label(tl("作用范围")).Changed() {
			for _, opt := range videoFilterScopeOptions {
				if opt.label == scopeLabel {
					rule.Scope = opt.value
					break
				}
			}
		}
	})

	ui.Row(c.Key("vf-form-field-row")).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl("字段")).FontSize(12).TextColor(pal.muted).Width(70)
		fieldLabels := make([]string, len(videoFilterFieldOptions))
		for i, opt := range videoFilterFieldOptions {
			fieldLabels[i] = opt.label
		}
		fieldLabel := videoFilterFieldLabel(rule.Field)
		if trSelect(c.Key("vf-form-field"), &fieldLabel, fieldLabels).Width(150).Label(tl("字段")).Changed() {
			for _, opt := range videoFilterFieldOptions {
				if opt.label == fieldLabel {
					rule.Field = opt.value
					rule.Op = videoFilterDefaultOp(rule.Field)
					rule.Value = ""
					if videoFilterKind(rule.Field) == "bool" {
						rule.Value = "false"
					}
					break
				}
			}
		}
		ui.Text(c, tl("条件")).FontSize(12).TextColor(pal.muted).Width(44)
		ops := videoFilterOpsFor(rule.Field)
		opLabels := make([]string, len(ops))
		for i, opt := range ops {
			opLabels[i] = opt.label
		}
		opLabel := videoFilterOpLabel(rule.Op)
		if trSelect(c.Key("vf-form-op"), &opLabel, opLabels).Width(110).Label(tl("条件")).Changed() {
			for _, opt := range ops {
				if opt.label == opLabel {
					rule.Op = opt.value
					break
				}
			}
		}
	})

	if videoFilterKind(rule.Field) == "bool" {
		ui.Row(c.Key("vf-form-value-row")).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("值")).FontSize(12).TextColor(pal.muted).Width(70)
			yes, no := tl("是"), tl("否")
			value := onOff(rule.Value == "true", yes, no)
			if trSelect(c.Key("vf-form-bool"), &value, []string{yes, no}).Width(100).Label(tl("值")).Changed() {
				rule.Value = onOff(value == yes, "true", "false")
			}
		})
	} else {
		ui.Row(c.Key("vf-form-value-row2")).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("值")).FontSize(12).TextColor(pal.muted).Width(70)
			placeholder := "关键词或正则"
			if videoFilterKind(rule.Field) == "number" {
				placeholder = "数字，例如 10000"
			}
			ui.TextInputBase(c.Key("vf-form-value"), &rule.Value).Bind(&a.videoFilterValueBox).Grow(1).
				Placeholder(tl(placeholder)).FontSize(12.5).Label(tl("值"))
		})
	}

	ui.Row(c.Key("vf-form-remarks-row")).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl("备注")).FontSize(12).TextColor(pal.muted).Width(70)
		ui.TextInputBase(c.Key("vf-form-remarks"), &rule.Remarks).Bind(&a.videoFilterRemarksBox).Grow(1).
			Placeholder(tl("可选")).FontSize(12.5).Label(tl("备注"))
	})

	if a.videoFilterErr != "" {
		ui.Text(c, tl(a.videoFilterErr)).FontSize(11.5).TextColor(ui.Hex("#d9534f"))
	}
	ui.Row(c.Key("vf-form-actions")).Gap(8).Justify(ui.End).Children(func() {
		if ui.Button(c.Key("vf-form-cancel2"), tl("取消")).Clicked() {
			a.videoFilterEdit = -1
			a.videoFilterErr = ""
		}
		if ui.Button(c.Key("vf-form-save"), tl("保存")).Clicked() {
			a.saveVideoFilterRule()
		}
	})
}
