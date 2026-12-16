# Navi 代码库深度审查与导航产品评估

- **审查日期**：2026-12-16
- **审查版本**：`0542a0e`（工作区审查时无源码改动）
- **范围**：`cmd/`、`internal/`、`migrations/`、`web/src/`、构建与 CI 配置、README 与设计文档
- **方式**：只读静态审查、调用链交叉核对、Go 测试与格式检查；未修改业务代码
- **边界**：未进行浏览器运行时复现、并发压力复现、故障注入或完整安全审计。下文“可直接构造”与“特定时序/规模下发生”会分别说明。

## 一、总体结论

这个项目的基础质量在同类内部工具中属于较好水平：

- 单体 Go + SQLite + 内嵌 React 的交付边界清晰，离线、备份、回收站、共享、拖拽等主链路已经比较完整。
- URL、可见范围、偏好、SVG、导入记录等存在统一校验；排序、批量删除、回收站恢复等关键路径使用了事务。
- 图标抓取有 token 防止旧响应覆盖新结果，写接口有 Origin 校验，公开偏好也做了字段隔离。
- Go 代码格式统一，现有测试全部通过；前端已有少量纯函数测试。

但当前最值得处理的不是“缺少更多功能”，而是**少数数据状态边界没有收口**，以及**前端状态与后端不变量在若干处脱节**。尤其是回收站彻底删除、分组删除/恢复、导入分组校验、成员管理这四处，可能造成不可逆数据损失或正常流程被卡死。

### 建议的修复顺序

1. 回收站彻底删除必须验证目标本身已在回收站。
2. 用明确的删除批次标识替代 `deleted_at` 精确匹配，并停止覆盖历史删除时间。
3. 导入分组复用正常分组约束，限制层级、名称、列数和分组总量。
4. 修复成员弹窗，确保所有现有成员可见、可移除，初始化失败时禁止保存。
5. 将批量新增的分组校验移入写锁/事务；为恢复流程补充崩溃恢复与串行化测试。
6. 修复拖拽遮罩、子组列数、图标表单、复制降级、登录回跳等高频交互问题。
7. 再处理 N+1、判重索引、查询失效粒度和重复抽象。

---

## 二、高优先级：数据一致性与核心流程

### P1-1　可通过回收站接口永久删除仍在使用的活跃分组

