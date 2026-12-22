package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	stdhtml "html"
	"sort"
	"strings"

	"golang.org/x/net/html"
)

type ExportData struct {
	Version int           `json:"version"`
	Groups  []ExportGroup `json:"groups"`
	Links   []ExportLink  `json:"links"`
}
type ExportGroup struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ParentID int64  `json:"parent_id"`
	SortKey  int64  `json:"sort_key"`
	Columns  int    `json:"columns"`
	SortMode string `json:"sort_mode"`
}
type ExportLink struct {
	GroupID    int64  `json:"group_id"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	AltURL     string `json:"alt_url"`
	Remark     string `json:"remark"`
	Visibility string `json:"visibility"`
	IconSource string `json:"icon_source"`
	IconKey    string `json:"icon_key"`
	SortKey    int64  `json:"sort_key"`
}
type ImportResult struct {
	Groups  int `json:"groups"`
	Links   int `json:"links"`
	Skipped int `json:"skipped"`
}

func (s *Store) ExportJSON(ctx context.Context, userID int64) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.QueryContext(ctx, "SELECT id,name,parent_id,sort_key,columns,sort_mode FROM groups WHERE user_id=? AND deleted_at='' ORDER BY parent_id,sort_key,id", userID)
	if err != nil {
		return nil, err
	}
	data := ExportData{Version: 1, Groups: []ExportGroup{}, Links: []ExportLink{}}
	for rows.Next() {
		var g ExportGroup
		if err = rows.Scan(&g.ID, &g.Name, &g.ParentID, &g.SortKey, &g.Columns, &g.SortMode); err != nil {
			rows.Close()
			return nil, err
		}
		data.Groups = append(data.Groups, g)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	rows, err = s.db.QueryContext(ctx, "SELECT group_id,title,url,alt_url,remark,visibility,icon_source,icon_key,sort_key FROM links WHERE user_id=? AND deleted_at='' ORDER BY group_id,sort_key,id", userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var l ExportLink
		if err = rows.Scan(&l.GroupID, &l.Title, &l.URL, &l.AltURL, &l.Remark, &l.Visibility, &l.IconSource, &l.IconKey, &l.SortKey); err != nil {
			rows.Close()
			return nil, err
		}
		data.Links = append(data.Links, l)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	return json.MarshalIndent(data, "", "  ")
}
func (s *Store) ExportHTML(ctx context.Context, userID int64) ([]byte, error) {
	owned, _, err := s.Groups(ctx, userID)
	if err != nil {
		return nil, err
	}
	links, err := s.Links(ctx, userID)
	if err != nil {
		return nil, err
	}
	byGroup := map[int64][]Link{}
	for _, l := range links {
		byGroup[l.GroupID] = append(byGroup[l.GroupID], l)
	}
	var out bytes.Buffer
	out.WriteString("<!DOCTYPE NETSCAPE-Bookmark-file-1>\n<META HTTP-EQUIV=\"Content-Type\" CONTENT=\"text/html; charset=UTF-8\">\n<TITLE>Bookmarks</TITLE>\n<H1>Bookmarks</H1>\n<DL><p>\n")
	var writeGroup func(Group, int)
	writeGroup = func(g Group, depth int) {
		indent := strings.Repeat("    ", depth)
		fmt.Fprintf(&out, "%s<DT><H3>%s</H3>\n%s<DL><p>\n", indent, stdhtml.EscapeString(g.Name), indent)
		items := byGroup[g.ID]
		sort.SliceStable(items, func(i, j int) bool { return items[i].SortKey < items[j].SortKey })
		for _, l := range items {
			fmt.Fprintf(&out, "%s    <DT><A HREF=\"%s\">%s</A>\n", indent, stdhtml.EscapeString(l.URL), stdhtml.EscapeString(l.Title))
		}
		for _, child := range g.Children {
			writeGroup(child, depth+1)
		}
		fmt.Fprintf(&out, "%s</DL><p>\n", indent)
	}
	for _, g := range owned {
		writeGroup(g, 0)
	}
	out.WriteString("</DL><p>\n")
	return out.Bytes(), nil
}

type importNode struct {
	Name   string
	Parent int
	Groups []importNode
	Links  []ExportLink
}

func parseBookmarks(data []byte) ([]importNode, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var rootDL *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if rootDL != nil {
			return
		}
		if n.Type == html.ElementNode && strings.EqualFold(n.Data, "dl") {
			rootDL = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(doc)
	if rootDL == nil {
		return nil, fmt.Errorf("未找到书签列表")
	}
	groups, links := parseDL(rootDL)
	return []importNode{{Name: "", Parent: 0, Groups: groups, Links: links}}, nil
}
func parseDL(dl *html.Node) ([]importNode, []ExportLink) {
	groups := []importNode{}
	links := []ExportLink{}
	for c := dl.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode || !strings.EqualFold(c.Data, "dt") {
			continue
		}
		var heading, title, href string
		var childDL *html.Node
		var scan func(*html.Node)
		scan = func(n *html.Node) {
			if n.Type == html.ElementNode {
				switch strings.ToLower(n.Data) {
				case "h3":
					if n.FirstChild != nil {
						heading = n.FirstChild.Data
					}
				case "a":
					if n.FirstChild != nil {
						title = n.FirstChild.Data
					}
					for _, a := range n.Attr {
						if strings.EqualFold(a.Key, "href") {
							href = a.Val
						}
					}
				case "dl":
					if childDL == nil {
						childDL = n
						return
					}
				}
			}
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				scan(child)
			}
		}
		scan(c)
		if heading != "" {
			node := importNode{Name: strings.TrimSpace(heading)}
			if childDL != nil {
				node.Groups, node.Links = parseDL(childDL)
			}
			groups = append(groups, node)
		} else if href != "" {
			links = append(links, ExportLink{Title: strings.TrimSpace(title), URL: href, Visibility: "private", IconSource: "auto"})
		}
	}
	return groups, links
}

func (s *Store) Import(ctx context.Context, userID int64, data []byte) (ImportResult, error) {
	if len(data) > 20*1024*1024 {
		return ImportResult{}, fmt.Errorf("导入文件过大")
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var exported ExportData
		if err := json.Unmarshal(trimmed, &exported); err != nil {
			return ImportResult{}, fmt.Errorf("JSON 格式无效")
		}
		if exported.Version != 1 {
			return ImportResult{}, fmt.Errorf("不支持的备份版本")
		}
		if len(exported.Links) > 5000 {
			return ImportResult{}, fmt.Errorf("最多导入 5000 条记录")
		}
		if len(exported.Groups) > 2000 {
			return ImportResult{}, fmt.Errorf("分组数量超过 2000 个上限")
		}
		return s.importJSON(ctx, userID, exported)
	}
	nodes, err := parseBookmarks(data)
	if err != nil {
		return ImportResult{}, err
	}
	var countLinks func(importNode) int
	countLinks = func(node importNode) int {
		total := len(node.Links)
		for _, child := range node.Groups {
			total += countLinks(child)
		}
		return total
	}
	if countLinks(nodes[0]) > 5000 {
		return ImportResult{}, fmt.Errorf("最多导入 5000 条记录")
	}
	return s.importBookmarks(ctx, userID, nodes[0])
}
func (s *Store) importJSON(ctx context.Context, userID int64, data ExportData) (ImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := ImportResult{}
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		mapping := map[int64]int64{}
		pending := append([]ExportGroup(nil), data.Groups...)
		for round := 0; len(pending) > 0 && round <= len(data.Groups)+1; round++ {
			next := []ExportGroup{}
			for _, g := range pending {
				parent := int64(0)
				if g.ParentID != 0 {
					mapped, ok := mapping[g.ParentID]
					if !ok {
						next = append(next, g)
						continue
					}
					parent = mapped
				}
				id, created, err := ensureImportGroup(ctx, tx, userID, g.Name, parent, g.SortKey, g.Columns, g.SortMode)
				if err != nil {
					return err
				}
				mapping[g.ID] = id
				if created {
					result.Groups++
				}
			}
			pending = next
		}
		if len(pending) > 0 {
			return fmt.Errorf("分组层级无效")
		}
		for _, item := range data.Links {
			groupID, ok := mapping[item.GroupID]
			if !ok {
				var ungrouped int64
				if err := tx.QueryRowContext(ctx, "SELECT id FROM groups WHERE user_id=? AND name='未分组'", userID).Scan(&ungrouped); err != nil {
					return err
				}
				groupID = ungrouped
			}
			created, err := importOneLink(ctx, tx, userID, groupID, item, true)
			if err != nil {
				return err
			}
			if created {
				result.Links++
			} else {
				result.Skipped++
			}
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	return result, nil
}
func (s *Store) importBookmarks(ctx context.Context, userID int64, root importNode) (ImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := ImportResult{}
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var add func(importNode, int64, int) error
		add = func(node importNode, parent int64, depth int) error {
			for _, g := range node.Groups {
				id, created, err := ensureImportGroup(ctx, tx, userID, g.Name, parent, 0, 0, "manual")
				if err != nil {
					return err
				}
				if created {
					result.Groups++
				}
				if depth < 2 {
					if err = add(g, id, depth+1); err != nil {
						return err
					}
				} else {
					var merge func(importNode) error
					merge = func(n importNode) error {
						for _, item := range n.Links {
							ok, err := importOneLink(ctx, tx, userID, id, item, false)
							if err != nil {
								return err
							}
							if ok {
								result.Links++
							} else {
								result.Skipped++
							}
						}
						for _, child := range n.Groups {
							if err = merge(child); err != nil {
								return err
							}
						}
						return nil
					}
					if err = merge(g); err != nil {
						return err
					}
				}
			}
			for _, item := range node.Links {
				linkGroup := parent
				if linkGroup == 0 {
					if err := tx.QueryRowContext(ctx, "SELECT id FROM groups WHERE user_id=? AND name='未分组'", userID).Scan(&linkGroup); err != nil {
						return err
					}
				}
				ok, err := importOneLink(ctx, tx, userID, linkGroup, item, false)
				if err != nil {
					return err
				}
				if ok {
					result.Links++
				} else {
					result.Skipped++
				}
			}
			return nil
		}
		return add(root, 0, 1)
	})
	if err != nil {
		return ImportResult{}, err
	}
	return result, nil
}
func ensureImportGroup(ctx context.Context, tx *sql.Tx, userID int64, name string, parent, sortKey int64, columns int, mode string) (int64, bool, error) {
	name = normalizeImportGroupName(name)
	var id int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM groups WHERE user_id=? AND name=? AND parent_id=? AND deleted_at=''", userID, name, parent).Scan(&id)
	if err == nil {
		return id, false, nil
	}
	if err != sql.ErrNoRows {
		return 0, false, err
	}
	if sortKey <= 0 {
		sortKey, err = nextGroupSortKey(ctx, tx, userID, parent)
		if err != nil {
			return 0, false, err
		}
	}
	if mode != "name" && mode != "clicks" && mode != "recent" {
		mode = "manual"
	}
	if parent != 0 {
		columns = 0
	}
	now := Now()
	result, err := tx.ExecContext(ctx, "INSERT INTO groups(user_id,name,sort_key,parent_id,columns,sort_mode,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)", userID, name, sortKey, parent, columns, mode, now, now)
	if err != nil {
		return 0, false, err
	}
	id, _ = result.LastInsertId()
	return id, true, nil
}

// normalizeImportGroupName 把外部书签文件夹名收敛到站内分组规则：非空、≤50 字、不占用保留名。
func normalizeImportGroupName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "导入的书签"
	}
	if name == "未分组" {
		return "未分组（导入）"
	}
	if runes := []rune(name); len(runes) > 50 {
		name = string(runes[:50])
	}
	return name
}

// importOneLink 复用与正常创建一致的卡片校验，导入不再是绕过业务规则的旁路。
// strict=true（navi JSON 往返）时非法记录按错误处理；strict=false（外部书签 HTML）时
// 单条非法记录（例如 javascript:/chrome:// 地址）只跳过并计数，不让整份导入回滚。
func importOneLink(ctx context.Context, tx *sql.Tx, userID, groupID int64, item ExportLink, strict bool) (bool, error) {
	source := item.IconSource
	key := item.IconKey
	switch {
	case source == "library" && strings.HasPrefix(key, "lib:"):
	case source == "letter" || source == "title":
		key = ""
	default:
		// 上传图标与外链图标无法随个人 JSON 迁移，统一降级为自动抓取。
		source, key = "auto", ""
	}
	input := LinkInput{GroupID: groupID, Title: item.Title, URL: item.URL, AltURL: item.AltURL, Remark: item.Remark, Visibility: item.Visibility, IconSource: source, IconKey: key}
	input, info, err := validateLinkInput(input)
	if err != nil {
		if !strict {
			return false, nil
		}
		return false, err
	}
	if input.Visibility == "grouped" {
		var groupName string
		if err = tx.QueryRowContext(ctx, "SELECT name FROM groups WHERE id=?", groupID).Scan(&groupName); err != nil {
			return false, err
		}
		if groupName == "未分组" {
			if !strict {
				return false, nil
			}
			return false, fmt.Errorf("未分组中的卡片不能设为分组可见")
		}
	}
	var existing int
	err = tx.QueryRowContext(ctx, "SELECT 1 FROM links WHERE user_id=? AND url=? AND deleted_at='' LIMIT 1", userID, info.URL).Scan(&existing)
	if err == nil {
		return false, nil
	}
	if err != sql.ErrNoRows {
		return false, err
	}
	fetchState := "pending"
	if input.IconSource == "library" || input.IconSource == "letter" || input.IconSource == "title" {
		fetchState = "done"
	}
	sortKey, err := nextSortKey(ctx, tx, userID, groupID)
	if err != nil {
		return false, err
	}
	now := Now()
	_, err = tx.ExecContext(ctx, "INSERT INTO links(user_id,group_id,title,url,alt_url,origin,host,domain,remark,visibility,icon_source,icon_key,fetch_state,sort_key,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", userID, groupID, input.Title, info.URL, info.AltURL, info.Origin, info.Host, info.Domain, input.Remark, input.Visibility, input.IconSource, input.IconKey, fetchState, sortKey, now, now)
	if err != nil {
		return false, err
	}
	return true, nil
}
