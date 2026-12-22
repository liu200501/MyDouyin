package app

func init() {
	entries := map[string]string{
		"B 站三分区滚轮（Slippy Mouse）": "Bilibili three-zone wheel (Slippy Mouse)",
		"在 B 站视频画面上按左、中、右三区滚动滚轮：默认左区调音量、中区快进快退、右区调倍速；Alt+Shift+Z 显示分区": "Wheel over the Bilibili video in three zones: left volume, middle seek, right speed by default; Alt+Shift+Z shows the zones",
		"开启 B 站三分区滚轮": "Enable Bilibili three-zone wheel",
		"关闭后恢复 B 站画面原来的滚轮行为；Ctrl/Cmd + 滚轮缩放界面仍然优先": "When off, the Bilibili picture wheel behaves as before; Ctrl/Cmd + wheel still zooms the interface first",
		"B 站三分区滚轮开关": "Bilibili three-zone wheel toggle",
		"分区宽度":       "Zone widths",
		"左区、中区、右区的宽度占比，铺满整个视频画面": "Width share of the left, middle and right zones across the video picture",
		"分区宽度选择": "Zone widths choice",
		"设成「无」时这一格的滚轮不处理，交还给页面滚动": "Set to None to leave that wheel turn to the page scroll",
		"滚轮动作选择":  "Wheel action choice",
		"音量 +":    "Volume +",
		"音量 -":    "Volume -",
		"音量设为":    "Set volume",
		"快进 / 快退": "Seek",
		"倍速 +":    "Speed +",
		"倍速 -":    "Speed -",
		"倍速设为":    "Set speed",
		"播放 / 暂停": "Play / pause",
		"左侧区":     "Left zone",
		"中间区":     "Middle zone",
		"右侧区":     "Right zone",
		"向上滚动":    "Wheel up",
		"向下滚动":    "Wheel down",
		"快进":      "Seek forward",
		"快退":      "Seek back",
	}
	for zh, en := range entries {
		if _, ok := enText[zh]; !ok {
			enText[zh] = en
		}
	}
}
