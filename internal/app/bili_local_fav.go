package app

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// localBiliOpenFavDialog opens the favorite-folder chooser for a local video
// in MyBiLocal, using the active local data source.
func (a *app) localBiliOpenFavDialog(bp *biliPlayer) {
	if bp == nil || bp.localKey == "" {
		return
	}
	u := a.localState()
	u.biliFavOpen = true
	u.biliFavKey = bp.localKey
	u.biliFavNew = false
	u.biliFavDraft = ""
	a.localBiliRefreshFavChoices()
}

func (a *app) localBiliRefreshFavChoices() {
	u := a.localState()
	folders := a.localBiliFavFolders()
	st := a.localBiliStat(u.biliFavKey)
	chosen := slices.Clone(st.Folders)
	if st.Saved && len(chosen) == 0 {
		chosen = []string{localDefaultFavFolder}
	}
	u.biliFavChoices = make([]localFavChoice, 0, len(folders))
	for _, f := range folders {
		u.biliFavChoices = append(u.biliFavChoices, localFavChoice{
			folder: f, checked: slices.Contains(chosen, f.ID),
		})
	}
}

func (a *app) localBiliSaveFavDialog() {
	u := a.localState()
	key := u.biliFavKey
	if key == "" {
		u.biliFavOpen = false
		return
	}
	var ids []string
	for _, ch := range u.biliFavChoices {
		if ch.checked {
			ids = append(ids, ch.folder.ID)
		}
	}
	st := a.localBiliStat(key)
	was := st.Saved
	st.Folders = slices.Clone(ids)
	st.Saved = len(ids) > 0
	a.localBiliSetStat(key, st)
	if b := a.ensureBili(); b != nil && b.player != nil && b.player.localKey == key {
		a.biliLocalSyncPlayer(b.player, st)
	}
	u.biliFavOpen = false
	a.localBiliInvalidateLists()
	switch {
	case !was && st.Saved:
		a.toast = "已添加到收藏夹"
	case was && !st.Saved:
		a.toast = "已取消收藏"
	default:
		a.toast = "收藏夹已更新"
	}
	a.redraw()
}

func (a *app) biliLocalFavDialog(c *ui.Context) {
	u := a.localState()
	if !u.biliFavOpen {
		return
	}
	ui.DialogBase(c.Key("bili-local-fav"), &u.biliFavOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.5))
		panel.Width(340).MaxHeight(440).Padding(18, 20).Gap(12).Radius(16).
			AlignItems(ui.Stretch).Background(pal.popover).Border(1, pal.popoverBd).
			Shadow(0, 18, 44, -10, pal.cardShadow).Label(tl("添加到收藏夹"))
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("添加到收藏夹")).FontSize(15).FontWeight(700).TextColor(pal.strong).Grow(1)
			if iconButton(c.Key("bili-local-fav-close"), iconClose, 16, pal.muted, "关闭").Clicked() {
				u.biliFavOpen = false
			}
		})
		ui.Box(c).Height(1).Background(pal.hairline)

		ui.Scroll(c.Key("bili-local-fav-list")).MaxHeight(260).Gap(6).Children(func() {
			for i := range u.biliFavChoices {
				ch := &u.biliFavChoices[i]
				sel := ch.checked
				row := ui.ButtonBase(c.Key("blfav-opt:"+ch.folder.ID)).Row().FillWidth().Padding(9, 10).Gap(10).Radius(8).
					AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(tl(ch.folder.Name))
				if sel {
					row.Background(pal.accent.Alpha(0.12)).Border(1, pal.accent.Alpha(0.4))
				} else if row.Hovered() {
					row.Background(pal.hover).Border(1, pal.hairline)
				} else {
					row.Background(pal.pillBg).Border(1, pal.hairline)
				}
				row.Children(func() {
					ui.Box(c).Size(16, 16).Radius(4).Center().
						Background(onOff(sel, pal.accent, ui.Transparent)).
						Border(1, onOff(sel, pal.accent, pal.faint)).Children(func() {
						if sel {
							ui.Icon(c, iconCheck).Size(11, 11).TextColor(white)
						}
					})
					ui.Text(c, tl(ch.folder.Name)).FontSize(13).FontWeight(onOff(sel, 600, 400)).TextColor(pal.text).SingleLine().Grow(1).Shrink(1).MinWidth(0)
					ui.Text(c, strconv.Itoa(len(a.localBiliFolderVideos(ch.folder.ID)))).FontSize(11.5).TextColor(pal.faint).SingleLine()
				})
				if row.Clicked() {
					ch.checked = !ch.checked
				}
			}
		})

		if u.biliFavNew {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c.Key("blfav-new-name"), &u.biliFavDraft).Grow(1).Height(32).
					Placeholder(tl("收藏夹名称")).Label(tl("收藏夹名称"))
				if ui.Button(c.Key("blfav-new-ok"), tl("新建")).Disabled(strings.TrimSpace(u.biliFavDraft) == "").Clicked() {
					if id := a.localBiliAddFavFolder(u.biliFavDraft); id != "" {
						name := strings.TrimSpace(u.biliFavDraft)
						found := false
						for i := range u.biliFavChoices {
							if u.biliFavChoices[i].folder.ID == id {
								u.biliFavChoices[i].checked = true
								found = true
								break
							}
						}
						if !found {
							u.biliFavChoices = append(u.biliFavChoices, localFavChoice{
								folder: localFavFolder{ID: id, Name: name}, checked: true,
							})
						}
						u.biliFavDraft, u.biliFavNew = "", false
					}
				}
			})
		} else if menuItem(c, iconPlus, "新建收藏夹").Clicked() {
			u.biliFavNew, u.biliFavDraft = true, ""
		}

		ui.Row(c).Gap(8).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			if ui.Button(c.Key("bili-local-fav-cancel"), tl("取消")).Clicked() {
				u.biliFavOpen = false
			}
			if ui.Button(c.Key("bili-local-fav-save"), tl("保存")).Clicked() {
				a.localBiliSaveFavDialog()
			}
		})
	})
}
