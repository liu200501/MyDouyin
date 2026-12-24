package app

import (
	"fmt"
	pathpkg "path"
	"path/filepath"
	"strings"

	"douyin/internal/dy"
	"github.com/egoist/mygo/ui"
)

type localCardInfo struct {
	key        string
	ext        string
	dir        string
	tint       string
	folder     bool
	remote     bool
	remoteLib  string
	remotePath string
}

func (a *app) localCardInfo(v dy.Video) localCardInfo {
	info := localCardInfo{key: localVideoPath(v), tint: localVideoPath(v)}
	info.ext = strings.ToUpper(strings.TrimPrefix(filepath.Ext(info.key), "."))
	if isLocalFolderID(v.ID) {
		info.folder = true
		info.ext = tl("文件夹")
		info.dir = tl("本地文件夹") + " · " + strings.TrimPrefix(v.ID, localFolderPrefix)
		info.tint = v.ID
		return info
	}
	if isOpenListLibID(v.ID) {
		info.folder = true
		info.ext = tl("网盘")
		info.dir = tl("OpenList 网盘")
		info.tint = v.ID
		return info
	}
	if isOpenListDirID(v.ID) {
		info.folder = true
		info.ext = tl("文件夹")
		info.dir = strings.TrimPrefix(v.ID, openListDirPrefix)
		info.tint = v.ID
		return info
	}
	if libID, remotePath, ok := parseOpenListVideoID(v.ID); ok {
		info.remote = true
		info.remoteLib, info.remotePath = libID, remotePath
		info.ext = strings.ToUpper(strings.TrimPrefix(pathpkg.Ext(remotePath), "."))
		info.dir = pathpkg.Dir(remotePath)
		if lib, ok := a.localOpenListByID(libID); ok {
			info.dir = lib.displayName() + " · " + info.dir
		}
		info.tint = libID + ":" + remotePath
		return info
	}
	info.dir = filepath.Base(filepath.Dir(info.key))
	return info
}

func (a *app) localMediaCard(c *ui.Context, p *page, i int, s *slot) ui.Element {
	info := a.localCardInfo(s.v)
	return a.drawLocalMediaCard(c, p, i, s, info)
}

func (a *app) localVideoLocation(v dy.Video) string {
	if libID, remotePath, ok := parseOpenListVideoID(v.ID); ok {
		dir := pathpkg.Dir(remotePath)
		if dir == "." || dir == "/" {
			dir = ""
		}
		name := libID
		if lib, ok := a.localOpenListByID(libID); ok {
			name = lib.displayName()
		}
		if dir != "" {
			return name + " · " + dir
		}
		return name
	}
	return filepath.Base(filepath.Dir(localVideoPath(v)))
}

func (a *app) localCardCover(c *ui.Context, hovered bool, s *slot, info localCardInfo) {
	tint := localTint(info.tint)
	ui.Box(c).AspectRatio(portraitCovers.ratio()).Radius(10).Clip().Gradient(tint[0], tint[1], 160).Children(func() {
		im := a.localImg
		if im == nil {
			im = a.img
		}
		if !info.folder && im != nil {
			var bmp *ui.Bitmap
			if info.remote {
				if s.v.Cover != "" {
					bmp = im.getKeyed(info.key, s.v.Cover, thumbEdge)
				}
			} else {
				bmp = im.getSized(localThumbURL(info.key), thumbEdge)
			}
			if bmp != nil {
				ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
			}
		}
		ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Children(func() {
			icon := iconPlay
			if info.folder {
				icon = iconFolder
			}
			ui.Icon(c, icon).Size(30, 30).TextColor(white).Opacity(onOff[float32](hovered, 0.95, 0.6))
		})
		ui.Text(c, tl(info.ext)).Absolute().Top(8).Left(10).
			FontSize(11).FontWeight(700).TextColor(ui.RGBA(255, 255, 255, 0.7))
		a.localCardFooter(c, s, info)
	})
}

func (a *app) localCardFooter(c *ui.Context, s *slot, info localCardInfo) {
	st := a.lv.store.Videos[info.key]
	ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Padding(18, 10, 7, 10).Gap(6).AlignItems(ui.Center).
		Gradient(ui.RGBA(0, 0, 0, 0), ui.RGBA(0, 0, 0, 0.55), 180).Children(func() {
		label := tl("文件夹")
		if !info.folder {
			label = tl(fmt.Sprintf("播放 %d 次", st.Plays))
		}
		ui.Text(c, tl(label)).FontSize(12).FontWeight(500).TextColor(white).Grow(1).SingleLine()
		if st.Liked {
			ui.Icon(c, iconHeartFill).Size(13, 13).TextColor(vid.accent)
		}
		if st.Saved {
			ui.Icon(c, iconStar).Size(13, 13).TextColor(starColor)
		}
	})
}

func (a *app) drawLocalMediaCard(c *ui.Context, p *page, i int, s *slot, info localCardInfo) ui.Element {
	st := a.lv.store.Videos[info.key]
	b := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Justify(ui.Start).Gap(8).FocusRing(false).Label(tl(s.v.Desc))
	b.Children(func() {
		a.localCardCover(c, b.Hovered(), s, info)
		ui.Text(c, tl(s.v.Desc)).FontSize(14).TextColor(onOff(b.Hovered(), pal.strong, pal.text)).MaxLines(2)
		sub := info.dir
		if len(st.Categories) > 0 {
			if sub != "" {
				sub += " · "
			}
			sub += strings.Join(st.Categories, "、")
		}
		ui.Text(c, tl(sub)).FontSize(12).TextColor(pal.faint).SingleLine()
	})
	if b.Clicked() {
		if info.folder {
			a.openLocalEntry(s.v.ID)
		} else {
			a.localPlayVideo(p, i)
		}
	}
	return b
}