**位置**：[trash.go:172-201](file:///workspace/internal/store/trash.go#L172-L201)、[navigation.go:444-460](file:///workspace/internal/api/navigation.go#L444-L460)

`purgeTrashTx` 的 group 分支虽然查询了 `deleted_at!=''` 的子分组，却无条件执行：

```go
ids := []int64{id}
```

后续删除链接和分组时，也没有要求首个目标满足 `deleted_at!=''`，更没有检查影响行数。

**触发方式**：登录用户直接请求 `DELETE /api/trash`，传入活跃分组 ID 和 `kind:"group"`。

**影响**：

- 活跃分组及组内卡片被不可恢复地删除，绕过回收站 30 天保护。
- 不存在或不属于当前用户的 ID 也可能返回成功。
- 如果目标是仍有活跃子组的顶层组，子组可能不进入删除集合，留下孤儿子树。

这是限定为本人数据的操作，不涉及跨用户越权，但数据损失不可逆，应优先修复。

**建议**：

- 事务内先执行 `id=? AND user_id=? AND deleted_at!=''` 的目标查询，并检查 `RowsAffected`。
- 明确“彻底删除父组”究竟允许删除哪些子项，不能把活跃后代静默混入或留下孤儿。
- 增加活跃分组、不存在 ID、混合状态父子组三类 API 测试。

---

### P1-2　用 `deleted_at` 充当删除批次，可能误恢复旧数据或漏恢复卡片

**位置**：[groups.go:286-325](file:///workspace/internal/store/groups.go#L286-L325)、[trash.go:126-144](file:///workspace/internal/store/trash.go#L126-L144)

删除父组时，分组和卡片的 UPDATE 都没有限定原记录的 `deleted_at=''`。这会覆盖此前已经单独删除的子组或卡片的删除时间。

恢复父组时，又使用同一个 `deleted_at` 精确匹配子组和卡片：

```sql
... WHERE parent_id=? AND user_id=? AND deleted_at=?
... WHERE user_id=? AND deleted_at=? AND group_id IN (...)
```

**可稳定构造的问题**：先删除某个子组或卡片，再删除父组。旧回收站记录的删除时间会被本次操作覆盖；恢复父组时，这些本已独立删除的旧记录可能被一并恢复，30 天保留期限也被刷新。

**另一个时间窗口**：分组使用一个 `now`，卡片在 [groups.go:324](file:///workspace/internal/store/groups.go#L324) 另行调用 `Now()`。跨毫秒时，二者时间可能不同，按时间戳匹配的恢复就可能漏掉卡片。

**建议**：

- 增加 `deletion_batch_id`，删除时为同一批父子项写入相同批次号；恢复按批次处理。
- 最小修复也应只更新 `deleted_at=''` 的记录，并统一使用同一个删除时间；但这仍不能完整表达“父子快照”，建议采用批次模型。
- 测试“先删子项再删父项”“跨毫秒删除”“恢复后再次删除”等组合。

---

### P1-3　JSON 导入可绕过层级约束，JSON/HTML 均可绕过名称等校验

**位置**：[import.go:241-299](file:///workspace/internal/store/import.go#L241-L299)、[import.go:371-397](file:///workspace/internal/store/import.go#L371-L397)  
**对照正常约束**：[groups.go:161-179](file:///workspace/internal/store/groups.go#L161-L179)、[groups.go:203-264](file:///workspace/internal/store/groups.go#L203-L264)、[groups.go:72-88](file:///workspace/internal/store/groups.go#L72-L88)

`ensureImportGroup` 只处理空名称，没有复用正常分组创建/更新的完整校验。手工构造的 JSON 可以：

- 创建三级及更深的分组链；
- 在“未分组”下创建子组，或创建名为“未分组”的子组；
- 写入超过 50 字的名称；
- 为顶层组写入负数、1 或极大的 `columns`。

HTML 书签导入在超过两级时会把更深目录中的链接合并到允许的层级，见 [import.go:300-364](file:///workspace/internal/store/import.go#L300-L364)，因此不能断言它会创建同样的任意深度树；但它仍复用 `ensureImportGroup`，可以带入超长名称或不恰当的保留名称。

`ownedGroups` 只组装顶层和直接子组。第三级及更深的分组不会进入 `Children`，因此这些组及其卡片可能从普通导航中消失，尽管数据库中仍然存在。

**建议**：

- 抽出与正常分组写入共用的校验函数，导入时在事务内逐项调用。
- 校验映射后的父组必须是普通顶层组，禁止把保留名用于子组。
- 限制最大深度、分组总数、名称长度和列数范围。
- 对非法 JSON 给出具体到第几个分组的错误，而不是整批回滚后只显示通用提示。

---

### P1-4　备份恢复的目录切换存在崩溃窗口，重启后可能表现为“数据被清空”

**位置**：[backup.go:178-211](file:///workspace/internal/store/backup.go#L178-L211)、[store.go:33-53](file:///workspace/internal/store/store.go#L33-L53)、[main.go:62-68](file:///workspace/cmd/navi/main.go#L62-L68)

恢复流程先把原数据目录改名为 `.before-restore-*`，再把新目录改成正式目录。两次 rename 不是原子操作，也没有持久化的恢复阶段标记。

如果进程在两次 rename 之间崩溃或断电：

1. 正式 `dataDir` 暂时不存在；
2. 下次启动时 `Open` 会创建一个空目录和空库；
3. 默认管理员初始化还可能写入样例数据；
4. 用户看到的是“系统变空”，旧库实际仍留在 `.before-restore-*` 中，需要人工恢复。

此外，准备阶段和 `stopTasks/startTasks` 没有独立的 `restoreMu`。文件系统切换虽被 `s.mu` 串行化，但多个恢复请求的任务生命周期仍可能交错。

**建议**：

- 写入恢复意图标记和阶段状态，启动时检测未完成恢复并自动回滚或继续。
- 对目录 rename 和标记文件执行必要的 fsync。
- 用独立互斥锁串行化整个恢复过程，并为后台任务引入数据库代际/fencing token。
- 在每个目录切换步骤做故障注入和重启测试，而不只是测试成功路径。

---

### P1-5　成员弹窗会隐藏现有成员，禁用成员会导致整个成员保存失败

**位置**：[GroupDialog.tsx:61-89](file:///workspace/web/src/features/groups/GroupDialog.tsx#L61-L89)、[users.go:157-163](file:///workspace/internal/store/users.go#L157-L163)、[groups.go:395-413](file:///workspace/internal/store/groups.go#L395-L413)

弹窗初始化时只把已有成员 ID 放进 `selected`，但复选框列表完全来自用户搜索结果。结果是：

- 不在当前搜索结果或前 20 条中的现有成员不可见，也无法单独移除；
- 禁用用户被搜索接口排除，却仍可能留在 `selected` 中；
- 后端拒绝保存任何仍含禁用用户的成员列表，导致其他成员修改也一并失败。

还有一个危险的失败路径：成员 GET 没有错误处理。首次加载失败时 `selected` 仍为空，用户若直接保存，可能提交空列表并清空全部成员；切换不同分组时也可能短暂残留上一组状态。

**建议**：

- 将“当前成员”和“搜索添加用户”分成两个明确区域；当前成员直接使用 `Members` 返回值渲染。
- 禁用成员也应显示并允许移除，或者后端在替换成员时自动清理禁用成员，具体策略需统一。
- 成员加载失败时禁止保存并提供重试；切换分组时清空旧状态，使用请求序号或 AbortController 防止旧响应覆盖新分组。

---

### P1-6　批量新增在全局写锁之外校验目标分组，锁内插入不再复查

**位置**：[links.go:284-316](file:///workspace/internal/store/links.go#L284-L316)、[links.go:134-148](file:///workspace/internal/store/links.go#L134-L148)

`BatchCreate` 在 `s.mu.Lock()` 之前循环调用 `prepareLink`，其中会查询目标分组；获得锁并开启事务后，只执行插入，没有重新验证分组。

**触发时序**：

1. 批量请求确认目标分组存在；
2. 请求等待锁，或继续校验后续 URL；
3. 另一请求删除该分组；
4. 批量请求获得锁并把卡片插入已软删除的分组。

这些卡片可能不会出现在正常分组树中，也可能错过“删除分组并移动卡片到未分组”的处理。

**建议**：URL 解析等纯计算可以留在锁外，但目标分组、归属和可见范围必须在写锁/事务内通过 `tx` 重新验证。补充与 `DeleteGroup` 交错的并发测试。

---

### P1-7　JSON 分组拓扑解析存在平方级路径，且分组数量没有上限

**位置**：[import.go:219-221](file:///workspace/internal/store/import.go#L219-L221)、[import.go:245-273](file:///workspace/internal/store/import.go#L245-L273)

导入按轮扫描所有待处理分组，只有父 ID 已映射的节点才会在本轮处理。若父链在 JSON 中逆序排列，每轮只能解析一个节点，总扫描量约为 `N²`，并伴随逐行 SQL。

当前只限制最多 5000 条链接，没有限制分组数量；请求体上限为 20 MB。普通用户可构造大量长父链，长时间持有全局写锁，影响整个实例。

**建议**：

- 先按原始 ID 建立 map，再做一次 DFS/拓扑解析，同时检测环和深度。
- 增加分组总数上限，并在循环中响应 `ctx` 取消。
- 将“最多 5000 链接”和“最多多少分组”同时写入 API 与界面提示。

---

## 三、中优先级：正确性、状态一致性与交互

| 编号 | 问题与证据 | 影响 | 建议 |
|---|---|---|---|
| M1 | **拖拽可把 `grouped` 卡片放入未分组**：[links.go:422-472](file:///workspace/internal/store/links.go#L422-L472) 未执行 [links.go:140-146](file:///workspace/internal/store/links.go#L140-L146) 的约束。 | 产生其他入口明确禁止的可见性状态。 | 移动时拒绝，或与删除分组一致自动降级为 `private`；补拖拽测试。 |
| M2 | **用户状态更新部分提交**：[users.go:252-270](file:///workspace/internal/store/users.go#L252-L270) 的密码、禁用、会话删除不在事务中；禁用管理员影响 0 行仍返回成功并删会话。 | 中途失败留下半完成状态；管理员看到“禁用成功”但实际仍启用。 | 事务化；拒绝禁用管理员并检查影响行数；仅在状态或密码实际变化时清理会话。 |
| M3 | **创建用户和默认分组不是同一事务**：[users.go:69-93](file:///workspace/internal/store/users.go#L69-L93)。 | 默认组插入失败会留下无法正常使用的用户，重试又因用户名冲突失败。 | 共用事务；初始化流程增加修复/重试策略。 |
| M4 | **无协议 URL 的查询参数含 `://` 会被误拒**：[url.go:29-47](file:///workspace/internal/store/url.go#L29-L47)。例如 `example.com/path?next=https://example.org`。 | 合法输入被提示“只允许 http/https”。 | 只检查第一个 `/ ? #` 之前的 scheme，或先 `url.Parse` 再按 `Scheme==""` 补全；补回归用例。 |
| M5 | **HTML 导出使用两个独立读锁快照**：[import.go:86-98](file:///workspace/internal/store/import.go#L86-L98) 先 `Groups` 后 `Links`；JSON 导出则在同一把锁内。 | 并发写入时可能漏链接、出现空组或组树不一致。 | 在同一读锁或只读事务中加载组和链接。 |
| M6 | **部分数据库错误被吞掉**：[links.go:610-616](file:///workspace/internal/store/links.go#L610-L616) 忽略站点设置及管理员查询错误；[links.go:135-143](file:///workspace/internal/store/links.go#L135-L143) 把所有组查询错误当成“不存在”；[navigation.go:388-396](file:///workspace/internal/api/navigation.go#L388-L396) 丢弃检测任务错误。 | 数据库故障可能表现为 200 默认值、404/400 或“检测完成”，掩盖真实问题。 | 只把 `sql.ErrNoRows`/`ErrNotFound` 映射为业务错误，其余继续上抛；检测状态记录错误。 |
| M7 | **重启后遗留的 `pending` 图标抓取不会自动恢复**：[server.go:212-267](file:///workspace/internal/api/server.go#L212-L267) 只由写入/导入触发；[extras.go:188-195](file:///workspace/internal/api/extras.go#L188-L195) 导入后又扫描该用户全部 pending 并重复排队。 | 卡片可能长期显示获取中；重复导入产生多余抓取。 | 启动时回收超时 pending；只排队本次新增 ID，并对单链接任务去重。 |
| M8 | **孤儿文件清理没有草稿宽限期**：[icons.go:124-151](file:///workspace/internal/store/icons.go#L124-L151) 先落盘，[trash.go:234-290](file:///workspace/internal/store/trash.go#L234-L290) 随后可立即删除所有未被引用的文件。 | 上传背景/Logo 后、点击保存前若遇每日清理，引用保存成功但图片已丢失。 | 只清理超过一定年龄的未引用文件，或引入临时上传区域。 |
| M9 | **昵称长度按 UTF-8 字节计算且未先 trim**：[users.go:225-232](file:///workspace/internal/store/users.go#L225-L232)。 | 约 22 个汉字就可能被“64 字符”限制拒绝，与其他模块按 rune 计数不一致。 | 先 trim，再按字符计数；前端提供相同的 `maxLength`。 |
| M10 | **网址拖入遮罩可能卡住**：[Workspace.tsx:84-111](file:///workspace/web/src/features/workspace/Workspace.tsx#L84-L111) 对 `dragenter` 和连续 `dragover` 都增加计数，`dragleave` 却不能保证等量减少。 | 拖出窗口或在窗口外释放后，“松开以添加网址”遮罩可能残留；因其 `pointer-events:none`，主要影响视觉。 | 用 `dragenter/dragleave` 的 relatedTarget 或计数器只处理 enter/leave；监听 `dragend`、窗口 `blur`、`drop` 并强制清零。 |
| M11 | **子分组没有继承父组固定列数**：后端在 [groups.go:220-228](file:///workspace/internal/store/groups.go#L220-L228) 强制子组 `columns=0`，前端却在 [GroupSection.tsx:25-38](file:///workspace/web/src/features/groups/GroupSection.tsx#L25-L38) 只读取子组自身值。 | 父组设为 2–6 列后，子组仍是自动列，与“沿用父分组列数”的界面说明不符。 | 将父组 columns 作为 prop 递归传递，或在组树 DTO 中直接计算有效列数。 |
| M12 | **重复网址的“前往查看”在折叠/筛选状态下静默失效**：[useWorkspaceActions.ts:22-32](file:///workspace/web/src/features/workspace/useWorkspaceActions.ts#L22-L32) 只查询当前已挂载的 DOM。 | 目标未渲染时没有反应，也不会展开分组或清除筛选。 | 先根据链接找到组和父组，清除遮蔽条件、展开目标组并切换到所属视图，再滚动和高亮；仍失败时给出明确提示。 |
| M13 | **剪贴板缺少 HTTP 内网降级**：[LinkCard.tsx:26-28](file:///workspace/web/src/features/links/LinkCard.tsx#L26-L28)、[DataPanel.tsx:62-65](file:///workspace/web/src/features/settings/panels/DataPanel.tsx#L62-L65)。 | 通过 `http://内网IP` 或权限受限时 Clipboard API 不可用；书签代码复制甚至没有错误处理。 | 封装统一 `copyText`，使用 `execCommand`/可选中文本兜底；失败时显示可手动复制的内容。 |
| M14 | **失效检测没有运行态，且轮询会引发全量刷新**：[DataPanel.tsx:25-52](file:///workspace/web/src/features/settings/panels/DataPanel.tsx#L25-L52)、[Workspace.tsx:34-38](file:///workspace/web/src/features/workspace/Workspace.tsx#L34-L38)。 | 可重复点击并创建多个 interval；按钮不显示“检测中”；每 1.2 秒同时失效 groups/links/public；轮询失败无提示。 | 保存 running 状态、禁用按钮、显示进度；轮询只更新链接或使用增量状态，失败提示并允许重试。 |
| M15 | **部分登录回跳会丢失 `/add` 的网址和标题**：[App.tsx:38-59](file:///workspace/web/src/App.tsx#L38-L59)、[api.ts:6-10](file:///workspace/web/src/lib/api.ts#L6-L10)。 | 首次直接访问 `/add?url=...` 并成功登录通常可保留；但任意 401（包括一次密码错误的登录请求或会话失效）都会触发全局重置并替换为 `/login`，登录后又固定回 `/`。主动返回公开页再登录也会丢参。 | 登录失败的 401 不应清空业务视图；跳转登录前保存 `location.pathname + location.search`，登录后返回原地址。 |
| M16 | **“未分组”仍展示必然失败的重命名/移动和排序入口**：[GroupSection.tsx:31-36](file:///workspace/web/src/features/groups/GroupSection.tsx#L31-L36)，后端禁止项见 [groups.go:210-212](file:///workspace/internal/store/groups.go#L210-L212)。 | 用户填写后才收到错误；编辑弹窗即使只改名称也会同时提交 name 和 parent_id。 | 对内置组隐藏不支持的操作，或改为只读说明。 |
| M17 | **移动端用户创建表单仍可能是四列**：[UsersPanel.tsx:59-64](file:///workspace/web/src/features/settings/panels/UsersPanel.tsx#L59-L64) 的 `.user-create` 规则在 [workspace.css:13](file:///workspace/web/src/styles/workspace.css#L13) 后加载，[workspace.css:19](file:///workspace/web/src/styles/workspace.css#L19) 未覆盖；[index.css:55](file:///workspace/web/src/styles/index.css#L55) 的单列规则在前。 | 窄屏输入框和按钮过窄。 | 在移动端媒体查询中显式设置 `.user-create { grid-template-columns:1fr; }`，并检查按钮对齐。 |
| M18 | **图标来源切换保留旧 `icon_key`，且图标地址缺少后端格式校验**：[LinkDialog.tsx:83-90](file:///workspace/web/src/features/links/LinkDialog.tsx#L83-L90)、[links.go:120-131](file:///workspace/internal/store/links.go#L120-L131)。 | upload 的 hash 切到 library 后可能因缺少 `lib:` 前缀被拒；旧 key 让上传输入误以为已有文件；任意 `url` 字符串也会进入后台抓取。 | 切换来源时清空不适用于新来源的 key/文件；按来源做条件必填和 URL 校验。 |
| M19 | **图片加载失败没有首字母回退**：[LinkCard.tsx:13-17](file:///workspace/web/src/features/links/LinkCard.tsx#L13-L17)。 | 图标被清理、key 错误或资源损坏时显示破图。 | 为 `<img>` 增加错误状态，失败后切换到 letter/title，并避免重复请求。 |
| M20 | **未知 `/api/*` 路径返回 HTML 200**：[server.go:104](file:///workspace/internal/api/server.go#L104)、[handler.go:12-44](file:///workspace/internal/web/handler.go#L12-L44)。 | 客户端和监控难以区分 API 404 与前端路由，错误响应也无法按 JSON 解析。 | 在 SPA fallback 前判断 `/api/`，返回统一 JSON 404；`/files/` 缺失也应使用明确 404。 |
| M21 | **弹窗取消按钮可能同时触发表单提交**：通用 [Button](file:///workspace/web/src/components/ui.tsx#L6) 未显式设置 `type`；[GroupDialog.tsx:25-29](file:///workspace/web/src/features/groups/GroupDialog.tsx#L25-L29) 和 [LinkDialog.tsx:93-96](file:///workspace/web/src/features/links/LinkDialog.tsx#L93-L96) 的取消按钮均位于 `<form>` 内且未指定 `type="button"`。 | 按 HTML 默认行为，取消按钮同时是 submit，可能关闭弹窗并触发保存。 | 基础按钮默认 `type="button"`，提交场景显式 `type="submit"`；检查所有表单按钮。 |
| M22 | **书签添加成功后没有自动关闭打开的标签页**：设计要求见 [03-前端设计.md:356](file:///workspace/docs/design/03-%E5%89%8D%E7%AB%AF%E8%AE%BE%E8%AE%A1.md#L356)，当前 [Workspace.tsx:207](file:///workspace/web/src/features/workspace/Workspace.tsx#L207) 只在关闭弹窗且路径为 `/add` 时回首页。 | 与书签代码的预期交互不一致。 | 仅在 `window.opener` 存在且由书签打开时尝试 `window.close()`；失败则显示已添加状态和手动关闭提示。 |

---

## 四、重复代码与不优雅实现

以下问题不都是“错误”，但会增加后续修改成本。建议按收益排序处理，不建议为了“架构纯粹”一次性重写。

### R1　N+1 查询与重复组树组装

**位置**：

- 公开页：[links.go:589-609](file:///workspace/internal/store/links.go#L589-L609)：每个新分组分别查询组和所有者；
- 共享页：[groups.go:106-143](file:///workspace/internal/store/groups.go#L106-L143)：每个共享顶层组查询所有者、分组和链接；
- 回收站：[trash.go:23-47](file:///workspace/internal/store/trash.go#L23-L47)：每张删除卡片单独查组名；
- 重复网址：[links.go:181-197](file:///workspace/internal/store/links.go#L181-L197)：每条重复链接单独查组名；
- 两套组树组装：[groups.go:72-88](file:///workspace/internal/store/groups.go#L72-L88) 与 [groups.go:124-142](file:///workspace/internal/store/groups.go#L124-L142)。

**建议**：用 JOIN、批量 `IN` 或一次性加载后建 map；抽一个统一的两级树构建函数，同时消除“根分组 × 全部分组”的嵌套循环。先补查询计数测试，再决定是否需要更复杂的仓储层。

### R2　判重查询缺少匹配索引

**位置**：[links.go:181-183](file:///workspace/internal/store/links.go#L181-L183)、[import.go:425-432](file:///workspace/internal/store/import.go#L425-L432)、[001_init.sql:36-43](file:///workspace/migrations/001_init.sql#L36-L43)

现有索引主要覆盖 `user_id,group_id,sort_key` 和公开状态，不能高效定位 `user_id + url`。导入 5000 条时，每条都可能扫描该用户的链接集合。

**建议**：通过新迁移增加 `(user_id,url,deleted_at)` 或相应部分索引。允许重复网址，因此不要加唯一约束。用 EXPLAIN QUERY PLAN 和 5000 条导入基准验证收益。

### R3　`Link`、`User`、`Group` 的列清单与手工 Scan 重复且脆弱

**位置**：[links.go:11-30](file:///workspace/internal/store/links.go#L11-L30)、[users.go:19-31](file:///workspace/internal/store/users.go#L19-L31)、[groups.go:11-18](file:///workspace/internal/store/groups.go#L11-L18)

`linkColumns`、`linkColumnsL` 和 23 个 Scan 参数需要人工保持一致；新增字段时容易漏改某一条查询。类似模式也存在于用户和分组。

**建议**：不必立即引入 ORM。可以先用统一 row mapper、列常量和少量编译期/查询测试收口；若查询继续增长，再评估 sqlc 等类型安全生成方案。

### R4　API Handler 的鉴权、取 ID、解码和错误响应重复

**位置**：[navigation.go](file:///workspace/internal/api/navigation.go)、[auth.go](file:///workspace/internal/api/auth.go)、[extras.go](file:///workspace/internal/api/extras.go)

`currentUser/admin` 在 API 层出现约 43 次，`pathID + 404`、`decodeJSON`、重复的登录后提前返回遍布各 Handler。

**建议**：

- 用路由包装器统一注入用户/管理员身份，未认证时直接返回；
- 抽 `decodeBody`、`requiredPathID`、`respondError` 等小helper；
- 不要为了减少几行代码引入复杂的通用框架，优先消除最重复的鉴权和解码样板。

### R5　前端错误消息与乐观更新回滚重复

**位置**：[useWorkspaceActions.ts:38-104](file:///workspace/web/src/features/workspace/useWorkspaceActions.ts#L38-L104)、[useDnD.ts:16-19](file:///workspace/web/src/features/workspace/useDnD.ts#L16-L19)，以及多个设置面板。

`error instanceof Error ? error.message : '...'` 在 11 个前端文件中出现约 22 次；`patchLink`、`deleteLink`、`batchUpdate`、`batchDelete` 都重复“保存整个 links 快照 → 修改缓存 → 请求 → 失败恢复 → toast”。

**风险**：以整个数组作为并发 mutation 的回滚快照，在连续操作或多个请求交错时可能覆盖较新的缓存状态。

**建议**：

- 增加统一 `getErrorMessage(error, fallback)` 和 mutation 错误处理helper。
- 按 ID 保存和恢复局部快照，或使用 TanStack Query 的 `onMutate/onError/onSettled` 与请求版本控制。
- 成功后尽量做精确缓存更新，避免所有写操作都失效 groups、links、public 三个大查询。

### R6　导入和普通插入存在两套链接写入逻辑

**位置**：[import.go:399-446](file:///workspace/internal/store/import.go#L399-L446) 与 [links.go:164-180](file:///workspace/internal/store/links.go#L164-L180)

两者都负责默认图标状态、`nextSortKey`、时间戳和 INSERT，但细节已经开始分化。导入还单独查询未分组可见性。

**建议**：让事务内的共享插入函数接收已校验的 `LinkInput` 和 `URLInfo`，统一状态计算与字段写入；导入只额外负责判重和计数。

### R7　图标与普通图片的保存、校验和 API 读取重复

**位置**：[icons.go:27-52](file:///workspace/internal/store/icons.go#L27-L52)、[icons.go:124-151](file:///workspace/internal/store/icons.go#L124-L151)、[extras.go:47-111](file:///workspace/internal/api/extras.go#L47-L111)

`SaveIcon` 与 `SaveFile` 都包含 SVG 检测/清理、大小限制和 hash 命名；`uploadLinkIcon` 与 `uploadFile` 都重复 `FormFile + LimitReader + DetectImage`。

**建议**：抽统一的图片解码前处理和大小限制，通过策略区分允许类型、存储位置（数据库 BLOB 或文件系统）和返回结构。

### R8　前端组件与 CSS 过度压缩，且缺少 hooks/格式静态检查

**位置**：[PublicPage.tsx:12-18](file:///workspace/web/src/PublicPage.tsx#L12-L18)、[Workspace.tsx:183-213](file:///workspace/web/src/features/workspace/Workspace.tsx#L183-L213)、[workspace.css](file:///workspace/web/src/styles/workspace.css)

大量 JSX 和整条 CSS 规则挤在单行，虽然不影响运行，但评审、定位和合并冲突成本高。`web/package.json` 的 `lint` 只有 `tsc -b`，没有 ESLint hooks 规则，也没有 Prettier 之类的统一格式检查。

**建议**：

- 引入 ESLint + `react-hooks` 规则和统一格式化；不要求改变现有视觉数值。
- 优先拆分 `Workspace` 的顶栏、筛选栏、选择工具栏和拖放副作用，而不是做无差别组件化。
- 为复杂 effect 补充明确依赖和清理逻辑，避免仅靠人工核对 hooks 数组。

### R9　测试覆盖集中在顺利路径，关键边界缺少回归保护

现有 Go 测试全部通过，但上述高风险点多数没有覆盖：

- 只有全新库/重复打开的迁移测试，没有从旧版本逐版本升级的测试；
- 没有批量新增与删除分组的并发测试；
- 回收站未覆盖活跃目标、混合父子状态和删除时间交错；
- 导入未覆盖深层链、环、保留名、超长名称和大规模逆序拓扑；
- 用户状态、备份恢复崩溃窗口、孤儿文件竞态缺少测试。

前端目前主要是 [links.test.ts](file:///workspace/web/src/lib/links.test.ts)、偏好和圆角纯函数测试，没有组件交互测试或端到端测试。

**建议**：优先为 P1/P2 的每个缺陷补最小回归测试，再增加成员弹窗、登录回跳、拖放、导入流程的组件测试；CI 可增加 race 任务和关键路径 Playwright 测试，而不是单纯追求覆盖率。

---

## 五、与自身设计文档不一致的功能细节

这些不一定是新需求，但属于“文档承诺了，实现没有完全收口”。

| 项目 | 当前实现 | 建议 |
|---|---|---|
| 详细网址折叠、简洁网址中间省略 | [LinkCard.tsx:50-51](file:///workspace/web/src/features/links/LinkCard.tsx#L50-L51) 直接输出完整 URL；[workspace.css:7](file:///workspace/web/src/styles/workspace.css#L7) 的简洁样式是普通末尾省略，没有完整 URL 的 hover 提示。 | 按 [03-前端设计.md:100-106](file:///workspace/docs/design/03-%E5%89%8D%E7%AB%AF%E8%AE%BE%E8%AE%A1.md#L100-L106) 增加行数 clamp/展开和中间省略。 |
| 失效检测状态 | 见 M14，无“检测中”和防重复。 | 对齐设计 §9.6。 |
| 分组折叠、卡片删除和主题切换动效 | 删除直接移除、折叠直接条件渲染；主题切换只切换 class。设计中的高度过渡、退出动画和圆形展开未完整实现。 | 若保留文档承诺，使用可中断的 transform/opacity/高度动画；否则收敛文档。继续尊重 `prefers-reduced-motion`。 |
| 共享分组逐项取消隐藏 | 隐藏是逐项的，但 [Workspace.tsx:204](file:///workspace/web/src/features/workspace/Workspace.tsx#L204) 只能“全部取消隐藏”。 | 在隐藏列表或每个已隐藏组上提供单独恢复入口。 |
| 筛选时禁止分组排序 | 卡片在筛选/选择时禁用拖拽，但 [GroupSection.tsx:19](file:///workspace/web/src/features/groups/GroupSection.tsx#L19) 的分组排序未被同样禁用。 | 明确 S4 的“不能拖拽”是否包含分组；若包含，统一禁用并更新提示。 |
| 书签窗口自动关闭 | 见 M22。 | 对齐设计 §9.8。 |
| 文档依赖与重复条目 | [03-前端设计.md:12](file:///workspace/docs/design/03-%E5%89%8D%E7%AB%AF%E8%AE%BE%E8%AE%A1.md#L12) 写了 `motion`，但 [package.json](file:///workspace/web/package.json) 没有该依赖；需求文档中 Ctrl+K、共享组件树等存在重复条目。 | 做一次文档与实现对账，避免后续按过时设计验收。 |

---

## 六、作为导航网站：还缺哪些主流能力

首先需要说明：**项目的基础功能已经相当完整，没有发现“一个能用的导航站所必需但完全缺失”的 P0 能力。** 账号、两级分组、共享、公开页、三视图、搜索筛选、拖拽、批量操作、图标、访问统计、回收站、导入导出和备份均已具备。

以下是按实际使用价值排序的增强项。

### P1：最能提升日常管理效率与可靠性

#### 1. 卡片应使用真实链接，而不是按钮 + `window.open`

**位置**：[LinkCard.tsx:26-53](file:///workspace/web/src/features/links/LinkCard.tsx#L26-L53)、[PublicPage.tsx:12](file:///workspace/web/src/PublicPage.tsx#L12)

当前失去了导航网站最基础的浏览器原生能力：

- 中键/Cmd+点击新标签打开；
- 右键“复制链接地址”“链接另存为”；
- 状态栏预览目标地址；
- 拖拽到书签栏；
- 屏幕阅读器将其识别为链接。

**建议**：卡片主区域使用 `<a href={link.url} target="_blank" rel="noopener noreferrer">`，点击时仅做统计；选择模式下再阻止默认行为。编辑、复制、删除等操作继续使用 `<button>`。备用网址可在菜单中使用独立链接。

#### 2. 导入前预览、冲突处理和进度反馈

**位置**：[DataPanel.tsx:15-24](file:///workspace/web/src/features/settings/panels/DataPanel.tsx#L15-L24)

当前选择文件后立即上传写入，只在结束后显示汇总；没有：

- 分组、链接、无效 URL 和重复 URL 的预览；
- “跳过重复 / 仍然导入 / 覆盖更新”的选择；
- 导入中状态、防止重复选择和失败后的详细报告；
- 导入结果逐项下载。

对于从多个浏览器合并数百、数千条书签的场景，这是比增加新外观更重要的能力。

#### 3. 全选当前筛选结果、批量撤销和批量清理

**位置**：[Workspace.tsx:200](file:///workspace/web/src/features/workspace/Workspace.tsx#L200)

只能逐张勾选，批量删除后也没有单条删除那样的撤销提示。建议增加：

- 全选当前筛选结果、取消全选、跨组选择；
- 批量删除后的统一撤销；
- 批量修改分组、可见范围之外的标签/图标等能力可按需要增加；
- 对大批量操作显示进度与结果。

#### 4. 重复网址治理

目前只有单条新增后的重复提示；批量添加和导入只统计 skipped，没有全站重复扫描、重复列表、合并或批量删除。长期使用后，同一内网系统的多个入口、http/https 变体、带追踪参数的 URL 会积累大量重复。

建议分两步：

1. 先提供规范化 URL 与完全相同 URL 的重复扫描；
2. 再考虑去参数、http/https、末尾斜杠等“近似重复”，但必须让用户确认，不能自动合并。

#### 5. 搜索状态可分享、可恢复，并加强结果定位

**位置**：[Workspace.tsx:43-49](file:///workspace/web/src/features/workspace/Workspace.tsx#L43-L49)、[PublicPage.tsx:15-18](file:///workspace/web/src/PublicPage.tsx#L15-L18)

搜索词、可见范围、当前分组、设置 Tab 都只在内存中。刷新、前进后退或分享链接后不能恢复。

建议先把 `q`、`filter`、`group` 同步到 URL query；公开页至少同步 `q`。随后可增加：

- 标题/URL 关键词高亮；
- 限定当前分组或域名搜索；
- 搜索结果数量与清空入口；
- 按 `/` 聚焦搜索框、Esc 清空等低成本快捷键。

Ctrl+K 快捷搜索面板在原需求中明确列为“范围外”，因此这里属于重新评估的产品增强，而非首版遗漏。

### P2：提升多用户团队的信息架构和长期维护

1. **分组图标与颜色**：两级分组主要依赖统一文件夹图标，分组很多时扫描成本高。可为顶层组提供有限的内置图标/色彩，不需要自由上传。
2. **公开页目录与所有者筛选**：多用户公开内容增多后，增加顶层分组锚点、按所有者筛选、回到顶部和结果统计。
3. **图标健康与刷新**：除加载失败回退外，可提供“重新抓取图标/标题”、批量刷新和失败原因展示。
4. **会话管理**：查看当前登录设备、退出其他会话、管理员强制下线；这比继续增加用户外观设置更有运维价值。
5. **更完整的失效检测**：保留最近检测时间、状态历史和手动重试；定时检测在原设计中属于范围外，可按团队运维需求再决定。
6. **站点级数据统计**：链接总数、失效数、重复数、最近导入/备份时间和存储占用，可帮助管理员判断何时需要清理。
7. **未保存修改保护**：添加/编辑卡片、分组、网站设置时，若表单已变脏，关闭弹窗前确认或保留草稿，避免一次误触丢失长备注。
8. **大数据量渲染策略**：需求目标为 1000 张卡片。建议先用真实数据测量滚动、拖拽和搜索耗时；若确有长列表压力，再采用 `content-visibility:auto`、按分组虚拟化或分页，不要提前引入复杂虚拟列表。

### 原文档明确“范围外”的项目，不应直接算作遗漏

自助注册、第三方登录、标签、互联网搜索/搜索引擎切换、自动定时巡检、网页存档/截图、PWA、浏览器扩展、移动 App、自动内外网地址切换等，都在 [01-需求分析.md:188-206](file:///workspace/docs/design/01-%E9%9C%80%E6%B1%82%E5%88%86%E6%9E%90.md#L188-L206) 中被排除。

如果产品目标从“内网团队导航”扩展为“日常浏览器起始页”，可以优先重新评估：**快捷搜索、标签、浏览器扩展/PWA、定时失效检测**。否则不建议为了“主流功能齐全”而盲目引入，它们会增加权限、隐私、同步和维护成本。

---

## 七、可访问性、移动端与错误状态清单

Radix Dialog/Dropdown 已带来基础键盘和焦点管理，项目也有全局 `:focus-visible`、toast `aria-live` 和减少动态效果规则。以下是仍可具体改进的点。

### 可访问性

1. **筛选和选中状态缺少辅助技术状态**：可见范围按钮 [Workspace.tsx:198](file:///workspace/web/src/features/workspace/Workspace.tsx#L198) 没有 `aria-pressed`；强调色按钮 [AppearancePanel.tsx:44](file:///workspace/web/src/features/settings/panels/AppearancePanel.tsx#L44) 同样缺少选中状态。
2. **设置页签缺少 tab 语义**：[SettingsDialog.tsx:32](file:///workspace/web/src/features/settings/SettingsDialog.tsx#L32) 只有按钮和 active class，没有 `role="tablist/tab"`、`aria-selected`、`aria-controls` 及方向键导航。
3. **分组导航当前项缺少 `aria-current`**：[Workspace.tsx:199](file:///workspace/web/src/features/workspace/Workspace.tsx#L199)。
4. **失效原因不可通过键盘获得**：[LinkCard.tsx:49](file:///workspace/web/src/features/links/LinkCard.tsx#L49) 主要依赖鼠标 `title`，警告 `<span>` 不可聚焦。可使用可聚焦详情按钮或 `aria-describedby` 关联说明。
5. **部分输入缺少可访问标签**：背景图文件输入 [AppearancePanel.tsx:54-56](file:///workspace/web/src/features/settings/panels/AppearancePanel.tsx#L54-L56) 没有 Field 标签或 `aria-label`；纯图标“批量选择”按钮 [GroupSection.tsx:31](file:///workspace/web/src/features/groups/GroupSection.tsx#L31) 建议显式设置 `aria-label`，不要只依赖 `title`。
6. **缺少跳到主内容的 skip link**：[App.tsx:69](file:///workspace/web/src/App.tsx#L69)、[Workspace.tsx:185-195](file:///workspace/web/src/features/workspace/Workspace.tsx#L185-L195)。键盘用户每次都要经过顶栏和多组按钮。
7. **弹窗滚动未限制滚动链**：[index.css:20](file:///workspace/web/src/styles/index.css#L20) 的 `.modal` 可滚动，建议增加 `overscroll-behavior:contain`。
8. **撤销提示不会因悬停或聚焦暂停**：[UIProvider.tsx:24-27](file:///workspace/web/src/features/theme/UIProvider.tsx#L24-L27) 固定 5 秒后消失。建议支持 hover/focus 暂停，并保证操作按钮可通过键盘到达。
9. **品牌图标缺少显式尺寸**：如 [Workspace.tsx:186](file:///workspace/web/src/features/workspace/Workspace.tsx#L186) 和 [ui.tsx:14](file:///workspace/web/src/components/ui.tsx#L14) 的 `<img>`，建议补 `width/height`；虽然 CSS 已固定显示尺寸，显式属性仍可减少布局偏移风险。
10. **`theme-color` 不随主题更新**：[index.html:7](file:///workspace/web/index.html#L7) 固定浅色值，移动端浏览器状态栏在深色模式下可能不协调。

### 错误、加载与空状态

- 保存昵称 [AccountPanel.tsx:13-17](file:///workspace/web/src/features/settings/panels/AccountPanel.tsx#L13-L17)、上传站点资源 [SitePanel.tsx:25-29](file:///workspace/web/src/features/settings/panels/SitePanel.tsx#L25-L29)、回收站恢复/彻底删除 [DataPanel.tsx:74-86](file:///workspace/web/src/features/settings/panels/DataPanel.tsx#L74-L86) 缺少异常提示。
- 用户列表 [UsersPanel.tsx:12](file:///workspace/web/src/features/settings/panels/UsersPanel.tsx#L12) 和回收站 [DataPanel.tsx:72-89](file:///workspace/web/src/features/settings/panels/DataPanel.tsx#L72-L89) 没有独立的加载失败/重试状态，失败时容易被理解为“没有用户/回收站为空”。
- 图标库 [LinkDialog.tsx:99-101](file:///workspace/web/src/features/links/LinkDialog.tsx#L99-L101) 不区分加载中、加载失败、无搜索结果。
- 公开页加载失败 [PublicPage.tsx:18](file:///workspace/web/src/PublicPage.tsx#L18) 只有错误文案，没有像工作区一样的“重新加载”按钮。
- 导入、备份下载缺少进行中状态；大文件场景下用户容易重复操作。
- 搜索时，未命中的分组和子组仍可能显示“这个分组还是空的” [GroupSection.tsx:38-39](file:///workspace/web/src/features/groups/GroupSection.tsx#L38-L39)。应区分“分组本身为空”和“当前筛选无结果”，并隐藏未命中的子组。

### 响应式

- 修复 M17 的用户表单列数。
- 移动端顶栏换行后实际高度增加，固定的 `scroll-margin-top:100px` [workspace.css:6](file:///workspace/web/src/styles/workspace.css#L6) 可能不足以避免分组标题被粘性头部遮挡，建议在 ≤980px 媒体查询中重新测量并设置。
- 901–1199px 没有限制固定列数，用户选择 5–6 列时可能在小桌面/平板横屏出现过窄卡片。建议按容器宽度而不是仅按 641–900px 设置列数上限。
- 长站点名称缺少可靠的 `min-width:0`、截断或换行策略；站点名称允许 100 字，可能挤压搜索和账号区域。

---

## 八、建议的迭代拆分

### 第一批：防止数据损失（建议立即安排）

- P1-1 活跃分组彻底删除校验
- P1-2 删除批次与恢复逻辑
- P1-3 导入不变量
- P1-5 成员弹窗
- M1/M2/M3 的状态与事务修复
- 对应回归测试

### 第二批：恢复流程与并发边界

- P1-4 恢复标记、启动恢复和串行化
- P1-6 批量新增锁内校验
- P1-7 导入拓扑与数量限制
- 并发、崩溃注入和旧版本升级测试

### 第三批：高频交互打磨

- 真实 `<a>` 卡片链接
- 剪贴板降级、登录回跳、拖放遮罩、子组列数
- 图标来源与加载失败回退
- 检测状态、错误提示、移动端表单和 ARIA 状态

### 第四批：性能与可维护性

- N+1、判重索引、组树构建
- 前端 mutation 局部更新和查询失效粒度
- 共享行映射、上传处理、API 样板
- ESLint/hooks、格式化、组件与 E2E 测试

### 第五批：导航效率功能

- 导入预览与重复治理
- 全选筛选结果与批量撤销
- 搜索 URL 化、关键词高亮、键盘定位
- 公开页目录、分组标识、会话管理
- 依据真实使用数据决定是否增加标签、PWA、扩展或定时巡检

---

## 九、验证记录

已实际执行：

```sh
go test -count=1 ./...
```

结果：`internal/api`、`auth`、`config`、`favicon`、`iconlib`、`store`、`web` 等包全部通过。

```sh
gofmt -l cmd internal
```

结果：无输出，未发现 Go 格式问题。

未执行：

- `npm test` / `npm run build`：审查时 `web/node_modules` 不存在；为遵守“只写报告、不产生其他文件改动”的要求，未安装依赖。
- 浏览器交互、移动端真机、1000 张卡片性能、并发竞态和备份崩溃注入：相关结论来自源码与调用链，报告中已注明触发条件。

本报告仅新增 `CODE_REVIEW_REPORT.md`，没有修改任何源代码。
