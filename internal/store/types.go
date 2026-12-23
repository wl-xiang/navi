package store

type Preferences map[string]any

func DefaultPreferences() Preferences {
	return Preferences{"card_view": "detail", "accent": "blue", "collapsed_groups": []int64{}, "hidden_shared_groups": []int64{}, "background": "", "show_frequent": true, "dismiss_default_password": false, "confirm_delete": true, "radius": 20}
}

type User struct {
	ID                int64       `json:"id"`
	Username          string      `json:"username"`
	DisplayName       string      `json:"display_name"`
	Role              string      `json:"role"`
	Disabled          bool        `json:"disabled"`
	PasswordIsDefault bool        `json:"password_is_default"`
	Preferences       Preferences `json:"preferences"`
	CreatedAt         string      `json:"created_at"`
}

func (u User) Name() string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.Username
}

// UserSummary 是对外暴露的最小用户信息：公开页、用户搜索和成员列表只返回这三个字段。
type UserSummary struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

func (u UserSummary) Name() string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.Username
}

func (u User) Summary() UserSummary {
	return UserSummary{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName}
}

type Group struct {
	ID        int64   `json:"id"`
	UserID    int64   `json:"user_id"`
	Name      string  `json:"name"`
	SortKey   int64   `json:"sort_key"`
	Columns   int     `json:"columns"`
	ParentID  int64   `json:"parent_id"`
	SortMode  string  `json:"sort_mode"`
	DeletedAt string  `json:"deleted_at,omitempty"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
	Shared    bool    `json:"shared,omitempty"`
	OwnerName string  `json:"owner_name,omitempty"`
	LinkCount int     `json:"link_count"`
	Children  []Group `json:"children,omitempty"`
}

type SharedGroup struct {
	Group Group       `json:"group"`
	Owner UserSummary `json:"owner"`
	Links []Link      `json:"links"`
}

type Link struct {
	ID           int64  `json:"id"`
	UserID       int64  `json:"user_id"`
	GroupID      int64  `json:"group_id"`
	Title        string `json:"title"`
	URL          string `json:"url"`
	AltURL       string `json:"alt_url"`
	Origin       string `json:"origin"`
	Host         string `json:"host"`
	Port         string `json:"port"`
	Domain       string `json:"domain"`
	Remark       string `json:"remark"`
	Visibility   string `json:"visibility"`
	IconSource   string `json:"icon_source"`
	IconKey      string `json:"icon_key"`
	IconURL      string `json:"icon_url"`
	FetchState   string `json:"fetch_state"`
	ClickCount   int64  `json:"click_count"`
	LastOpenedAt string `json:"last_opened_at"`
	CheckState   string `json:"check_state"`
	CheckedAt    string `json:"checked_at"`
	LatencyMs    int    `json:"latency_ms"`
	DeletedAt    string `json:"deleted_at,omitempty"`
	SortKey      int64  `json:"sort_key"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
	Favorite     bool   `json:"favorite"`
	Shared       bool   `json:"shared,omitempty"`
	GroupName    string `json:"group_name,omitempty"`
	// FetchToken 是一次图标抓取的代号，仅用于服务端丢弃过期结果。
	FetchToken string `json:"-"`
}

type TrashItem struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	GroupName string `json:"group_name,omitempty"`
	DeletedAt string `json:"deleted_at"`
	DaysLeft  int    `json:"days_left"`
}

type SiteSettings struct {
	SiteTitle       string `json:"site_title"`
	SiteLogo        string `json:"site_logo"`
	SiteFavicon     string `json:"site_favicon"`
	SiteDescription string `json:"site_description"`
	WelcomeText     string `json:"welcome_text"`
}

// PublicLink 是公开页允许下发的最小卡片字段：不含归属用户、排序键、访问统计、检查状态等内部信息。
type PublicLink struct {
	ID         int64  `json:"id"`
	GroupID    int64  `json:"group_id"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	AltURL     string `json:"alt_url"`
	Origin     string `json:"origin"`
	Host       string `json:"host"`
	Port       string `json:"port"`
	Domain     string `json:"domain"`
	Remark     string `json:"remark"`
	IconSource string `json:"icon_source"`
	IconKey    string `json:"icon_key"`
	IconURL    string `json:"icon_url"`
	FetchState string `json:"fetch_state"`
	CreatedAt  string `json:"created_at"`
}

// Public 把完整卡片投影成公开页可见字段。
func (l Link) Public() PublicLink {
	return PublicLink{ID: l.ID, GroupID: l.GroupID, Title: l.Title, URL: l.URL, AltURL: l.AltURL, Origin: l.Origin, Host: l.Host, Port: l.Port, Domain: l.Domain, Remark: l.Remark, IconSource: l.IconSource, IconKey: l.IconKey, IconURL: l.IconURL, FetchState: l.FetchState, CreatedAt: l.CreatedAt}
}

// PublicGroupInfo 是公开页需要的最小分组信息，不含排序键、列数等内部配置。
type PublicGroupInfo struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ParentID int64  `json:"parent_id"`
}

// PublicOwner 是公开页展示归属用的最小用户信息：只给显示名，不下发用户名与账号 ID 之外的字段。
type PublicOwner struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"display_name"`
}

type PublicGroup struct {
	Group PublicGroupInfo `json:"group"`
	Owner PublicOwner     `json:"owner"`
	Links []PublicLink    `json:"links"`
}

// PublicPreferences 是公开页允许读取的站点外观偏好，其余个人偏好不下发。
type PublicPreferences struct {
	Accent     string `json:"accent"`
	Radius     int    `json:"radius"`
	Background string `json:"background"`
}

type PublicData struct {
	Groups      []PublicGroup     `json:"groups"`
	Settings    SiteSettings      `json:"settings"`
	Preferences PublicPreferences `json:"preferences"`
}

type LinkInput struct {
	GroupID    int64  `json:"group_id"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	AltURL     string `json:"alt_url"`
	Remark     string `json:"remark"`
	Visibility string `json:"visibility"`
	IconSource string `json:"icon_source"`
	IconKey    string `json:"icon_key"`
}
