# Navi 代码库深度审查报告

- 审查日期：2026-12-15
- 审查版本：`a022039`（分支 `trae/agent-aYvaeE`）
- 审查范围：`cmd/`、`internal/`、`migrations/`、`web/src/`、构建配置与现有设计文档
- 审查方式：静态调用链检查、重复代码扫描、两轮独立候选复核、Go 测试与静态检查
- 约束：未修改任何源代码；本报告是唯一新增文件

## 一、总体结论

这个项目的基础完成度较高：Go 单进程 + SQLite + 内嵌 React 的部署模型清晰，密码哈希、会话、可见范围过滤、SVG 清理、事务、回收站和整站备份都已有实现；卡片、分组、共享、批量操作、导入导出、主题和响应式布局也不是空白。

**未发现可直接绕过登录读取私有卡片或密码哈希的 critical 问题。** 但存在若干会造成错误数据、界面与服务端不一致、缓存串号和并发数据竞争的问题，建议优先处理：

1. 新建卡片时，用户选择的分组会被旧状态覆盖。
2. 子分组卡片虽然对成员可见，却无法正常收藏，访问统计也返回 404。
3. 偏好接口可写入错误类型并整体覆盖配置，可能导致个人主页渲染崩溃。
4. 401 被动退出后没有清空 React Query 缓存，换账号可能短暂看到上一账号的数据。
5. 跨组拖拽的多个请求不是原子操作，部分失败后本地回滚会掩盖服务端已保存的结果。
6. 失效检测状态存在真实的 Go data race。
7. 顶层分组重命名可能顺带改变排序。
8. 恢复备份时没有停止旧的后台抓取/检测任务，旧任务可能写入恢复后的数据库。

代码风格方面，最突出的问题不是“函数太多”，而是**前端上帝组件和超长单行 JSX、后端重复事务/排序代码、若干未接入的抽象与死代码**。这些问题目前尚未阻碍项目运行，但会明显增加后续修改和回归成本。

---

## 二、实际验证记录

| 检查 | 结果 |
| --- | --- |
| `go test ./...` | **失败**。`internal/api`、`store`、`auth`、`config`、`favicon`、`iconlib` 等通过；`internal/web` 的 `TestFaviconAndDocumentMetadata` 失败 |
| `go vet ./...` | 通过，无输出 |
| `gofmt -l cmd internal migrations` | 通过，无未格式化文件 |
| `git diff --check` | 通过，无空白错误 |
| 前端测试 / TypeScript 检查 | **未执行**。工作区没有 `web/node_modules`；为遵守“只新增报告文件”的限制，未安装依赖或生成构建产物 |
| 浏览器自动化 | 未执行。本报告中的 UI 问题来自源码与渲染条件分析，未宣称已做浏览器复现 |

