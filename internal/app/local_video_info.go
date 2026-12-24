package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"douyin/internal/dy"
	"github.com/egoist/mygo/ui"
)

type localVideoInfo struct {
	loading  bool
	err      string
	width    int
	height   int
	bitrate  int64
	codec    string
	duration time.Duration
	url      string
	mod      time.Time
}

func (a *app) localVideoInfoFor(v dy.Video, key, resolvedURL string) *localVideoInfo {
	u := a.localState()
	if u.videoInfos == nil {
		u.videoInfos = make(map[string]*localVideoInfo)
	}
	if info, ok := u.videoInfos[key]; ok {
		return info
	}
	info := &localVideoInfo{loading: true, url: resolvedURL}
	if w, ok := a.localWorkOf(v.ID); ok {
		info.mod = w.Mod
	} else if fi, err := os.Stat(key); err == nil {
		info.mod = fi.ModTime()
	}
	u.videoInfos[key] = info
	go func() {
		res := *info
		res.loading = false
		if isOpenListLocal(v) {
			rawURL := resolvedURL
			headers := map[string]string(nil)
			if r, err := a.resolveOpenListVideo(v.ID); err == nil {
				rawURL, headers = r.PlayURL, r.StreamHeaders
			} else if rawURL == "" {
				res.err = err.Error()
			}
			if rawURL != "" {
				probed := probeVideoInfo(rawURL, headers)
				res.width, res.height, res.bitrate, res.codec, res.duration = probed.width, probed.height, probed.bitrate, probed.codec, probed.duration
				if probed.err != "" {
					res.err = probed.err
				}
			}
			res.url = rawURL
		} else {
			probed := probeVideoInfo(key, nil)
			res.width, res.height, res.bitrate, res.codec, res.duration, res.err = probed.width, probed.height, probed.bitrate, probed.codec, probed.duration, probed.err
			if a.lv.files.httpPlayURL(key) != "" {
				res.url = a.lv.files.httpPlayURL(key)
			}
			if fi, err := os.Stat(key); err == nil {
				res.mod = fi.ModTime()
			}
		}
		a.post(func() {
			if cur := u.videoInfos[key]; cur == info {
				*cur = res
			}
			a.redraw()
		})
	}()
	return info
}

