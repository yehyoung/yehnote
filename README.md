# Yehnote

> 自架式 Markdown 筆記網站,單一執行檔、零外部依賴。
> LaTeX、Mermaid、貼圖、全文檢索、筆記本共享、Blog 發布、投影片播放。

```
┌──────────────────────────── Yehnote 控制台 ──── – □ X ────┐
│                                                            │
│  🟦  Yehnote 控制台                                        │
│                                                            │
│  🟢 服務執行中  ·  PID 12345  ·  埠 8080                   │
│  本機:http://localhost:8080                               │
│  區網:http://192.168.x.x:8080                             │
│  3 使用者   42 筆記   5 筆記本                              │
│                                                            │
│  ┌────────────────────────────────────────────────────┐   │
│  │              📒  開啟筆記                          │   │
│  └────────────────────────────────────────────────────┘   │
│  [🛠 管理頁]   [📋 logs]   [🔁 重啟]   [⏹ 停止]            │
│                                                            │
│  進階                                                      │
│  [💾 備份]   [🗑 重設]   [✕ 結束控制台]                  │
└────────────────────────────────────────────────────────────┘
```

---

## 目錄

- [介紹](#介紹)
- [主要功能](#主要功能)
- [系統需求](#系統需求)
- [安裝](#安裝)
- [快速上手](#快速上手)
- [使用方式](#使用方式)
  - [控制台視窗](#控制台視窗)
  - [網頁介面](#網頁介面)
  - [指令列工具(ctl)](#指令列工具-ctl)
- [設定 config.yaml](#設定-configyaml)
- [程式碼架構](#程式碼架構)
  - [目錄結構](#目錄結構)
  - [主要模組](#主要模組)
  - [資料庫 schema](#資料庫-schema)
  - [HTTP 路由總覽](#http-路由總覽)
- [權限模型](#權限模型)
- [開發](#開發)
- [疑難排解](#疑難排解)

---

## 介紹

Yehnote 是個**個人 / 小團隊用的自架筆記平台**,類似 Leanote / HackMD / Notion 的精神,但:

- **單一 .exe**(約 14.5MB,含 SQLite、模板、靜態檔)
- **零外部依賴**(不用裝 PostgreSQL / MongoDB / Node.js)
- **筆記是純 `.md` 檔**(放在 `data/users/{name}/notes/`,可 git、可 grep)
- **DB 只存 metadata**(SQLite + FTS5 中文全文檢索)
- **有原生控制台視窗**(WebView2,雙擊 .exe 跳出)
- **筆記本可共享**(read / write 權限,跨使用者)
- **每篇筆記三級可見度**(🔒 私人 / 🔗 連結分享 / 🌐 公開)
- **Blog 與 RSS**(`/@username` 個人主頁 + `/feed/username`)
- **投影片模式**(reveal.js,`/p/{id}` 全螢幕播放)

---

## 主要功能

| 模組 | 功能 |
|---|---|
| **筆記編輯器** | Vditor(雙欄即時預覽)、LaTeX(KaTeX)、Mermaid 圖表、Ctrl+V 貼圖 |
| **組織** | 筆記本(可巢狀)、標籤(交叉)、加星、廢紙簍(軟刪除) |
| **檢索** | SQLite FTS5 + trigram tokenizer(中英文都好) |
| **權限** | 三級可見度 / 筆記本 read+write 共享白名單 |
| **多使用者** | 註冊 / 登入 / 管理員核准 / 多管理員 / 重設密碼 |
| **管理員模式** | 看任何帳號筆記、停用 / 刪除帳號、重設密碼 |
| **公開頁** | `/n/{id}` 單篇 / `/@username` 個人主頁 / `/feed/username` RSS |
| **投影片** | `/p/{id}` reveal.js 播放,`---` 水平 / `----` 垂直分頁 |
| **範本** | 9 種新筆記範本(空白、全功能展示、LaTeX、Mermaid、程式碼、學習、會議、投影片、表格) |
| **控制台 GUI** | 雙擊 `.exe` 跳出原生視窗(start/stop/狀態/備份/重設) |
| **CLI 控制工具** | `yehnote.exe ctl ...` 子指令(腳本用) |
| **資料完整可攜** | 備份只要打包 `data/`;檔案結構符合直覺 |

---

## 系統需求

- **Windows 10 21H2 以上 / Windows 11**
- **Edge WebView2 runtime**
  - Win10 21H2+ 與 Win11 預先內建
  - 沒有的話請至 [Microsoft 官網](https://developer.microsoft.com/en-us/microsoft-edge/webview2/) 下載安裝(免費)
- 沒有其他相依

> Linux / macOS 可編譯,但目前 GUI 視窗只有 Windows 實作(其他平台會 fallback 到文字互動控制台)。

---

## 安裝

> **TL;DR**:你只是想**使用** Yehnote? — **不用裝 Go,不用裝任何東西**,把 `yehnote.exe` 雙擊就跑。下面方式 1 即可。
> 你想**改程式**? — 才需要裝 Go,看方式 2。

### 方式 1:直接拿編譯好的 `yehnote.exe`(推薦)

1. 下載 `yehnote.exe`
2. 放到任意空資料夾(例如 `D:\Yehnote\`)
3. 雙擊執行

第一次跑會在同目錄自動建立:
```
D:\Yehnote\
├── yehnote.exe
├── config.yaml         ← 設定(自動建立)
└── data/               ← 資料(自動建立)
    ├── yehnote.db      ← SQLite
    ├── users/          ← 使用者目錄
    └── logs/           ← log 檔
```

#### 給朋友 / 部署到別台機器

只需要複製這個檔案就好:

```
yehnote.exe       ← 必要
config.yaml       ← 可選(沒有會用預設值自動產生)
data/             ← 可選(想搬舊資料才帶)
```

不需要帶 `app/` / `go.mod` / `go.sum` 等開發檔案。

### 方式 2:從原始碼編譯

需要 [Go 1.22+](https://go.dev/dl/)。

```powershell
git clone <repo>
cd YehNote
go build -ldflags "-H windowsgui -s -w" -o yehnote.exe ./app
```

> 編譯入口在 `./app`(所有 `.go` 都在那裡),產出的 `yehnote.exe` 落在專案根目錄,直接雙擊就跑。

---

## 快速上手

### 1. 啟動

雙擊 `yehnote.exe` → 跳出 **Yehnote 控制台** 視窗。視窗自動啟動服務、自動偵測就緒、顯示綠燈。

### 2. 開啟筆記

點視窗中的 **「📒 開啟筆記」** → 用你的預設瀏覽器打開 `http://localhost:8080`。

### 3. 第一個帳號

第一個註冊的人**自動成為管理員**(不需要其他人核准)。

之後新註冊的人會被列入「待核准」,管理員到 `/admin` 點「核准」才能登入。

### 4. 建立筆記

在筆記頁:
- 左欄上方 **「＋ 新筆記 ▾」** 點下拉,選一個範本(空白 / LaTeX / Mermaid / 程式碼 / 學習 / 會議 / 投影片 / 表格 / **全功能展示**)
- 標題自動聚焦,直接打字
- 內容自動每 800ms 儲存一次
- 拖入或 `Ctrl+V` 貼圖直接上傳

### 5. 共享筆記本

滑鼠移到自己的筆記本上 → 出現 ⚙(管理共享)
- 輸入對方帳號 + 選擇 📖 唯讀 / ✎ 可編輯
- 對方下次重整就會在自己的左欄看到該筆記本(有 `@你` 徽章)

---

## 使用方式

### 控制台視窗

雙擊 `yehnote.exe` 跳出的視窗(WebView2 原生視窗)。

| 按鈕 | 行為 |
|---|---|
| 📒 **開啟筆記** | 用預設瀏覽器打開首頁(已登入過的 Edge / Chrome cookie 會帶過去) |
| 🛠 **管理頁** | 直接打開 `/admin` |
| 📋 **logs 資料夾** | 開啟 `data/logs/` |
| 🔁 **重新啟動** | 停 server child + 重啟 |
| ⏹ **停止服務** | 只停 server,視窗保留 |
| 💾 **備份 data** | 把 `data/` 整個打包成時間戳 zip |
| 🗑 **重設(清除全部)** | 自動備份再清空 `data/`,再重啟。雙重確認。 |
| ✕ **結束控制台** | 停服務 + 關視窗 + 程序退出 |

狀態每 **2.5 秒**自動更新。

### 網頁介面

```
┌─────────── topnav ─────────────────────────────────┐
│ Yehnote   筆記  我的部落格  管理  @yehyeh   登出   │
├──────┬────────────┬────────────────────────────────┤
│      │            │                                │
│ 左欄 │ 中欄列表   │ 編輯器                         │
│ 導航 │ (依視圖)   │ (Vditor)                       │
│      │            │                                │
│ 📝   │ ┌─新筆記─┐ │ ┌─標題─[筆記本▼][🔒▼][☆][🗑]┐│
│ ⭐   │ │ + 新筆 │ │ │ 標籤:#tag1 #tag2  [分享連結]│
│      │ │  記 ▾  │ │ ├──────────────────────────────┤
│ 筆記本│ └────────┘ │ │ Vditor 編輯區 + 即時預覽     │
│ - NB1│ [搜尋全文] │ │                              │
│ - NB2│            │ │                              │
│      │ 筆記列表   │ │                              │
│ 標籤 │ - Note 1   │ │                              │
│      │ - Note 2   │ │                              │
│ 🗑廢紙│            │ │                              │
└──────┴────────────┴─└──────────────────────────────┘
```

#### 編輯器主要功能

- **LaTeX**:`$x^2$`(行內)、`$$\int_a^b f(x)\,dx$$`(區塊)
- **Mermaid**:```` ```mermaid graph LR ... ``` ````
- **貼圖**:Ctrl+V 直接從剪貼簿貼,自動上傳到 `data/users/{你}/attachments/`,以 SHA256 內容定址,自動去重
- **可見度**:🔒 私人 / 🔗 連結 / 🌐 公開(右上下拉)
- **加星**:☆ 點擊變 ★(可在「加星筆記」視圖快速找到)
- **刪除**:移到廢紙簍(可復原 / 永久刪除)
- **頂部按鈕**:
  - 👁 **瀏覽** — 全螢幕閱讀模式(滾輪縮放,Esc 退出)
  - ▶ **播放** — 投影片模式(`---` 切水平、`----` 切垂直)
  - ❓ — Markdown / LaTeX / Mermaid 速查表

#### 鍵盤快捷鍵

| 快捷鍵 | 動作 |
|---|---|
| `Ctrl+S` | 立即儲存 |
| `Ctrl+K` 或 `/` | 聚焦搜尋框 |
| `Esc` | 關閉對話框 / 退出瀏覽 |

### 指令列工具(ctl)

從 cmd / PowerShell:

```powershell
.\yehnote.exe ctl <subcommand>
```

| 類別 | 指令 |
|---|---|
| **服務** | `status` / `start` / `stop` / `restart` / `serve`(supervisor 模式) |
| **使用者** | `user list` / `user info <name>` / `user approve <name>` / `user reject <name>` / `user promote <name>` / `user demote <name>` / `user delete <name>` / **`user reset-password <name>`**(密碼救星) |
| **筆記** | `note list <user>` / `note export <user> --to=<dir>` / `note purge-trash --days=30` |
| **Log** | `logs --tail=100` / `logs -f` |
| **診斷** | `doctor`(8 項健康檢查) |
| **備份** | `backup [--to=<file>]` / `restore <file.zip>` |
| **清理** | `clean sessions` / `clean orphan-files` |
| **設定** | `config show` / `config set port 9000` / `config get port` |

⚠️ ctl 從 cmd.exe 跑最穩(PowerShell pipe + windowsgui binary 在某些情境下輸出可能截斷)。

---

## 設定 config.yaml

```yaml
server:
  host: "0.0.0.0"        # 監聽介面(0.0.0.0 = 全部)
  port: 8080             # 埠號

storage:
  data_dir: "./data"     # 資料根目錄

site:
  name: "Yehnote"        # 顯示在頁面上的站名
  base_url: "http://localhost:8080"   # 用於 RSS 等絕對連結

registration:
  mode: "approval"       # approval | invite | open
                         # approval = 註冊後等管理員核准
                         # invite   = (未實作)
                         # open     = 註冊即可登入(開放網站才用)
```

修改後**重啟服務**(控制台 → 🔁 重新啟動)生效。

---

## 程式碼架構

### 目錄結構

根目錄只有**執行檔、設定、文件、runtime 資料**。所有原始碼都在 `app/` 底下。

```
YehNote/
├── yehnote.exe                ← 編譯產物(雙擊就是它)
├── config.yaml                ← 使用者設定(可在控制台 ⚙ 設定 修改)
├── README.md / CLAUDE.md      ← 文件
├── go.mod / go.sum
├── .gitignore
│
├── data/                      ← 執行時自動建立(預設 .gitignore)
│   ├── yehnote.db             SQLite(WAL 模式)
│   ├── yehnote.pid            PID 檔
│   ├── logs/
│   │   ├── yehnote-2026-MM-DD.log    每日 server 主 log
│   │   └── tray-server.log           GUI 子服務 stdio 重導
│   └── users/{name}/
│       ├── notes/{id}.md             筆記原始 Markdown
│       └── attachments/{sha256}.{ext}  圖片(內容定址,自動去重)
│
└── app/                       ← 全部原始碼在這
    ├── main.go                入口 + dispatch + runServer + 路由註冊
    ├── config.go              config.yaml 解析
    ├── store.go               SQLite 連線 + migrations(v1/v2/v3)
    ├── auth.go                使用者 / session / argon2id / 中介層
    ├── notes.go               筆記 CRUD + FTS + 上傳 + 共享存取
    ├── notebooks.go           筆記本 + 共享(notebook_shares)
    ├── tags.go                標籤
    ├── markdown.go            goldmark 渲染 + bluemonday 過濾 + 預覽截字
    ├── handlers.go            所有 HTTP handler
    ├── note_templates.go      9 種新筆記範本內容
    ├── templates.go           embed.FS 載入 web/templates/*.html
    ├── icon.go                程式內生成 16×16 ICO
    │
    ├── ctl.go                 ctl 主分派 + 互動文字選單
    ├── ctl_service.go         status / start / stop / restart / serve
    ├── ctl_user.go            使用者管理(reset-password 等)
    ├── ctl_logs.go            Log tail / follow
    ├── ctl_doctor.go          8 項健康檢查
    ├── ctl_backup.go          zip 備份 / 還原
    ├── ctl_misc.go            config / clean / note 子指令
    ├── ctl_helpers.go         humanizeDuration 等
    ├── ctl_detach_windows.go  Windows 子程序旗標 + OpenProcess 存活檢查
    ├── ctl_detach_other.go    非 Windows fallback
    │
    ├── gui_windows.go         WebView2 控制台視窗 + 子服務管理(GUI)
    ├── gui_html_windows.go    控制台的內嵌 HTML(設定對話框、按鈕)
    ├── gui_other.go           非 Windows fallback 到 ctlInteractive
    ├── console_attach_windows.go  AttachConsole 鉤子
    ├── console_windows.go     (server)Windows console UTF-8 設定
    │
    └── web/                   ← embed 進 binary,**不在這修改不會生效**
        ├── templates/         html/template
        │   ├── _layout.html
        │   ├── login.html / register.html / pending.html
        │   ├── app.html       ★ 主編輯器(Vditor + 共享 UI 等)
        │   ├── admin.html / admin_user_notes.html
        │   ├── public_note.html / profile.html
        │   └── play.html      (投影片獨立 HTML,自定 base)
        └── static/
            ├── app.css        主樣式
            └── favicon.svg
```

> **執行時** yehnote.exe 在工作目錄(通常是專案根)讀 `config.yaml`、寫 `data/`。`app/` 與 `app/web/` 是**編譯時資產**,執行檔不再讀取它們。

### 主要模組

#### `main.go`
- `main()` 分派:
  - `serve` → `runServer()`
  - `ctl ...` → `runCtl(args)`
  - `console` → 文字互動控制台
  - 無參數 → `runGUI()`(WebView2 視窗)
- `runServer()` 啟動 HTTP server,寫 PID,設定檔案 logging,registerRoutes,Graceful shutdown
- `printStartupBanner()` / `lanIPv4s()` 等共用工具

#### `auth.go`
- 使用者結構 + DB CRUD(create / get / update status / role / delete)
- session(32-byte hex,30 天)
- **argon2id**(memory 64MB / time 1 / parallelism 4)
- middleware:`loadUserMiddleware`、`requireApproved`、`requireAdmin`

#### `notes.go`
- `Note` 結構含 transient 欄位(Permission、OwnerUsername)
- **`noteAccess(viewerID, noteID)`** — 回傳 (note, owner, perm) 三元組
  - perm 為 `"owner"` / `"write"` / `"read"` / `""`
- CRUD + FTS5 索引同步
- `listNotes` 對 `view=notebook:ID` 做共享白名單檢查
- 圖片上傳:SHA256 內容定址(自動去重)

#### `notebooks.go`
- 基本 CRUD
- **`listAccessibleNotebooks(userID)`** — 自有 + 別人分享給我的(各帶 permission 欄位)
- **`notebook_shares` 管理**:`upsertNotebookShare` / `removeNotebookShare`
- **`notebookAccess(viewerID, notebookID)`** — 回傳 perm + ownerID

#### `markdown.go`
- `renderMarkdown(md)` — goldmark(GFM、footnote、definition list、autoid)+ bluemonday(允許 `language-*` class、heading id、data-*)
- `mdToPreview(md, n)` — 把 Markdown 變純文字摘要(剝除程式碼、表格、HR、數學、emphasis…),供 profile / RSS

#### GUI(僅 Windows)
- `gui_windows.go` 用 [`github.com/jchv/go-webview2`](https://github.com/jchv/go-webview2) 建立 WebView2 視窗,bind 8 個 Go 函式給 HTML 呼叫(start / stop / restart / openNotes / openAdmin / openLogs / backup / **reset** / quit)
- `gui_html_windows.go` 內嵌的純 HTML+CSS+JS 控制台,輪詢 status 每 2.5 秒
- 子服務(`yehnote.exe serve --no-browser`)以 `CREATE_NO_WINDOW` 旗標 spawn,stdio 重導到 `data/logs/tray-server.log`

#### CTL
- `ctl.go` 分派 + 互動選單(可選擇從 GUI 用 `yehnote.exe console` 觸發)
- 各 ctl_*.go 對應一類子指令
- DB 連線用 read-friendly DSN(無 migration 嘗試,避免與運行中的 server 鎖衝突)

### 資料庫 schema

走 `PRAGMA user_version` 漸進式 migration,新版自動套用。

#### v1
- `users(id, username, email, password_hash, role, status, created_at)`
- `sessions(id, user_id, created_at, expires_at)`
- `notes(id, user_id, title, visibility, slug, created_at, updated_at)`
- `notes_fts` USING fts5(note_id, user_id, title, content,**tokenize='trigram'**)

#### v2
- `notebooks(id, user_id, name, parent_id, sort_order, created_at, updated_at)`
- `notes` 增 `notebook_id, is_starred, is_trashed, trashed_at`
- `tags(id, user_id, name)` + `note_tags(note_id, tag_id)`

#### v3
- `notebook_shares(notebook_id, user_id, permission, created_at)`
  - `permission` ∈ `{read, write}`
  - PRIMARY KEY (notebook_id, user_id)
  - 兩個 FK 都 `ON DELETE CASCADE`

### HTTP 路由總覽

```
GET    /                                  → home(redirect to login or notes)
GET    /healthz                           → "ok"
GET    /register / POST /register
GET    /login    / POST /login            session cookie
POST   /logout
GET    /pending                           等候核准頁

GET    /n/{id}                            單篇公開頁(admin/owner 跨權限)
GET    /p/{id}                            投影片(reveal.js)
GET    /{at_username}                     /@user 個人主頁
GET    /feed/{username}                   RSS 2.0 feed

GET    /static/...                        static files (embed)

GET    /notes                  required   主編輯器(空)
GET    /notes/{id}             required   主編輯器(載入該篇)

GET    /api/notes              required   list(view=all|starred|notebook:|tag:|trash|unfiled)
POST   /api/notes              required   create
GET    /api/notes/{id}         required   read(noteAccess)
PUT    /api/notes/{id}         required   update(read=403, write 受限欄位)
DELETE /api/notes/{id}         required   永久刪除(限廢紙簍)
POST   /api/notes/{id}/star    required
POST   /api/notes/{id}/trash   required
POST   /api/notes/{id}/restore required
GET    /api/search?q=          required   FTS5 trigram

POST   /api/upload             required   Vditor 圖片上傳格式
GET    /attachments/{user}/{file}         附件直接服務

GET    /api/notebooks          required   list(自有 + 他人共享)
POST   /api/notebooks          required
PUT    /api/notebooks/{id}     required
DELETE /api/notebooks/{id}     required

GET    /api/notebooks/{id}/shares                   list shares(僅擁有者)
POST   /api/notebooks/{id}/shares                   add(body: {username, permission})
DELETE /api/notebooks/{id}/shares/{user_id}         remove

GET    /api/tags               required
GET    /api/counts             required   sidebar badges

GET    /admin                  admin only
GET    /admin/users/{id}/notes admin only
POST   /admin/users/{id}/reset-password    admin only
POST   /admin/users/{id}/{action}          admin only
       action ∈ approve|reject|promote|demote|delete
```

---

## 權限模型

### 帳號狀態與角色

| 維度 | 值 |
|---|---|
| 角色 (`role`) | `user` / `admin` |
| 狀態 (`status`) | `pending` / `approved` / `rejected` |

第一個註冊者自動為 `(admin, approved)`,其餘為 `(user, pending)` 等候核准。

### 系統防護

- 不能對自己 demote / reject / delete
- 至少保留一位 `(admin, approved)`(防誤把唯一管理員打掉)
- 重設密碼會清掉該帳號**所有 sessions**(強制其他裝置登出)

### 筆記層級可見度

| Visibility | 誰看得到 | URL |
|---|---|---|
| 🔒 `private` | 只有作者(+ admin moderation) | `/notes/{id}` 編輯頁 |
| 🔗 `shared` | 任何拿到 `/n/{id}` 連結的人 | `/n/{id}` |
| 🌐 `public` | 任何人 + 列在 `/@username` | 同上 + `/@username` |

### 筆記本層級共享(白名單)

擁有者管理 `notebook_shares` 表:每個項目有 `(notebook_id, user_id, permission)`。

| permission | 可讀 | 可改標題/內容 | 可改可見度 / 移到別本 / 設標籤 / 加星 / 刪除 |
|---|---|---|---|
| (無) | ✗ | ✗ | ✗ |
| `read` | ✓ | ✗ | ✗ |
| `write` | ✓ | ✓ | ✗(僅擁有者可) |

被共享者在自己的左欄看到該筆記本,有不同 icon(📂/📖)和 `@擁有者` 徽章。

### Admin 跨權限(moderation)

- 在 `/admin` 點某使用者的「📋 查看筆記」可看該帳號**所有**筆記(含 🔒 私人 + 🗑 廢紙簍)
- 點「查看 →」會走 `/n/{id}`,server 對 admin 放行所有可見度

---

## 開發

### 編譯

```powershell
# Windows GUI 模式(雙擊不彈 console)
go build -ldflags "-H windowsgui -s -w" -o yehnote.exe ./app

# Console 模式(雙擊會跳 console,適合除錯 — 看得到 panic stack)
go build -o yehnote-debug.exe ./app
```

`./app` 是 main package 的位置。`-s -w` 把 debug 資訊去掉縮 binary。

### 加 migration

在 `app/store.go` 的 `migrations` 陣列**追加**(切勿修改既有 v1/v2/v3):

```go
var migrations = []string{
    `... v1 ...`,
    `... v2 ...`,
    `... v3 ...`,
    // v4 — 你的新欄位 / 表
    `
ALTER TABLE notes ADD COLUMN xxx ...;
CREATE TABLE IF NOT EXISTS yyy (...);
`,
}
```

`PRAGMA user_version` 會自動升到 4,既有部署平滑升級。

### 加 ctl 子指令

1. 在 `app/ctl.go` 的 `runCtl` switch 加 case
2. 寫 `ctlNew()` 函式(參考 `app/ctl_user.go`)
3. 在 `ctlHelp` 表格加說明

### 改 GUI HTML

直接改 `app/gui_html_windows.go` 內的 `controlPanelHTML`(用 raw string,純 HTML+CSS+JS),重編譯。Bind 新 Go 函式則改 `app/gui_windows.go`。

### 改網頁前端 / CSS

`app/web/templates/*.html` 與 `app/web/static/app.css` — 透過 `//go:embed` 編進 binary。**改完要重新編譯** `yehnote.exe` 才會生效。

---

## 疑難排解

### 控制台視窗開不出來

**原因**:Windows 太舊,沒有 Edge WebView2 runtime。

**解決**:[安裝 WebView2 Evergreen Standalone](https://developer.microsoft.com/en-us/microsoft-edge/webview2/) 後再試,或從 cmd 跑 `yehnote.exe console` 走文字介面。

### 雙擊 .exe 跳 console 而非視窗

代表 binary 編譯時沒帶 `-H windowsgui`,重編:
```powershell
go build -ldflags "-H windowsgui -s -w" -o yehnote.exe .
```

### 服務啟動失敗 / 連線被拒

看 `data/logs/tray-server.log`(GUI 啟動的子服務 stdio)和 `data/logs/yehnote-YYYY-MM-DD.log`(Go log),裡面會有 panic / 錯誤。

或從 cmd 直接跑 `yehnote.exe serve` 看即時輸出。

### 忘記管理員密碼

```powershell
.\yehnote.exe ctl user reset-password 你的帳號
```
互動詢問新密碼(輸入時隱藏),重設後該帳號所有 session 失效,新密碼即刻生效。

### 全文檢索找不到中文

確認 DB schema 是 v3(`yehnote.exe ctl doctor` 會顯示「資料庫 schema 版本 v3」)。FTS5 用 `trigram` tokenizer,中文要至少 3 個連續字才能命中(SQLite 限制)。

### 想全部清掉重來

控制台視窗 → **🗑 重設**(會自動先打包成 zip 備份再清空)。

或手動:
```powershell
.\yehnote.exe ctl stop
Move-Item data data.bak
.\yehnote.exe
```

---

## 授權

(自行決定)

## 致謝

- [modernc.org/sqlite](https://modernc.org/sqlite) — 純 Go SQLite
- [Vditor](https://github.com/Vanessa219/vditor) — Markdown 編輯器
- [KaTeX](https://katex.org) — 數學公式渲染
- [Mermaid](https://mermaid.js.org) — 圖表
- [reveal.js](https://revealjs.com) — 投影片
- [goldmark](https://github.com/yuin/goldmark) + [bluemonday](https://github.com/microcosm-cc/bluemonday) — Markdown → safe HTML
- [go-webview2](https://github.com/jchv/go-webview2) — Windows 原生視窗