`internal/web` 失败的直接原因是：当前没有构建后的 `index.html`，处理器返回占位页，而测试要求页面包含 `rel="icon"` 和默认标题。详见 [placeholder.html:1](file:///workspace/internal/web/dist/placeholder.html#L1)、[handler_test.go:26-35](file:///workspace/internal/web/handler_test.go#L26-L35)。

---

## 三、优先修复的功能与数据一致性问题

### Q01 [P1] 公开接口和用户搜索返回了超出展示需要的完整用户对象

**证据**

- [types.go:17-26](file:///workspace/internal/store/types.go#L17-L26) 的 `User` 同时包含 `preferences`、`password_is_default`、`disabled`、`role` 等字段，且没有脱敏 DTO。
- [links.go:485-502](file:///workspace/internal/store/links.go#L485-L502) 将完整 `owner` 放入公开分组，并把管理员的完整偏好放入公开数据。
- [users.go:156-174](file:///workspace/internal/store/users.go#L156-L174) 的用户搜索也返回完整 `User`。
- [groups.go:351-374](file:///workspace/internal/store/groups.go#L351-L374) 的成员列表同样如此。

**影响**

匿名访问者可以拿到公开卡片所有者及管理员的用户 ID、账号状态、默认密码标志和完整偏好映射；普通登录用户搜索成员时也能看到他人的非公开偏好。这里**不包含密码哈希或会话令牌**，因此不应夸大为直接接管账号，但违反了接口最小化返回原则，也会让后续新增用户字段自动泄露。

**建议**

拆分 `UserSummary`、`PublicOwner`、`AdminUser` 等响应模型。公开页只返回 `id`、`username`、`display_name`；公开站点外观只返回 `accent`、`radius`、`background` 等明确允许公开的字段。不要直接序列化数据库实体。

---

### Q02 [P1] 偏好更新缺少完整 schema 校验，且“整体覆盖”与前端调用方式耦合

**证据**

- [auth.go:101-122](file:///workspace/internal/api/auth.go#L101-L122) 只在 `card_view`、`accent` 恰好是字符串时校验这两个字段；数组、布尔值、`null`、未知键和其他偏好均不校验。
- [users.go:232-240](file:///workspace/internal/store/users.go#L232-L240) 将请求中的整个 map 原样序列化保存。
- [Workspace.tsx:42-44](file:///workspace/web/src/Workspace.tsx#L42-L44) 直接调用 `prefs.hidden_shared_groups.includes`，[Workspace.tsx:58](file:///workspace/web/src/Workspace.tsx#L58) 直接调用 `collapsed_groups.includes`。

**影响**

- 提交 `{"hidden_shared_groups":"x"}`、`{"collapsed_groups":null}` 等数据后，错误类型会进入数据库，并可能让个人主页渲染抛错。
- `PUT /api/auth/preferences` 实际是整份替换，但 API 名称和现有测试又允许只提交 `radius`。只提交部分字段时，响应中的 `preferences` 会缺少其他键，并立即被写入 React Query 的 `me`，当前页面可能因 `hidden_shared_groups` 为 `undefined` 而崩溃。
- 下次重新读取 `/api/auth/me` 时，[types.go:11-14](file:///workspace/internal/store/types.go#L11-L14) 会用默认 map 补回缺失键，所以“缺键永久无法恢复”并不成立；但显式写入的错误类型不会被自动纠正。

**建议**

为偏好定义明确的结构体或 JSON Schema：枚举、数字范围、整数数组、字符串数组、背景图 key、未知字段策略都要校验。若保留 `PUT`，要求提交完整偏好并在服务端与默认值合并；若想支持单项更新，改为 `PATCH` 并逐字段合并。前端也应对服务端数据做一次 normalize，而不是假定类型永远正确。

---

### Q03 [P1] 新建卡片时，弹窗里选择的分组会被 `initialGroup` 覆盖

**证据**

- [Workspace.tsx:60-61](file:///workspace/web/src/Workspace.tsx#L60-L61) 打开新建窗口时记录 `initialGroup`，保存时对所有新建卡片执行 `form.group_id = initialGroup`。
- [LinkDialog.tsx:10-20](file:///workspace/web/src/features/links/LinkDialog.tsx#L10-L20) 允许用户在表单中修改 `group_id`，但该修改最终会被覆盖。
- [Workspace.tsx:51](file:///workspace/web/src/Workspace.tsx#L51) 拖入网址新建时没有清空 `initialGroup`，可能继承上一次从分组发起新建时的状态。

**影响**

用户从某个分组点击“新建卡片”，再在弹窗中改选其他分组，保存后卡片仍进入原分组。这是直接的数据归属错误。首次打开 `/add` 时 `initialGroup=0`，不受此问题影响；经过编辑卡片入口时该状态会被清零，因此也不是每次拖入都会复现。

**建议**

只在打开弹窗时设置一次表单初始分组，保存时始终使用 `LinkForm` 当前值。`initialGroup` 应作为 `LinkDialog` 的初始化参数，而不是在提交阶段再次覆盖。所有新建入口都应显式重置与本次操作无关的状态。

---

### Q04 [P1] 子分组共享权限没有贯穿收藏和访问统计

**证据**

- [links.go:406-415](file:///workspace/internal/store/links.go#L406-L415) 的共享列表按顶层分组 ID 连接 `group_members`，并允许 `g.id=root OR g.parent_id=root`，因此子分组卡片可见。
- [links.go:417-434](file:///workspace/internal/store/links.go#L417-L434) 的 `SaveSharedLink` 却使用 `gm.group_id=g.id`，只接受卡片实际所在分组的成员关系。
- [links.go:436-448](file:///workspace/internal/store/links.go#L436-L448) 的 `VisitLink` 也有同样问题。
- [groups.go:376-385](file:///workspace/internal/store/groups.go#L376-L385) 禁止给子分组单独添加成员，所以不存在“再补一条子分组成员记录”的正常路径。

**影响**

顶层分组成员能看到子分组卡片，但点击“收藏到我的导航”会得到 `ErrNotFound`；打开卡片后的访问统计请求也会失败。打开动作本身仍会发生，因为前端先 `window.open` 再忽略统计请求错误。

**建议**

抽取统一的“成员是否可读取该共享卡片”查询：沿 `g.parent_id` 找到顶层分组，再检查顶层 `group_members`。列表、收藏、访问统计和未来的共享卡片接口都复用这一规则及相同的可见范围条件。

---

### Q05 [P1] 401 被动退出没有清理 React Query 缓存，换账号可能短暂看到上一账号数据

**证据**

- [App.tsx:32](file:///workspace/web/src/App.tsx#L32) 收到 `navi:unauthorized` 后只清空 `me` 并切换到登录页，没有 `queryClient.clear()` 或移除 `groups`、`links`。
- 主动退出路径在 [App.tsx:37](file:///workspace/web/src/App.tsx#L37) 明确执行了 `queryClient.clear()`。
- [Workspace.tsx:25-26](file:///workspace/web/src/Workspace.tsx#L25-L26) 的查询键固定为 `['groups']`、`['links']`，不包含用户 ID。

**影响**

会话过期、被管理员禁用后，另一用户在同一浏览器登录，Workspace 可能先渲染缓存中的上一用户分组和卡片，再由后台 refetch 替换。服务端的 `user_id` 条件会阻止借旧 ID 修改上一用户数据，因此主要是短暂隐私暴露、误显示和误操作风险，而不是跨用户写入漏洞。

**建议**

所有身份失效路径都执行同一套清理：取消进行中的查询、清除全部业务缓存、重置筛选/选择/弹窗状态，再跳转登录。查询键也可加入当前用户 ID，作为额外隔离。

---

### Q06 [P1] 跨组拖拽由多个独立请求组成，部分失败后 UI 与服务端可能永久不一致

**证据**

[Workspace.tsx:73](file:///workspace/web/src/Workspace.tsx#L73) 的跨组拖拽依次执行：

1. `PATCH /api/links/{id}` 修改分组；
2. 必要时保存源分组顺序；
3. 保存目标分组顺序；
4. 全部成功后才使查询失效。

任一步失败时，`catch` 只把本地缓存恢复为拖拽前的 `previous`，没有重新拉取服务端数据。后端的移动和排序分别在 [links.go:181-237](file:///workspace/internal/store/links.go#L181-L237)、[links.go:368-403](file:///workspace/internal/store/links.go#L368-L403) 中独立提交。

**影响**

如果第一步移动成功、后续排序失败，服务端已经换组，而界面回滚成旧分组；在下次手动刷新或其他失效操作前，用户看到的都不是真实状态。这也不符合 [03-前端设计.md:133-136](file:///workspace/docs/design/03-前端设计.md#L133-L136) “失败时回滚到服务器保存状态”的约定。

**建议**

增加一个原子的“移动并排序”接口，在单个事务中完成；若暂时保留多请求方案，失败后必须以服务端数据为准执行 `invalidateQueries`/refetch，而不是仅恢复本地快照。所有顺序请求还应校验完整 ID 集合，避免部分更新被误认为成功。

---

### Q07 [P1/P2] 恢复备份与后台任务、数据库生命周期之间缺少隔离

**证据**

- [backup.go:146-177](file:///workspace/internal/store/backup.go#L146-L177) 恢复时关闭旧库、重命名数据目录、打开新库并替换 `s.db`。
- [server.go:199-223](file:///workspace/internal/api/server.go#L199-L223) 的图标抓取协程没有取消、代际或恢复完成标记。
- [navigation.go:358-366](file:///workspace/internal/api/navigation.go#L358-L366) 的失效检测同样在后台继续运行，最终仍通过同一个 `Store` 按链接 ID 写状态。
- [backup.go:157-176](file:///workspace/internal/store/backup.go#L157-L176) 中，最终重新打开失败会直接返回；第二次目录重命名失败虽尝试回滚和重开，但重开失败时没有继续恢复 `s.db`。

**影响**

管理员恢复期间，旧抓取或检测任务可能在新库打开后写入旧任务结果；由于新旧库的链接 ID 可能重合，存在把状态写到另一张卡片上的风险。特定 IO 故障还可能让进程停留在数据库已关闭或目录未完成切换的状态。该问题需要管理员恢复和时序/IO 故障共同触发，因此不是日常高频问题。

**建议**

为 Store 增加生命周期代际和可取消的后台任务组：恢复前停止接收新任务、取消并等待旧任务退出，恢复后开启新代际。数据库切换应具备完整的失败回滚和“不可用”显式状态，不要让已关闭的 `s.db` 继续被请求使用。

---

### Q08 [P1/P2] 失效检测状态存在未同步读写，属于真实 data race

**证据**

- [navigation.go:355-367](file:///workspace/internal/api/navigation.go#L355-L367) 启动 goroutine 后，直接把 `status` 指针交给 `jsonResponse`，此时没有持有 `checkMu`。
- 已有任务运行时的提前响应 [navigation.go:349-353](file:///workspace/internal/api/navigation.go#L349-L353) 也在未加锁情况下编码同一指针。
- goroutine 在 [navigation.go:360-365](file:///workspace/internal/api/navigation.go#L360-L365) 持锁写 `Total`、`Failed`、`Running`、`CompletedAt`。
- 只有轮询接口 [navigation.go:374-381](file:///workspace/internal/api/navigation.go#L374-L381) 做了锁内复制。

**影响**

并发请求下可能读到不一致的 JSON，`go test -race` 或生产 race detector 应能报告。主要后果是状态响应异常或竞态检测失败，尚未证明会破坏数据库。

**建议**

所有响应都使用锁内复制的值对象，不要把可变指针直接交给 JSON 编码器；也可以用 atomic snapshot/channel 保存不可变状态。

---

### Q09 [P2] 同一卡片的多次图标抓取可能乱序覆盖新结果

**证据**

[server.go:199-223](file:///workspace/internal/api/server.go#L199-L223) 捕获触发时的链接，但抓取完成后只把 `link.ID` 传给更新方法；[icons.go:67-90](file:///workspace/internal/store/icons.go#L67-L90) 的成功和失败更新也只有 `WHERE id=?`，没有 URL、`updated_at`、抓取代际或当前图标来源条件。

**影响**

快速连续编辑 URL、切换图标来源时，旧请求若更晚返回，可能覆盖新 URL 的图标，甚至把已经改为上传/内置图标的卡片重新写成 `letter/failed`。数据库锁只能避免 SQL 并发，不能解决网络响应乱序。

**建议**

为每次抓取记录链接版本（如 `updated_at` 或单调递增的 `fetch_generation`），更新时校验版本；用户手动更换图标后应取消或使旧抓取失效。

---

### Q10 [P2] 顶层分组重命名会意外改变排序

**证据**

- [Workspace.tsx:64](file:///workspace/web/src/Workspace.tsx#L64) 保存分组时总是同时提交 `name` 和 `parent_id`，即使二者没有变化。
- [groups.go:230-257](file:///workspace/internal/store/groups.go#L230-L257) 只要 `patch.ParentID != nil` 就进入移动逻辑；当目标为顶层且原分组已经是顶层时，仍重新计算并写入最大 `sort_key`。

**影响**

用户只是重命名顶层分组，保存后该分组可能被移动到顶层列表末尾。子分组提交相同的非零 `parent_id` 时不会重算顶层排序，因此主要影响顶层分组。

**建议**

服务端比较 `parentID != g.ParentID` 后再执行移动和排序；前端也可以只提交发生变化的字段。增加“重命名后顺序不变”的回归测试。

---

### Q11 [P2] 搜索/筛选时，已折叠分组会把命中的卡片藏起来

**证据**

[Workspace.tsx:88](file:///workspace/web/src/Workspace.tsx#L88) 无论是否处于筛选状态，都把用户的 `collapsed` 传给分组；[GroupSection.tsx:30](file:///workspace/web/src/features/groups/GroupSection.tsx#L30) 在 `collapsed` 时不渲染卡片网格。根分组是否显示又由 [Workspace.tsx:79](file:///workspace/web/src/Workspace.tsx#L79) 的匹配结果决定。

**影响**

如果关键词命中了已折叠分组中的卡片，顶部会显示存在结果，但分组仍处于折叠状态，用户看不到具体卡片，也没有“展开所有匹配分组”的提示。命中子分组时，父分组折叠还会隐藏整个子分组区域。

**建议**

筛选期间自动展开包含命中结果的分组，或强制以“匹配结果模式”渲染；清除筛选后恢复用户原来的折叠状态。

---

### Q12 [P2] 子分组的折叠状态没有真正生效

**证据**

[GroupSection.tsx:31-32](file:///workspace/web/src/features/groups/GroupSection.tsx#L31-L32) 递归渲染 children 时硬编码 `collapsed: false`，没有使用 `prefs.collapsed_groups.includes(child.id)`。

**影响**

子分组标题上的折叠按钮会调用偏好更新，但重新渲染后仍被强制展开，点击看起来没有效果。共享子分组同样受影响。

**建议**

递归时按每个 child 的 ID 计算 `collapsed`，并把统一的偏好判断传入；最好由父组件构造好视图模型，而不是每层重复猜测。

---

### Q13 [P2] 子分组拖拽只有“换父级”，没有同级排序保存

**证据**

[Workspace.tsx:72](file:///workspace/web/src/Workspace.tsx#L72) 对 `source.parent_id !== 0` 的分组，在算出目标父级后，如果 `parentID === source.parent_id` 就直接返回；不同位置放下也不会调用排序接口。后端 [groups.go:319-349](file:///workspace/internal/store/groups.go#L319-L349) 已支持按 `parent_id` 保存顺序。

**影响**

子分组可以拖动并出现排序交互，但同一父级内的最终顺序不会持久化，刷新后恢复原顺序。

**建议**

复用顶层分组的完整 ID 排序逻辑，为子分组调用 `PUT /api/groups/order`，请求体带对应 `parent_id`，并处理失败回滚。

---

### Q14 [P2] 关闭自动抓取后，新卡片可能永久停留在 `pending`

**证据**

[links.go:144-147](file:///workspace/internal/store/links.go#L144-L147) 只要来源是 `auto` 或 `url` 就把状态设为 `pending`；[server.go:199-202](file:///workspace/internal/api/server.go#L199-L202) 在 `IconFetch=false` 时直接返回，没有把状态改为 `done` 或 `failed`。

**影响**

设置 `NAVI_ICON_FETCH=false` 后，卡片仍显示抓取中状态，前端按 [Workspace.tsx:49](file:///workspace/web/src/Workspace.tsx#L49) 进行最多三轮无意义 refetch。图标最终只能使用首字母回退，状态语义不准确。

**建议**

创建/更新卡片时把“是否允许后台抓取”传入状态决策；关闭抓取时直接使用 `letter/done`，或入队一个立即完成的降级任务。

---

### Q15 [P2] 回收站批量操作逐项独立提交，且分组彻底删除本身没有完整事务

**证据**

- [navigation.go:407-412](file:///workspace/internal/api/navigation.go#L407-L412) 和 [navigation.go:427-432](file:///workspace/internal/api/navigation.go#L427-L432) 循环调用单项方法，中途失败会保留此前成功的项目。
- [trash.go:116-141](file:///workspace/internal/store/trash.go#L116-L141) 的分组彻底删除先删 links、再删 groups，两条 SQL 没有包在事务里。

**影响**

多 ID API 调用可能部分成功；删除分组时若第二条 SQL 失败，会留下已无卡片的空分组。当前前端回收站一次只提交一个 ID，因此正常页面触发“批量部分成功”的概率较低，主要影响 API 调用和未来批量 UI。

**建议**

在 Store 层提供真正的批量事务，统一校验所有 ID 后一次性提交；至少把单组 links/groups 删除放入同一事务。

---

### Q16 [P2] 浏览器前进/后退与页面视图、地址栏没有同步

**证据**

[App.tsx:31-37](file:///workspace/web/src/App.tsx#L31-L37) 使用 `screen` state 控制公开页/登录页/主页，并用 `pushState`、`replaceState` 修改 URL，但全项目没有 `popstate` 监听。已登录用户直接打开 `/login` 时，effect 只切换 `screen`，没有清理地址栏。

**影响**

浏览器后退/前进可能只改变 URL 而不改变页面；从 `/login` 自动进入主页后，地址仍可能停留在 `/login`。刷新可以修正部分状态，但单次会话中的导航行为不一致。

**建议**

至少监听 `popstate` 并从 `location` 派生当前视图；更彻底的做法是引入轻量路由，让 `/`、`/public`、`/login`、`/add` 成为可分享、可前进后退的真实地址。

---

### Q17 [P2] 导入路径绕过部分正常卡片校验，自定义图标也不能完整往返

**证据**

- 正常创建/编辑在 [links.go:89-103](file:///workspace/internal/store/links.go#L89-L103) 校验标题 200 字、备注 2000 字，并禁止“未分组 + grouped”。
- [import.go:383-427](file:///workspace/internal/store/import.go#L383-L427) 的 `importOneLink` 只校验 URL 和可见范围枚举，没有上述限制。
- [import.go:407-419](file:///workspace/internal/store/import.go#L407-L419) 对 `upload`、`url` 等来源一律重置为 `auto`，且不迁移图标二进制。

**影响**

手工构造的 JSON 可以导入正常 API 无法保存的超长标题、备注或异常可见范围。JSON 虽然导出了 `icon_source` 和 `icon_key`，但重新导入后自定义图标通常丢失；同实例内的哈希也不能保证在另一用户或另一数据目录中存在。

**建议**

复用统一的 `prepareLink`/校验函数，避免导入成为绕过业务规则的旁路。若希望 JSON 完整迁移图标，需要同时导出图标内容或独立资源包；否则应在 UI 和文档中明确“自定义图标不随个人 JSON 迁移，整站备份才包含图标”。

---

### Q18 [P2] JSON 导出和若干列表遍历忽略扫描/迭代错误，可能静默返回残缺数据

**证据**

- [import.go:54-69](file:///workspace/internal/store/import.go#L54-L69) 的 `ExportJSON` 忽略两次 `rows.Scan` 错误，也不检查 `rows.Err()`。
- [groups.go:42-53](file:///workspace/internal/store/groups.go#L42-L53) 的分组计数忽略 `Scan` 和 `rows.Err()`。
- [trash.go:20-46](file:///workspace/internal/store/trash.go#L20-L46) 也有类似的忽略扫描错误。

**影响**

遇到数据库异常、类型不匹配或遍历中断时，可能把零值/部分记录加入结果，却仍生成并返回“成功”的导出文件或不完整列表。相邻的 `scanLinks`、`scanGroups` 已正确检查 `rows.Err()`，说明这里属于遗漏而非项目统一风格。

**建议**

统一使用现有的 `scanLinks`/`scanGroups` 模式，或抽出通用的 `collectRows` 辅助函数；所有 `Scan`、`rows.Err` 和必要的 `Close` 错误都应向上返回。导出失败时不得让浏览器下载看似成功的不完整 JSON。

---

### Q19 [P2] 数据库迁移的版本记录依赖每个 SQL 文件自己写 INSERT

**证据**

[store.go:43-65](file:///workspace/internal/store/store.go#L43-L65) 执行迁移后没有统一写入 `schema_migrations`；版本记录由 [001_init.sql:45](file:///workspace/migrations/001_init.sql#L45) 和 [002_site_metadata.sql:3](file:///workspace/migrations/002_site_metadata.sql#L3) 自行插入。迁移执行也没有显式事务包裹。

**影响**

以后新增迁移时若忘记写版本 INSERT，该文件会在每次启动时重复执行；若迁移中途失败，部分 DDL/DML 可能已经生效，而版本状态不完整。现有两个迁移都包含记录语句，所以当前不是已发生的故障。

**建议**

由迁移运行器在事务中执行 SQL 并统一记录版本，SQL 文件只描述结构变化。对 SQLite 的 DDL 事务行为做验证，并补充“失败后重启可恢复”的迁移测试。

---

### Q20 [P2/P3] 构建与测试基线不够稳健，race 失败可能被第二次普通测试掩盖

**证据**

- [Makefile:40-46](file:///workspace/Makefile#L40-L46) 的 `test-go` 不依赖 `frontend`，而 [handler_test.go:33-35](file:///workspace/internal/web/handler_test.go#L33-L35) 又要求构建后 HTML 的元信息。
- 同一目标使用 `go test -race ./... || go test ./...`。第二次普通测试若通过，第一次的 race 报告就不会让 Make 目标失败。
- [tsconfig.json:8-18](file:///workspace/web/tsconfig.json#L8-L18) 启用 `noEmit`，但 `tsc -b` 仍生成 `tsconfig.tsbuildinfo`；该文件已被 Git 跟踪，而 [.gitignore:1-12](file:///workspace/.gitignore#L1-L12) 未忽略它。

**影响**

新克隆后直接 `make test-go` 会得到与当前环境相同的失败；CI 中无法区分“没有 C 工具链，因此合理回退”和“真实 data race 被非 race 重跑掩盖”。构建信息文件则会产生无意义 diff。

**建议**

让页面元信息测试直接测试默认 HTML 常量/测试夹具，或让测试目标先准备前端；分别提供 `test-go-race` 与 `test-go`，只在明确检测到 race 工具链不可用时回退。将 `*.tsbuildinfo` 加入忽略并停止跟踪现有文件。

---

### Q21 [P3] `NAVI_LOG_LEVEL` 被解析但从未应用

**证据**

[config.go:53-56](file:///workspace/internal/config/config.go#L53-L56) 读取环境变量并保存 `LogLevel`，但 [main.go:54-95](file:///workspace/cmd/navi/main.go#L54-L95) 没有配置 slog handler、`LevelVar` 或默认 logger。

**影响**

设置 `debug`、`warn`、`error` 不会改变实际日志级别，与 README 和架构文档的配置承诺不符。

**建议**

在启动早期根据配置设置 slog level，并校验非法值；若近期不打算实现，应删除该配置项和文档描述，避免“看起来可用”的假配置。

---

### Q22 [P2/P3] 备份与恢复偏内存化，上传文件缺少配额和回收机制

**证据**

- [backup.go:16-45](file:///workspace/internal/store/backup.go#L16-L45) 将整个 ZIP 写入 `bytes.Buffer`；[extras.go:220-231](file:///workspace/internal/api/extras.go#L220-L231) 再由 HTTP 一次性写出。
- [extras.go:252-257](file:///workspace/internal/api/extras.go#L252-L257) 和 [backup.go:71-113](file:///workspace/internal/store/backup.go#L71-L113) 将最多 512 MB 的恢复档案完整读入内存。
- [icons.go:93-121](file:///workspace/internal/store/icons.go#L93-L121) 的背景/站点文件只写入、不去重引用；[trash.go:152-163](file:///workspace/internal/store/trash.go#L152-L163) 的清理只删除 `icons` 表中无引用的图标，不清理 `files/`。
- [extras.go:46-80](file:///workspace/internal/api/extras.go#L46-L80) 的卡片图标上传在验证目标卡片归属之前就保存文件，失败请求也可能留下无引用图标。
- 每次恢复留下的 `*.before-restore-*` 数据目录没有自动保留期或清理提示。

**影响**

在内存较小的 NAS/ARM 主机上，大备份恢复可能造成明显内存压力或 OOM；长期使用后，未引用图片、失败上传和恢复前副本会持续占用磁盘。

**建议**

中长期改为流式备份、流式解压到临时目录；为每用户/全站上传设置配额，定期计算 `preferences.background`、`site_logo`、`site_favicon` 的引用并回收孤儿文件。图标上传应先验证卡片归属，再保存内容。为恢复前副本提供保留策略和手动清理入口。

---

## 四、重复代码与“不够优雅”的实现

### Q23 [P3] 已存在多个未使用的抽象和死代码

以下符号经全仓库搜索没有生产调用；其中 `DefaultGroup` 至少被测试使用，不能与完全死代码等同。

| 位置 | 观察 | 建议 |
| --- | --- | --- |
| [links.go:505-525](file:///workspace/internal/store/links.go#L505-L525) | 导出的 `Duplicates`、`SortedLinks` 无调用；创建流程使用私有 `duplicates`，排序在前端完成 | 删除，或真正用于“保存前重复检测”和统一排序 |
| [groups.go:138-142](file:///workspace/internal/store/groups.go#L138-L142)、[groups.go:410-412](file:///workspace/internal/store/groups.go#L410-L412) | `Group`、`SortGroups` 无生产调用；实际使用 `groupOwned`，树已按查询顺序构造 | 删除或合并 |
| [store.go:69-82](file:///workspace/internal/store/store.go#L69-L82) | `DB`、`WithTx` 无调用，但多个 Store 方法重复手写事务 | 采用 `WithTx`，或删除未使用抽象 |
| [groups.go:54-62](file:///workspace/internal/store/groups.go#L54-L62) | `byID` 只写入、从不读取 | 明确是遗留代码，可删除 |
| [radius.ts:5-12](file:///workspace/web/src/lib/radius.ts#L5-L12) | `nestedRadius` 只被测试调用，生产样式未使用 | 接入组件，或承认它只是算法练习并移除 |
| [package.json:22](file:///workspace/web/package.json#L22) | 声明了 `motion`，`web/src` 没有任何导入 | 移除依赖，或按设计文档真正使用；未导入通常不会进入运行时 bundle |

这些位于 `internal` 应用内部，不应以“可能是公共 API”为由无限保留。建议在功能稳定后做一次小范围 dead-code 清理，但不要为了减少行数而删掉有明确测试用途的算法。

---

### Q24 [P3] 前端组件过大、单行过长，业务状态与 JSX 高度耦合

**证据**

- [Workspace.tsx:23-101](file:///workspace/web/src/Workspace.tsx#L23-L101) 同时负责数据查询、偏好、搜索筛选、选择、拖拽、增删改、弹窗和提示。
- [LinkDialog.tsx:10-20](file:///workspace/web/src/features/links/LinkDialog.tsx#L10-L20) 同时处理卡片表单、图标库、上传和 JSX。
- [SettingsDialog.tsx:12-37](file:///workspace/web/src/features/settings/SettingsDialog.tsx#L12-L37) 是设置入口，文件后部还包含回收站、用户管理、站点设置、备份恢复等完整子模块。
- [GroupDialog.tsx:7-15](file:///workspace/web/src/features/groups/GroupDialog.tsx#L7-L15) 在少量物理行中放入多个完整对话框。
- 扫描发现四个主要 TSX 文件共有 27 个超过 500 字符的物理行；最长一行约 3562 字符。

**影响**

同一段逻辑需要在超长行中定位，Code Review、diff、断点调试和局部测试都较困难；`Workspace` 的多个状态还会扩大每次拖拽或输入时的重渲染范围。

**建议**

按业务边界拆分，而不是为了文件数量机械拆分：

- `useLinkMutations`、`useGroupDnD`、`usePreferences` 等 hooks；
- `LinkForm`、`IconPicker`、`BatchAddDialog`；
- `settings/TrashPanel`、`UserAdmin`、`SiteSettingsPanel`、`BackupPanel`；
- `GroupCardRenderer` 或统一的卡片操作属性对象，减少 [GroupSection.tsx:21](file:///workspace/web/src/features/groups/GroupSection.tsx#L21) 与递归位置的重复透传。

同时使用正常格式化的多行 JSX。项目已有 Prettier 类需求，但当前没有看到相应脚本；可只引入格式化检查，不必改变视觉设计。

---

### Q25 [P3] 后端存在重复事务、排序键和 N+1 查询模式

**具体表现**

1. `BeginTx` + `defer tx.Rollback()` + `Commit` 在 groups、links、import、trash、users 中重复出现，而现成的 [store.go:73-82](file:///workspace/internal/store/store.go#L73-L82) `WithTx` 没有被使用。
2. “查询 `max(sort_key)`，再加 1024”的逻辑分散在 [links.go:136-143](file:///workspace/internal/store/links.go#L136-L143)、[links.go:223-231](file:///workspace/internal/store/links.go#L223-L231)、[links.go:330-338](file:///workspace/internal/store/links.go#L330-L338)、[groups.go:169-176](file:///workspace/internal/store/groups.go#L169-L176)、[import.go:420-425](file:///workspace/internal/store/import.go#L420-L425)。
3. [links.go:156-167](file:///workspace/internal/store/links.go#L156-L167) 为重复网址结果逐张查询分组名。
4. [links.go:477-495](file:///workspace/internal/store/links.go#L477-L495) 对每个首次出现的公开分组分别查询 group 和 owner。
5. [trash.go:31-35](file:///workspace/internal/store/trash.go#L31-L35) 为每张已删除卡片单独查询原分组名。
6. [groups.go:90-127](file:///workspace/internal/store/groups.go#L90-L127) 对每个共享顶层分组分别查询所有者、分组树和卡片。

**影响**

当前千级卡片规模下未必成为瓶颈，但这些代码重复增加了规则不一致的机会；N+1 查询在共享分组、公开卡片和回收站记录增多时会放大延迟。

**建议**

提取 `nextSortKey(ctx, q, userID, groupID, parentID)`、统一事务 helper 和批量名称查询；公开页可通过一次 JOIN 或两次批量查询构造分组树。不要为了“优雅”引入重型 ORM，现有手写 SQL 配合少量 helper 已足够。

---

### Q26 [P3] 嵌套圆角规范没有真正接入样式系统，部分设计 token 成为摆设

**证据**

- [index.css:3-9](file:///workspace/web/src/styles/index.css#L3-L9) 的 `--radius-dialog/card/control/in-card/in-dialog` 都只是统一 `--radius` 的固定倍率别名。
- 实际组件主要使用 `--radius-xs/sm/lg`；没有按 [03-前端设计.md:238-292](file:///workspace/docs/design/03-前端设计.md#L238-L292) 的父子距离 `d`、描边和短边计算。
- `nestedRadius` 没有被组件调用。
- 文档中的 `--accent`、`--ring`、`--card-foreground` 等变量也没有完整落地；[workspace.css:6](file:///workspace/web/src/styles/workspace.css#L6) 的 `.root-group-drop` 还使用了未定义的 `--surface`。

**影响**

文档中“嵌套圆角最多三层、按距离计算”的精细规范与实现不一致；全局调整圆角时，所有层级只按倍率变化，不能保证同心弧线。未定义变量会使对应声明失效。

**建议**

选择一种真实可维护的方案：要么在少数关键嵌套组件中使用计算后的 CSS 变量，要么简化文档，承认当前采用统一倍率。清理未使用 token，并为设计 token 建立少量视觉回归检查。

---

### Q27 [P3] 一组较小但明确的体验/校验问题

| 位置 | 问题 | 建议 |
| --- | --- | --- |
| [LoginPage.tsx:12](file:///workspace/web/src/features/auth/LoginPage.tsx#L12) | 无论是否已改密码、是否通过 `NAVI_ADMIN_PASSWORD` 初始化，都显示“首次使用：admin / admin1234” | 改为仅在确实需要时显示，或删除固定提示；不要把它当作当前密码状态 |
| [Workspace.tsx:81](file:///workspace/web/src/Workspace.tsx#L81)、[ui.tsx:14](file:///workspace/web/src/components/ui.tsx#L14) | 公开页和登录页使用管理员配置的 Logo，但登录后的顶栏仍硬编码字母 `N` | 顶栏复用 `Logo` 和 `settingsQuery.data.site_logo` |
| [Workspace.tsx:61](file:///workspace/web/src/Workspace.tsx#L61)、[Workspace.tsx:93](file:///workspace/web/src/Workspace.tsx#L93) | `/add` 保存后没有按设计尝试 `window.close()`，只有临时 toast，随后 URL 被替换为 `/` | 若保留设计约定，应在书签打开的场景尝试关窗；无法关闭时提供持久“已添加”成功状态 |
| [url.go:41-55](file:///workspace/internal/store/url.go#L41-L55) | scheme 在转小写之前校验，导致 `HTTPS://example.com` 这类大写协议被拒绝 | 先规范化 scheme，再做协议白名单校验，并补充测试 |
| [GroupDialog.tsx:11](file:///workspace/web/src/features/groups/GroupDialog.tsx#L11) | 成员搜索框只有 placeholder，没有可访问名称 | 添加显式 label 或 `aria-label` |
| [SettingsDialog.tsx:32](file:///workspace/web/src/features/settings/SettingsDialog.tsx#L32) | “常用/最近添加”复选框与说明文字没有通过 `label/htmlFor` 关联 | 使用可点击 label 包裹或建立 ID 关联 |
| [workspace.css:6](file:///workspace/web/src/styles/workspace.css#L6) | `.root-group-drop` 普通状态使用 `color:var(--muted)`；`--muted` 是半透明背景色而非前景色 | 使用 `--muted-foreground`，并检查实际对比度 |
| [LinkDialog.tsx:20](file:///workspace/web/src/features/links/LinkDialog.tsx#L20) | 最近打开时间直接显示原始时间字符串，而回收站等位置使用 `formatDate` | 统一日期格式化和空值展示 |

---

## 五、作为导航网站，还欠缺哪些设计与功能

### 5.1 已经具备、不需要重复建设的能力

项目已经覆盖了导航站的许多核心和进阶能力：

- 卡片增删改查、主/备网址、备注、三种视图、图标库与自定义图标；
- 两级分组、折叠、列数、手动/名称/点击/时间排序、拖拽和跨组移动；
- 即时搜索、可见范围和失效筛选、常用与最近添加；
- 多用户、分组共享、只读成员、收藏共享卡片、公开页；
- 批量添加/选择/移动/删除、右键菜单、拖入网址、书签代码；
- 回收站、JSON/浏览器书签导入导出、整站备份恢复；
- 深浅主题、强调色、背景图、圆角、响应式布局和减少动态效果支持。

因此，产品短板主要集中在**大规模内容的可发现性、导入与重复治理、数据安全运维、多人协作和可访问性**，而不是“连基本导航功能都没有”。

### 5.2 建议优先考虑的高价值功能

| 优先级 | 功能/设计 | 当前差距 | 建议形态 |
| --- | --- | --- | --- |
| 高 | **重复网址前置检查与清理中心** | 保存后才在响应中返回重复项；没有保存前提醒、跨分组重复列表、批量合并/忽略。现有 [links.go:505-513](file:///workspace/internal/store/links.go#L505-L513) 的 `Duplicates` 甚至尚未接入 | 输入网址后即时提示“已存在于某分组”，提供前往/选择已有卡片；设置中增加重复项扫描与合并。可先按规范化完整 URL，再考虑忽略追踪参数 |
| 高 | **更可靠的全局查找与键盘导航** | 当前搜索只过滤已加载的自己的卡片；没有搜索快捷键、结果高亮、上下键选择、回车打开。`Ctrl+K` 虽被明确排除，但 `/` 聚焦搜索和结果键盘操作成本不高 | 增加 `/` 或 `Cmd/Ctrl+K` 可选入口、关键词高亮、跨分组结果视图、方向键选择。至少先修复 Q11 的折叠分组隐藏结果 |
| 高 | **自动备份与保留策略** | 只有管理员手动下载整站备份；恢复前副本也没有自动清理策略 | 支持每日/每周自动备份到数据目录、保留份数、下载和恢复演练说明；备份失败应在管理页可见。离线环境不必依赖对象存储 |
| 高 | **导入预览、错误定位和冲突策略** | 导入遇到第一条无效记录即整体失败；没有预览、按行错误、跳过/覆盖/移动到指定分组等选择；超过两级的书签目录会被合并 | 上传后先显示分组数、重复数、无效行和层级处理结果；允许选择跳过重复、覆盖标题/备注或保留两者。JSON 导入还应明确图标是否可迁移 |
| 中高 | **多标签/多设备并发保护** | `updated_at` 已存在但没有用于版本校验；偏好整体覆盖，卡片/分组更新基本是最后写入获胜 | 为卡片、分组和偏好增加 revision/ETag；保存时若服务端版本更新，提示“已在其他页面修改”并提供合并或刷新。偏好改为字段级更新 |
| 中高 | **部署与 HTTPS 指南** | `--remote` 可监听所有网卡，但 README 没有反向代理、TLS、systemd、防火墙和备份目录的完整示例。直接 HTTP 远程访问时 Cookie 不会带 `Secure`，流量也未加密 | 增加 Caddy/Nginx HTTPS 示例和最小 systemd 单元；明确公网暴露前必须启用 HTTPS、修改默认密码并限制注册/访问来源 |
| 中 | **账号会话与审计能力** | 不能查看当前登录设备/会话、单独注销其他设备，也没有登录和管理操作审计 | 先提供“所有会话退出”和会话列表；多人团队场景再增加登录成功/失败、用户管理、恢复备份等审计记录。TOTP/2FA 可作为公网暴露后的增强 |
| 中 | **可访问性系统检查** | Radix 已处理部分弹窗/菜单焦点，但仍有未命名搜索框、未关联复选框、低对比提示文字；缺少跳转到主内容链接和搜索结果的完整键盘模型 | 做一次键盘-only 和屏幕阅读器走查；为图标按钮、表单控件、选中状态、拖拽说明补齐名称与 `aria-describedby`，并检查浅色/深色对比度 |
| 中 | **公开门户的内容组织与分享信息** | 公开页只有关键词搜索，按所有者分组平铺；没有所有者/分组筛选、置顶推荐、标签聚合，也没有 Open Graph 标题/描述/分享图 | 如果定位是“团队知识门户”，可增加所有者筛选、推荐区和公开分享元信息；如果只是内网只读页，这些可以延后，优先保持简单 |

### 5.3 内容变多以后再考虑的进阶方向

以下并非所有导航站都必需，而且部分已经在 [01-需求分析.md:188-206](file:///workspace/docs/design/01-需求分析.md#L188-L206) 被明确列为首版范围外，不应直接算作“遗漏”：

1. **标签与跨分组智能视图**：两级分组适合稳定目录，但同一网址可能同时属于“开发”“文档”“常用”。标签、收藏夹和动态聚合更适合千条以上内容。文档已明确排除标签，可作为下一阶段最大的信息架构增强。
2. **定时失效检测与通知**：目前只支持手动检测。定时任务、失败趋势、Webhook/邮件通知属于运维增强；文档已排除自动定时检测。
3. **PWA 与移动端安装**：当前响应式布局已经具备，PWA 主要增加安装到主屏、启动画面和有限离线壳；若服务器本身在内网，离线访问数据仍需额外同步设计，不能只加 Service Worker。
4. **浏览器扩展**：书签代码已经覆盖基本“添加当前页”，扩展可提供更好的重复检测、右键菜单和快捷键，但不是首版必需品。
5. **网址快照、截图、网页存档**：会显著增加存储、抓取安全和隐私成本，不建议在没有明确需求时加入。
6. **多搜索引擎/联网搜索切换**：这是“导航首页”常见形态，但与当前“团队网址管理”定位不同，且文档已明确排除。若产品目标转向个人浏览器起始页，再考虑。
7. **国际化与多人协作编辑**：当前中文界面和所有者只读共享符合既定需求；若跨语言团队使用，需要 i18n；若允许成员共同维护分组，则要重新设计角色、审计和冲突处理，而不是简单放开 PATCH。
8. **虚拟化与分页**：当前一次拉取全部自有卡片，千级以内合理。若目标提升到数千乃至上万条，应优先做服务端搜索/分页、虚拟列表和按组懒加载，而不是过早引入复杂前端缓存。

### 5.4 产品设计上建议坚持的边界

不建议为了“功能齐全”一次性加入社交评论、复杂权限矩阵、卡片评分、动态信息流等能力。当前产品的优势是部署简单、离线可用、数据边界清楚。更合理的顺序是：

1. 先修复本报告中的分组、共享、缓存、拖拽和并发问题；
2. 再补重复治理、导入预览、备份策略和全局查找；
3. 最后根据真实使用规模决定标签、协作编辑、PWA 或浏览器扩展。

---

## 六、建议的修复顺序

1. **第一批：阻止错误数据与明显越权体验**  
   Q02 偏好校验、Q03 分组覆盖、Q04 子分组权限、Q10 重命名排序、Q17 导入校验。
2. **第二批：保证前后端状态一致**  
   Q05 缓存清理、Q06 拖拽原子性/失败刷新、Q11/Q12 折叠状态、Q13 子分组排序、Q16 历史导航。
3. **第三批：并发、后台任务与备份可靠性**  
   Q07 恢复生命周期、Q08 状态竞态、Q09 抓取版本、Q14 抓取开关、Q15 回收站事务、Q22 内存与文件清理。
4. **第四批：可维护性和工程基线**  
   Q18–Q21、Q23–Q26，尤其是统一行扫描/事务 helper、拆分 `Workspace` 与 `SettingsDialog`、修复测试目标。
5. **产品迭代**  
   重复治理、导入预览、自动备份、全局键盘查找，再按实际规模决定标签和 PWA。

---

## 七、审查边界

本报告没有修改或验证任何生产修复，也没有把“建议”描述成已经完成。Q06、Q07、Q09、Q15、Q18 的部分结论来自完整调用链、事务边界和错误处理分析，未实际制造网络故障、磁盘故障或并发时序；Q08 的竞态由共享可变状态和锁范围直接确认。前端交互问题未进行浏览器自动化复现，建议修复后用真实账号、共享成员和多标签场景补回归测试。
