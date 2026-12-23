package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *app) openLocalOLDialog() {
	l := &a.lv
	l.ol = localOLDialog{open: true}
}

func (a *app) editLocalOL(o localOpenList) {
	l := &a.lv
	l.ol = localOLDialog{open: true, editID: o.ID, name: o.Name, url: o.BaseURL,
		user: o.Username, pass: o.Password, token: o.Token, root: o.RootPath}
}

func (a *app) localOLFormSave() {
	l := &a.lv
	url := strings.TrimSpace(l.ol.url)
	if url == "" {
		l.ol.msg = "请填写 OpenList 地址"
		return
	}
	if !strings.Contains(url, "://") {
		url = "http://" + url
	}
	item := localOpenList{
		ID: l.ol.editID, Name: strings.TrimSpace(l.ol.name), BaseURL: url,
		Username: strings.TrimSpace(l.ol.user), Password: l.ol.pass,
		Token: strings.TrimSpace(l.ol.token), RootPath: strings.TrimSpace(l.ol.root),
	}
	if item.ID == "" {
		item.ID = newLocalOpenListID()
	}
	found := false
	for i := range l.openLists {
		if l.openLists[i].ID == item.ID {
			l.openLists[i] = item
			found = true
			break
		}
	}
	if !found {
		l.openLists = append(l.openLists, item)
	}
	l.saveOpenLists()
	l.ol.msg = "已保存，正在重新读取"
	a.refreshLocalFollowing()
}

func (a *app) localOLTest() {
	l := &a.lv
	if l.ol.testing {
		return
	}
	url := strings.TrimSpace(l.ol.url)
	if url == "" {
		l.ol.msg = "请填写 OpenList 地址"
		return
	}
	if !strings.Contains(url, "://") {
		url = "http://" + url
	}
	item := localOpenList{
		ID: l.ol.editID, Name: strings.TrimSpace(l.ol.name), BaseURL: url,
		Username: strings.TrimSpace(l.ol.user), Password: l.ol.pass,
		Token: strings.TrimSpace(l.ol.token), RootPath: strings.TrimSpace(l.ol.root),
	}
	l.ol.testing = true
	l.ol.msg = "正在测试连接…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		entries, err := a.localOpenListSvc().BrowseRemote(ctx, item.remoteLibrary(), "")
		a.post(func() {
			l.ol.testing = false
			if err != nil {
				l.ol.msg = "连接失败：" + err.Error()
				return
			}
			l.ol.msg = fmt.Sprintf("连接成功，根目录 %d 项", len(entries))
		})
	}()
}

func (a *app) localOLDelete(id string) {
	l := &a.lv
	l.openLists = slices.DeleteFunc(slices.Clone(l.openLists), func(o localOpenList) bool { return o.ID == id })
	if l.ol.editID == id {
		l.ol.editID = ""
	}
	l.saveOpenLists()
	l.ol.msg = "已移除，正在重新读取"
	a.refreshLocalFollowing()
}

func (a *app) localOLRefresh() {
	l := &a.lv
	l.ol.msg = "正在刷新本地与 OpenList…"
	a.refreshLocalFollowing()
}

