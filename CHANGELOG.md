# Changelog

Yehnote 的版本紀錄。格式遵循 [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),版本號遵循 [SemVer](https://semver.org/lang/zh-TW/)。

## [Unreleased]

### Added
- Access log 加入使用者識別:每筆請求紀錄包含 `@username`(匿名為 `-`),方便追蹤誰做了什麼
- 結構化事件 log:登入成功 / 登入失敗 / 註冊 / 管理員動作(核准/拒絕/升降/刪除)/ 重設密碼 / 筆記本共享變更 都會寫獨立 INFO/WARN log 行
- **30 天 log 自動 rotation**:server 啟動時掃 `data/logs/yehnote-YYYY-MM-DD.log`,超過 30 天的自動刪除
- `data/logs/tray-server.log`(GUI 子服務 stdio)檔案大於 **5 MB** 時,GUI 啟動會把舊檔搬成 `.old.log` 後重開新檔
- CHANGELOG.md

### Changed
- log 格式從 `[ip] status method path (dur)` 改成 `ip @user method path -> status (dur)`,可讀性更好

---

## [0.1.0] — 2026-05-02

### 首發

#### 主要功能

- **原生 GUI 控制台**(Edge WebView2)— 雙擊 `yehnote.exe` 跳出視窗,有 start / stop / 設定 / 備份 / 重設 按鈕
- **Vditor 編輯器** + LaTeX (KaTeX) + Mermaid 圖表 + Ctrl+V 貼圖
- **SQLite + FTS5** trigram tokenizer(中英文全文檢索)
- 筆記本(可巢狀)+ 標籤 + 加星 + 廢紙簍(軟刪除)
- **三級可見度**:🔒 私人 / 🔗 連結分享 / 🌐 公開
- **筆記本共享**:擁有者可加白名單,read / write 兩種權限,跨帳號
- **個人主頁** `/@username` + **RSS feed** `/feed/username`
- **投影片模式**:reveal.js,`---` 切水平、`----` 切垂直
- 多管理員、忘記密碼救星(`ctl user reset-password`)、admin 跨權限 moderation
- 9 種新筆記範本(空白 / 全功能展示 / LaTeX / Mermaid / 程式碼 / 學習 / 會議 / 投影片 / 表格)

#### Schema

- v1:users / sessions / notes / `notes_fts`(trigram)
- v2:notebooks / tags / note_tags;notes 加 notebook_id / is_starred / is_trashed
- v3:notebook_shares(read / write 白名單)

#### CTL 指令

- 服務:status / start / stop / restart / serve(supervisor)
- 使用者:list / info / approve / reject / promote / demote / delete / **reset-password**
- 筆記:list / export / purge-trash
- backup / restore / clean / config / doctor / logs

#### 系統需求

- Windows 10 21H2+ 或 Windows 11
- Edge WebView2 runtime(Win10 21H2+ 與 Win11 預先內建)

---

## 連結

- [Repo](https://github.com/yehyoung/yehnote)
- [v0.1.0 Release](https://github.com/yehyoung/yehnote/releases/tag/v0.1.0)
- [README](README.md)
