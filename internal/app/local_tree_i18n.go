package app

func init() {
	entries := map[string]string{
		"本地文件夹":        "Local folder",
		"文件夹":          "Folder",
		"网盘":           "Cloud drive",
		"OpenList 网盘":  "OpenList drive",
		"这个网盘文件夹里没有视频": "No videos in this drive folder",
		"这个文件夹里没有视频":   "No videos in this folder",
		"也可以在 MyTV 设置里添加 OpenList 网盘，文件会显示在这里": "You can also add an OpenList drive in MyTV settings; its files show here",
		"管理网盘": "Manage drives",
		"网盘里的视频不能移到回收站":      "Videos on a cloud drive cannot be moved to the recycle bin",
		"共 %d 个文件夹 · %d 个视频": "%d folders · %d videos",
		"共 %d 个文件夹":          "%d folders",
		"%s 推荐":              "%s recommended",
	}
	for zh, en := range entries {
		if _, ok := enText[zh]; !ok {
			enText[zh] = en
		}
	}
}