func (a *app) localOpenListDialog(c *ui.Context) {
	l := &a.lv
	if !l.ol.open {
		return
	}
	w, h := c.Size()
	ui.DialogBase(c.Key("local-openlist"), &l.ol.open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.5))
		panel.Width(min(560, w-32)).MaxHeight(h - 32).Radius(16).Padding(20).Gap(10).
			Background(pal.popover).Label(tl("管理文件夹"))
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("管理文件夹")).FontSize(17).FontWeight(700).TextColor(pal.strong).Grow(1)
			if iconButton(c.Key("local-ol-close"), iconClose, 16, pal.muted, "关闭").Clicked() {
				l.ol.open = false
			}
		})
		ui.Text(c, tl("管理本地文件夹与 OpenList 根路径，独立于 MyTV")).FontSize(12.5).TextColor(pal.muted)
		body := ui.Scroll(c.Key("local-ol-body")).Shrink(1).MinHeight(0).Gap(10)
		body.Children(func() {
			ui.Row(c.Key("local-ol-local-title")).AlignItems(ui.Center).Margin(6, 0, 0, 0).Children(func() {
				ui.Text(c, tl("本地文件夹")).FontSize(13).FontWeight(700).TextColor(pal.strong).Grow(1)
				if ui.Button(c.Key("local-ol-add-dir"), tl("添加本地文件夹")).Disabled(l.picking).Clicked() {
					a.pickLocalFolders()
				}
			})
			for _, dir := range slices.Clone(l.store.Folders) {
				dir := dir
				ui.Row(c.Key("local-ol-dir:" + dir)).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconFolder).Size(16, 16).TextColor(pal.muted)
					ui.Text(c, tl(dir)).FontSize(12.5).TextColor(pal.text).Grow(1).Shrink(1).MinWidth(0).SingleLine()
					if ui.Button(c.Key("local-ol-dir-del:" + dir), tl("移除")).Clicked() {
						a.removeLocalFolder(dir)
					}
				})
			}
			ui.Box(c).Height(1).Background(pal.hairline).Margin(4, 0, 0, 0)
			ui.Row(c.Key("local-ol-ol-title")).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tl("OpenList")).FontSize(13).FontWeight(700).TextColor(pal.strong).Grow(1)
			})
			if len(l.openLists) == 0 {
				ui.Text(c, tl("还没有 OpenList，在下面填写地址后保存")).FontSize(12.5).TextColor(pal.faint)
			}
			for _, o := range slices.Clone(l.openLists) {
				o := o
				ui.Row(c.Key("local-ol-item:" + o.ID)).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
						ui.Text(c, tl(o.displayName())).FontSize(13.5).FontWeight(600).TextColor(pal.text).SingleLine()
						ui.Text(c, tl(o.BaseURL)).FontSize(11.5).TextColor(pal.faint).SingleLine()
					})
					if ui.Button(c.Key("local-ol-edit:"+o.ID), tl("编辑")).Clicked() {
						a.editLocalOL(o)
					}
					if ui.Button(c.Key("local-ol-del:"+o.ID), tl("移除")).Clicked() {
						a.localOLDelete(o.ID)
					}
				})
			}
			a.localOLFields(c)
		})
		if l.ol.msg != "" {
			ui.Text(c, tl(l.ol.msg)).FontSize(12.5).TextColor(pal.muted).MaxLines(2)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Margin(6, 0, 0, 0).Children(func() {
			if ui.Button(c.Key("local-ol-refresh"), tl("刷新")).Clicked() {
				a.localOLRefresh()
			}
			if ui.Button(c.Key("local-ol-test"), tl("测试连接")).Disabled(l.ol.testing).Clicked() {
				a.localOLTest()
			}
			if ui.Button(c.Key("local-ol-new"), tl("新建")).Clicked() {
				l.ol = localOLDialog{open: true, msg: "填写新的 OpenList 连接"}
			}
			if ui.Button(c.Key("local-ol-save"), tl("保存")).Clicked() {
				a.localOLFormSave()
			}
		})
	})
}

func (a *app) localOLFields(c *ui.Context) {
	l := &a.lv
	title := "新建 OpenList"
	if l.ol.editID != "" {
		title = "编辑 OpenList"
	}
	ui.Row(c).AlignItems(ui.Center).Margin(6, 0, 0, 0).Children(func() {
		ui.Text(c, tl(title)).FontSize(13).FontWeight(700).TextColor(pal.strong)
	})
	field := func(key, label string, text *string) {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl(label)).FontSize(12.5).TextColor(pal.muted).Width(70)
			ui.TextInput(c.Key(key), text).Grow(1).Height(32).Placeholder(tl(label)).Label(tl(label))
		})
	}
	field("local-ol-name", "名称", &l.ol.name)
	field("local-ol-url", "OpenList 地址", &l.ol.url)
	field("local-ol-user", "用户名", &l.ol.user)
	field("local-ol-pass", "密码", &l.ol.pass)
	field("local-ol-token", "Token", &l.ol.token)
	field("local-ol-root", "根路径", &l.ol.root)
}
