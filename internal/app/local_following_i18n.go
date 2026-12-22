package app

func init() {
	entries := map[string]string{
		"博主":              "Creators",
		"文件夹":             "Folders",
		"正在读取本地视频…":       "Reading local videos…",
		"还没有 @ 开头的博主文件夹":  "No @ creator folders yet",
		"%d 个作品 · %d 个合集": "%d videos · %d collections",
		"作品预览":            "Works preview",
		"还没有作品":           "No videos yet",
		"把名字以 @ 开头的文件夹加进来，就会按博主显示在这里": "Add folders whose names start with @ to show them as creators here",
		"共 %d 个作品":    "%d videos",
		"本地排序":        "Local sort",
		"综合排序":        "Default order",
		"最新发布":        "Newest first",
		"本地博主":        "Local creator",
		"作品 %d":       "Videos %d",
		"合集 %d":       "Collections %d",
		"合集":          "Collections",
		"%d 个视频":      "%d videos",
		"没有找到这个博主文件夹": "This creator folder was not found",
		"没有找到这个合集":    "This collection was not found",
		"%s · 合集":     "%s · Collection",
		" · 合集 · %s":  " · Collection · %s",
		"OpenList":    "OpenList",
		"这里的 OpenList 独立于 MyTV，只供抖音「本地」页使用": "OpenList here is independent of MyTV and only used by Douyin's Local page",
		"还没有 OpenList，在下面填写地址后保存":           "No OpenList yet; enter an address below and save",
		"编辑":                "Edit",
		"移除":                "Remove",
		"测试连接":              "Test connection",
		"新建":                "New",
		"保存":                "Save",
		"请填写 OpenList 地址":   "Enter the OpenList URL",
		"正在测试连接…":           "Testing connection…",
		"已保存，正在重新读取":        "Saved, reloading",
		"已移除，正在重新读取":        "Removed, reloading",
		"连接成功，根目录 %d 项":     "Connected, %d items at root",
		"编辑 OpenList":       "Edit OpenList",
		"新建 OpenList":       "New OpenList",
		"名称":                "Name",
		"OpenList 地址":       "OpenList URL",
		"用户名":               "Username",
		"密码":                "Password",
		"根路径":               "Root path",
		"连接失败：":             "Connection failed: ",
		"填写新的 OpenList 连接":  "Enter a new OpenList connection",
		"查看 TA 的作品":         "View their posts",
		"当前筛选下没有作品":         "No videos match the current filter",
		"还没有合集":             "No collections yet",
		"正在刷新本地与 OpenList…": "Refreshing local videos and OpenList…",
		"%d 个作品 · 播放 %d 次":  "%d videos · played %d times",
	}
	for zh, en := range entries {
		if _, ok := enText[zh]; !ok {
			enText[zh] = en
		}
	}
}