func probeVideoInfo(raw string, headers map[string]string) localVideoInfo {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	args := []string{"-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height,codec_name,bit_rate,duration:format=duration,bit_rate",
		"-of", "json"}
	if len(headers) > 0 {
		var h strings.Builder
		for k, v := range headers {
			h.WriteString(k)
			h.WriteString(": ")
			h.WriteString(v)
			h.WriteString("\r\n")
		}
		args = append(args, "-headers", h.String())
	}
	args = append(args, raw)
	out, err := exec.CommandContext(ctx, "ffprobe", args...).Output()
	if err != nil {
		msg := err.Error()
		if ctx.Err() != nil {
			msg = "读取超时"
		}
		return localVideoInfo{err: msg, url: raw}
	}
	var parsed struct {
		Streams []struct {
			Width    int    `json:"width"`
			Height   int    `json:"height"`
			Codec    string `json:"codec_name"`
			BitRate  string `json:"bit_rate"`
			Duration string `json:"duration"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
			BitRate  string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return localVideoInfo{err: err.Error(), url: raw}
	}
	info := localVideoInfo{url: raw}
	if len(parsed.Streams) > 0 {
		st := parsed.Streams[0]
		info.width, info.height, info.codec = st.Width, st.Height, st.Codec
		if n, err := strconv.ParseInt(st.BitRate, 10, 64); err == nil {
			info.bitrate = n
		}
		if secs, err := strconv.ParseFloat(st.Duration, 64); err == nil && secs > 0 {
			info.duration = time.Duration(secs * float64(time.Second))
		}
	}
	if n, err := strconv.ParseInt(parsed.Format.BitRate, 10, 64); err == nil && n > 0 {
		info.bitrate = n
	}
	if secs, err := strconv.ParseFloat(parsed.Format.Duration, 64); err == nil && secs > 0 {
		info.duration = time.Duration(secs * float64(time.Second))
	}
	return info
}

func localCodecLabel(codec string) string {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "hevc", "h265":
		return "HEVC / H.265"
	case "h264", "avc1":
		return "H.264 / AVC"
	case "av1":
		return "AV1"
	case "vp9":
		return "VP9"
	case "vp8":
		return "VP8"
	case "mpeg4":
		return "MPEG-4"
	default:
		return strings.ToUpper(codec)
	}
}

func localBitrateLabel(bps int64) string {
	if bps <= 0 {
		return "-"
	}
	if bps >= 1_000_000 {
		return fmt.Sprintf("%.2f Mbps", float64(bps)/1_000_000)
	}
	if bps >= 1000 {
		return fmt.Sprintf("%.0f kbps", float64(bps)/1000)
	}
	return fmt.Sprintf("%d bps", bps)
}

func localDurationLabel(d time.Duration) string {
	if d <= 0 {
		return "-"
	}
	secs := int64(d.Round(time.Second) / time.Second)
	h, m, s := secs/3600, (secs%3600)/60, secs%60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func (a *app) biliLocalCommitRename(bp *biliPlayer, name string) {
	if bp == nil || bp.localKey == "" {
		return
	}
	b := a.ensureBili()
	old := bp.localVideo
	oldKey := bp.localKey
	newV, err := a.renameLocalVideo(old, name)
	if err != nil && bp.localMedia {
		a.biliHidePlayer()
		newV, err = a.renameLocalVideo(old, name)
	}
	if err != nil {
		a.toast = "重命名失败：" + err.Error()
		return
	}
	newKey := localVideoPath(newV)
	bp.localVideo = newV
	bp.localKey = newKey
	bp.localPath = newKey
	bp.localURL = ""
	if bv := a.biliLocalVideo(newV); true {
		bp.video.BVID = bv.BVID
		bp.video.Title = bv.Title
		bp.video.Cover = bv.Cover
		bp.video.Owner = bv.Owner
		bp.video.PubDate = bv.PubDate
	}
	if b != nil {
		if top := b.top(); top != nil && top.kind == biliPagePlayer {
			top.video, top.title = bp.video, newV.Desc
		}
		if bp.pl.vp == nil {
			a.biliOpenLocalStream(b, bp)
		}
	}
	u := a.localState()
	delete(u.videoInfos, oldKey)
	u.biliInfoKey = newKey
	u.biliInfoDraft = localVideoFileName(newV)
	u.biliInfoBox = ui.Handle{}
	a.localBiliInvalidateLists()
	a.toast = "已重命名"
	a.redraw()
}

func (a *app) biliLocalVideoInfoDrawerBody(c *ui.Context, b *biliApp, bp *biliPlayer) {
	if bp == nil {
		return
	}
	key := bp.localKey
	if key == "" {
		key = localVideoPath(bp.localVideo)
	}
	u := a.localState()
	renamable := canRenameLocalVideo(bp.localVideo)
	name := localVideoFileName(bp.localVideo)
	if name == "" {
		name = localVideoNameFromKey(key)
	}
	if u.biliInfoKey != key {
		u.biliInfoKey = key
		u.biliInfoDraft = name
		u.biliInfoBox = ui.Handle{}
	}
	info := a.localVideoInfoFor(bp.localVideo, key, bp.localURL)
	ui.Scroll(c.Key("bili-local-vinfo")).Grow(1).MinHeight(0).FillWidth().
		AlignItems(ui.Stretch).Padding(12, 14, 16, 14).Gap(10).Children(func() {
		// First row: file name, editable for local disk files.
		ui.Row(c.Key("bili-local-vinfo-name-row")).Gap(8).AlignItems(ui.Center).Children(func() {
			if renamable {
				in := ui.TextInputBase(c.Key("bili-local-vinfo-name"), &u.biliInfoDraft).Bind(&u.biliInfoBox).
					Grow(1).Height(34).PaddingX(8).Radius(7).Background(pal.pillBg).Border(1, pal.hairline).
					TextColor(pal.text).Label(tl("文件名")).Placeholder(tl("文件名"))
				if in.Submitted() {
					a.biliLocalCommitRename(bp, u.biliInfoDraft)
				}
				if ui.Button(c.Key("bili-local-vinfo-rename"), tl("保存")).Clicked() {
					a.biliLocalCommitRename(bp, u.biliInfoDraft)
				}
			} else {
				ui.Text(c, tl(name)).FontSize(13.5).FontWeight(600).TextColor(pal.strong).Grow(1).Shrink(1).MinWidth(0).Selectable()
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(pal.hairline)

		switch {
		case info == nil || info.loading:
			ui.Text(c, tl("正在读取视频信息…")).FontSize(12.5).TextColor(pal.muted)
		case info.err != "":
			ui.Text(c, tl(fmt.Sprintf("视频信息读取失败：%s", info.err))).FontSize(12).TextColor(pal.muted).MaxLines(3).Selectable()
		default:
			ui.Text(c, tl(fmt.Sprintf("分辨率：%d × %d", info.width, info.height))).FontSize(12.5).TextColor(pal.text).Selectable()
			ui.Text(c, tl("码率："+localBitrateLabel(info.bitrate))).FontSize(12.5).TextColor(pal.text).Selectable()
			ui.Text(c, tl("编码格式："+localCodecLabel(info.codec))).FontSize(12.5).TextColor(pal.text).Selectable()
			ui.Text(c, tl("时长："+localDurationLabel(info.duration))).FontSize(12.5).TextColor(pal.text).Selectable()
		}
		if !info.mod.IsZero() {
			ui.Text(c, tl("修改时间："+info.mod.Format("2006-01-02 15:04:05"))).FontSize(12.5).TextColor(pal.text).Selectable()
		}
		pathText := info.url
		if pathText == "" && renamable {
			pathText = a.lv.files.httpPlayURL(key)
		}
		if pathText != "" {
			ui.Text(c, tl("具体路径："+pathText)).FontSize(12.5).TextColor(pal.text).Selectable()
		}
	})
}
