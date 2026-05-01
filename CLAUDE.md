# CLAUDE.md

> 給 Claude Code / 其他 AI 助手在這個 repo 工作時的快速指南。
> 詳細功能與使用方式請看 [README.md](README.md)。

---

## 一句話介紹

Yehnote = 自架 Markdown 筆記網站 + 原生 GUI 控制台,單一 Windows .exe(~15 MB),純 Go(無 CGO),SQLite + FTS5。

## 編譯

```powershell
# 主要用法(Windows GUI 模式,雙擊不彈 console)
go build -ldflags "-H windowsgui -s -w" -o yehnote.exe ./app

# Debug(console 模式,可見 panic stack)
go build -o yehnote-debug.exe ./app
```

入口 = `app/main.go`。所有 `.go` 都在 `app/` 一個 package main。

## 執行模式

| 指令 | 行為 |
|---|---|
| `yehnote.exe`(無參數,雙擊) | **GUI 模式**:WebView2 視窗,自動啟動子服務 |
| `yehnote.exe serve [--no-browser]` | 跑 HTTP server(headless,給 GUI / ctl 呼叫) |
| `yehnote.exe ctl <subcmd>` | 命令列管理(scripting / 救援) |
| `yehnote.exe console` | 純文字互動選單 |

## 程序架構

```
yehnote.exe (GUI 父程序)
  ↓ spawn (CREATE_NO_WINDOW, 無 console)
yehnote.exe serve --no-browser (子程序 = HTTP server)
  ↓ stdio 重導
data/logs/tray-server.log
```

GUI 父程序的 stdout/stderr 會丟掉(windowsgui binary 沒 console)— **想看 panic 一定要走 tray-server.log 或 yehnote-DATE.log**。

## 目錄

```
yehnote.exe          編譯產物(根目錄)
config.yaml          使用者設定
data/                runtime(.gitignore)
app/                 ★ 全部 Go 原始碼 + embed 資產
  ├─ main.go         dispatcher + runServer + 路由註冊
  ├─ *.go            業務邏輯
  └─ web/            embed 進 binary
     ├─ templates/   html/template
     └─ static/      app.css / favicon.svg
```

`docs/` 和 `Run.md` 是使用者自留的 — 不要動。

## 重要慣例

### 1. **單一 package main**

`app/` 下所有 `.go` 都是 `package main`,函式互相直接呼叫(不抽 sub-package)。
若要新拆 package,要評估跨檔引用量級。

### 2. **Build tags**

跨平台檔案分開放:
- `*_windows.go` + `//go:build windows`
- `*_other.go` + `//go:build !windows`

例如:`gui_windows.go` / `gui_other.go`、`ctl_detach_windows.go` / `ctl_detach_other.go`。

### 3. **DB schema migration**

走 `PRAGMA user_version` 漸進式。**只追加,不修改既有版本**。

```go
// app/store.go
var migrations = []string{
    `... v1 ...`,    // 不可改
    `... v2 ...`,    // 不可改
    `... v3 ...`,    // 不可改
    `... v4 (你加的) ...`,
}
```

### 4. **Note .md 檔 vs DB**

- 內容(content)= 純文字 `.md` 檔在 `data/users/{name}/notes/{id}.md`
- Metadata(title / visibility / notebook_id / tags / starred / trashed / FTS index)= DB
- 兩者要保持一致 — 改任一邊記得也改另一邊
- 寫順序:**先寫檔案**(可恢復) → **再 DB**(metadata) → **FTS index**

### 5. **權限模型(noteAccess)**

筆記讀寫**一律走 `noteAccess(viewerID, noteID)`** 取得 (note, owner, perm)。
- `owner` = 全權
- `write` = 改 title / content
- `read` = 只能讀
- `""`(空)= 無權限

修改 note handler 不要繞過此檢查。

### 6. **Embed 路徑**

`app/templates.go` 用 `//go:embed web/templates/*.html` — 路徑相對於 `.go` 檔,所以 `web/` 必須在 `app/` 底下。**不要把 `web/` 移到根目錄**。

### 7. **HTTP 路由**

集中在 `app/main.go` 的 `registerRoutes`。Go 1.22 ServeMux pattern(`GET /path/{id}`)。

注意:wildcard 必須佔整個 segment(`/{name}` 不能是 `/abc{name}`)。
歷史踩點:`/@{username}/feed.xml` 不能寫 → 改用 `/feed/{username}`。

### 8. **GUI HTML 是 embed string**

`app/gui_html_windows.go` 的 `controlPanelHTML` 是 raw string。改完要 rebuild。
**不要**改成讀外部檔(會破壞單一 .exe 的部署簡便性)。

## 常見任務

### 新增 ctl 子指令

1. `app/ctl.go` 的 `runCtl()` switch 加 case
2. 寫 `func ctlXxx(args []string)`(可放現有 `ctl_*.go` 或新 `ctl_xxx.go`)
3. `ctlHelp` 加說明列

### 新增 GUI 控制台按鈕

1. `app/gui_windows.go` 加 `w.Bind("ctlYyy", ...)`
2. `app/gui_html_windows.go` HTML 加 button + JS handler 呼叫 `window.ctlYyy()`
3. CSS 在同一個 raw string 裡

### 新增網頁路由

1. `app/handlers.go` 加 handler
2. `app/main.go` `registerRoutes` 註冊 mux pattern

### 新增資料表 / 欄位

`app/store.go` `migrations` 陣列**追加**,使用 `IF NOT EXISTS` 與 `ALTER TABLE ADD COLUMN`。

### 改 CSS / templates

`app/web/static/app.css` 或 `app/web/templates/*.html`,**重新編譯** binary。

## 已知限制 / 設計取捨

- **單一二進位**(刻意):無外部依賴,部署 = 複製 .exe + config.yaml
- **無 CGO**:純 Go,binary 大但跨架構容易,使用者不需 gcc
- **HTTP only**:預設 port 8080,沒做 TLS。對外公網應放在反代後面
- **無 CSRF token**:HTTP + SameSite=Lax cookie 折衷,LAN 用沒問題,真公網需補
- **GUI 僅 Windows**:Linux/Mac fallback 到文字 ctlInteractive
- **WebView2 依賴**:Win10 21H2+ 與 Win11 預先內建,沒有的需另裝(Microsoft 免費)
- **38 6 / 64 兩個架構皆可**:目前測試以 Windows 386 為主(使用者 Go 是 386 版)

## 給 AI 改動程式碼時的注意

1. **保持單一 .exe 部署**:不要引入新的 runtime 依賴(WebView2 已是上限)
2. **保持 schema 升級平滑**:migration 只追加,既有 v1/v2/v3 SQL 一字不改
3. **app/ 下的 web/ 不能移**:embed 路徑相對 source file
4. **不要把 *.go 拉回根目錄**:結構刻意整理過
5. **改既有 handler 行為前先 grep 是否被多處呼叫**:單一 package main 容易跨檔依賴
6. **加新依賴前 `go mod tidy` 確認 binary size 沒爆**:目前 ~15 MB 是基線
7. **改 HTML/CSS 後** rebuild,因為它們 embed 進 binary,執行時不讀檔案系統

## 救援指令(萬一服務出包)

```powershell
# 服務狀態
yehnote.exe ctl status

# 8 項健康檢查
yehnote.exe ctl doctor

# 忘記密碼救星
yehnote.exe ctl user reset-password <name>

# 看最新 log
yehnote.exe ctl logs --tail=100

# 完整重設(會自動備份)
# 從 GUI:🗑 重設按鈕
# 或手動:停服務 → 改名 data → 重啟
```
