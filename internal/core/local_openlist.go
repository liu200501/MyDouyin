package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"douyin/internal/atomicfile"
	"douyin/internal/tvbox"
)

// localOpenList mirrors the desktop's internal/app/local_openlist.go: one
// OpenList server configured for MyDyLocal / MyBiLocal only, never MyTV.
type localOpenList struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	BaseURL  string `json:"baseUrl"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Token    string `json:"token,omitempty"`
	RootPath string `json:"rootPath,omitempty"`
}

func (o localOpenList) remoteLibrary() tvbox.RemoteLibrary {
	return tvbox.RemoteLibrary{
		ID: o.ID, Name: o.displayName(), Kind: tvbox.RemoteOpenList,
		BaseURL: o.BaseURL, Username: o.Username, Password: o.Password,
		Token: o.Token, RootPath: o.RootPath,
	}
}

func (o localOpenList) displayName() string {
	if name := strings.TrimSpace(o.Name); name != "" {
		return name
	}
	u := strings.TrimSpace(o.BaseURL)
	u = strings.TrimPrefix(strings.TrimPrefix(u, "http://"), "https://")
	u = strings.TrimRight(u, "/")
	if u == "" {
		return "OpenList"
	}
	return u
}

func openListRemoteURL(base, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		return ref
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(ref, "/")
}

func newLocalOpenListID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("ol-%d", time.Now().UnixNano())
	}
	return "ol-" + hex.EncodeToString(b[:])
}

// localOLStore lives in local-openlist.json, independent of MyTV's tvbox-state.json.
type localOLStore struct {
	path string
	mu   sync.Mutex
	ols  []localOpenList
}

func newLocalOLStore(dataDir string) *localOLStore {
	s := &localOLStore{path: filepath.Join(dataDir, "local-openlist.json")}
	if b, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(b, &s.ols)
	}
	return s
}

func (s *localOLStore) save() error {
	b, err := json.Marshal(s.ols)
	if err != nil {
		return err
	}
	return atomicfile.Write(s.path, b, 0o600)
}

func (c *Core) localOL() *localOLStore { return c.olStore }

func (c *Core) localOLClient() *tvbox.Client {
	if c.olClient != nil {
		return c.olClient
	}
	return tvbox.New(tvbox.Config{ProxyURL: strings.TrimSpace(c.env.settings.Get().ProxyURL)})
}

func localOLNormalizeURL(raw string) string {
	u := strings.TrimSpace(raw)
	if !strings.Contains(u, "://") {
		u = "http://" + u
	}
	return u
}

func (c *Core) localOLList(*http.Request) (any, error) {
	s := c.localOL()
	s.mu.Lock()
	defer s.mu.Unlock()
	return map[string]any{"openlists": append([]localOpenList{}, s.ols...)}, nil
}

// localOLSave mirrors localOLFormSave: URL is required, bare host:port gets
// http://, an existing ID updates in place, otherwise a new ID is generated.
func (c *Core) localOLSave(r *http.Request) (any, error) {
	var body localOpenList
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
		return nil, errBadRequest("请求格式有误：" + err.Error())
	}
	body.BaseURL = localOLNormalizeURL(body.BaseURL)
	if strings.TrimSpace(body.BaseURL) == "" || body.BaseURL == "http://" {
		return nil, errBadRequest("请填写 OpenList 地址")
	}
	body.Name = strings.TrimSpace(body.Name)
	body.Username = strings.TrimSpace(body.Username)
	body.Token = strings.TrimSpace(body.Token)
	body.RootPath = strings.TrimSpace(body.RootPath)
	s := c.localOL()
	s.mu.Lock()
	if body.ID == "" {
		body.ID = newLocalOpenListID()
	}
	found := false
	for i := range s.ols {
		if s.ols[i].ID == body.ID {
			s.ols[i] = body
			found = true
			break
		}
	}
	if !found {
		s.ols = append(s.ols, body)
	}
	if err := s.save(); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	out := append([]localOpenList{}, s.ols...)
	s.mu.Unlock()
	c.localOLRefresh()
	return map[string]any{"openlists": out, "message": "已保存，正在重新读取"}, nil
}

func (c *Core) localOLDelete(r *http.Request) (any, error) {
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
		return nil, errBadRequest("请求格式有误：" + err.Error())
	}
	s := c.localOL()
	s.mu.Lock()
	s.ols = slices.DeleteFunc(s.ols, func(o localOpenList) bool { return o.ID == body.ID })
	err := s.save()
	out := append([]localOpenList{}, s.ols...)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	c.localOLRefresh()
	return map[string]any{"openlists": out, "message": "已移除，正在重新读取"}, nil
}

// localOLTest mirrors localOLTest: 15s BrowseRemote of the configured root.
func (c *Core) localOLTest(r *http.Request) (any, error) {
	var body localOpenList
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
		return nil, errBadRequest("请求格式有误：" + err.Error())
	}
	body.BaseURL = localOLNormalizeURL(body.BaseURL)
	if strings.TrimSpace(body.BaseURL) == "" || body.BaseURL == "http://" {
		return nil, errBadRequest("请填写 OpenList 地址")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	entries, err := c.localOLClient().BrowseRemote(ctx, body.remoteLibrary(), "")
	if err != nil {
		return map[string]any{"message": "连接失败：" + err.Error()}, nil
	}
	return map[string]any{"message": fmt.Sprintf("连接成功，根目录 %d 项", len(entries))}, nil
}

const (
	localOLRootPrefix = "openlist:"
	localOLKeyPrefix  = "local:openlist:"
)

func makeLocalOLVideoID(libID, filePath string) string {
	return localOLKeyPrefix + url.QueryEscape(libID) + ":" + url.QueryEscape(filePath)
}

func parseLocalOLVideoID(id string) (libID, filePath string, ok bool) {
	if !strings.HasPrefix(id, localOLKeyPrefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(id, localOLKeyPrefix)
	libID, filePath, ok = strings.Cut(rest, ":")
	if !ok {
		return "", "", false
	}
	libID, err1 := url.QueryUnescape(libID)
	filePath, err2 := url.QueryUnescape(filePath)
	return libID, filePath, err1 == nil && err2 == nil
}

// localOLRefresh mirrors refreshLocalFollowing: scan every configured OpenList
// root and register its videos into both local modes' persisted state.
func (c *Core) localOLRefresh() {
	s := c.localOL()
	s.mu.Lock()
	ols := append([]localOpenList{}, s.ols...)
	s.mu.Unlock()
	ls := c.local()
	client := c.localOLClient()
	for _, o := range ols {
		lib := o.remoteLibrary()
		c.localOLWalkRemote(client, lib, lib.RootPath, ls, 0)
		_ = ls.save()
	}
}

func (c *Core) localOLWalkRemote(client *tvbox.Client, lib tvbox.RemoteLibrary, dir string, ls *localStore, depth int) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	entries, err := client.BrowseRemote(ctx, lib, dir)
	cancel()
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir {
			if depth < 2 {
				c.localOLWalkRemote(client, lib, e.Path, ls, depth+1)
			}
			continue
		}
		key := makeLocalOLVideoID(lib.ID, e.Path)
		name := strings.TrimSuffix(e.Name, path.Ext(e.Name))
		author := path.Base(path.Dir(e.Path))
		if author == "." || author == "/" || author == "" {
			author = lib.Name
		}
		ls.mu.Lock()
		for _, items := range []map[string]localItem{ls.st.Dy, ls.st.Bi} {
			it := items[key]
			it.Key, it.Root, it.Path, it.Name, it.Author = key, localOLRootPrefix+lib.ID, e.Path, name, author
			it.Cover = openListRemoteURL(lib.BaseURL, e.CoverURL)
			it.Size, it.ModTime = e.Size, e.Modified.Unix()
			items[key] = it
		}
		ls.mu.Unlock()
	}
}

func (c *Core) localOLRefreshHandler(*http.Request) (any, error) {
	c.localOLRefresh()
	return map[string]any{"message": "正在刷新本地与 OpenList…"}, nil
}

// localOLPlay mirrors resolveOpenListVideo: returns the direct stream URL and
// auth headers so the native player can play OpenList files like local ones.
func (c *Core) localOLPlay(r *http.Request) (any, error) {
	q := r.URL.Query()
	key := q.Get("key")
	libID := ""
	filePath := ""
	if key != "" {
		var ok bool
		libID, filePath, ok = parseLocalOLVideoID(key)
		if !ok {
			return nil, errBadRequest("无效的 OpenList 视频")
		}
	} else {
		libID, filePath = q.Get("lib"), q.Get("path")
	}
	s := c.localOL()
	s.mu.Lock()
	var cfg localOpenList
	var found bool
	for _, o := range s.ols {
		if o.ID == libID {
			cfg, found = o, true
			break
		}
	}
	s.mu.Unlock()
	if !found {
		return nil, errNotFound("找不到 OpenList 连接")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	res, err := c.localOLClient().PlayRemote(ctx, cfg.remoteLibrary(), filePath)
	if err != nil {
		return nil, err
	}
	if res == nil || strings.TrimSpace(res.URL) == "" {
		return nil, errNotFound("local OpenList returned no stream address")
	}
	name := path.Base(filePath)
	if ext := path.Ext(name); ext != "" {
		name = strings.TrimSuffix(name, ext)
	}
	headers := res.Headers
	if headers == nil {
		headers = map[string]string{}
	}
	return map[string]any{"name": name, "url": res.URL, "headers": headers}, nil
}
