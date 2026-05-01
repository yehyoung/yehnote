package main

// NoteTemplate represents a starter template offered when creating a new note.
type NoteTemplate struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

var noteTemplates = []NoteTemplate{
	{
		Key: "blank", Label: "空白",
		Title: "未命名筆記", Content: "# 未命名筆記\n\n",
	},
	{
		Key: "all", Label: "✨ 全功能展示",
		Title: "Yehnote 全功能展示",
		Content: "# Yehnote 全功能展示\n\n" +
			"> 這份範本一次示範所有支援的語法,切到 👁 瀏覽 模式看實際渲染效果。\n\n" +
			"## 1. 文字格式\n\n" +
			"**粗體**、*斜體*、~~刪除線~~、`inline code`、==標記文字==\n\n" +
			"## 2. 清單\n\n" +
			"無序:\n" +
			"- 項目 A\n" +
			"  - 子項目\n" +
			"- 項目 B\n\n" +
			"有序:\n" +
			"1. 第一\n" +
			"2. 第二\n" +
			"3. 第三\n\n" +
			"待辦:\n" +
			"- [x] 完成的事\n" +
			"- [ ] 未完成的事\n\n" +
			"## 3. 引用\n\n" +
			"> 這是一段引用文字。\n" +
			"> 可以多行,常用來引用名言或文獻。\n\n" +
			"## 4. 連結\n\n" +
			"[Yehnote 首頁](http://localhost:8080) · [GitHub](https://github.com)\n\n" +
			"## 5. 程式碼\n\n" +
			"行內程式碼:`fmt.Println(\"Hi\")`\n\n" +
			"區塊程式碼:\n\n" +
			"```go\npackage main\n\nimport \"fmt\"\n\nfunc fibonacci(n int) int {\n    if n < 2 {\n        return n\n    }\n    return fibonacci(n-1) + fibonacci(n-2)\n}\n\nfunc main() {\n    fmt.Println(fibonacci(10))\n}\n```\n\n" +
			"## 6. 表格\n\n" +
			"| 語法 | 用途 | 範例 |\n" +
			"| :--- | :---: | ---: |\n" +
			"| `# 標題` | 標題 | H1 |\n" +
			"| `**粗**` | 粗體 | 粗體 |\n" +
			"| `$x^2$` | 數學 | $x^2$ |\n\n" +
			"## 7. LaTeX 數學公式\n\n" +
			"行內公式:愛因斯坦 $E = mc^2$、二次方程式 $x = \\dfrac{-b \\pm \\sqrt{b^2 - 4ac}}{2a}$\n\n" +
			"區塊公式:\n\n" +
			"$$\\sum_{i=1}^{n} i = \\dfrac{n(n+1)}{2}$$\n\n" +
			"$$\\int_{-\\infty}^{\\infty} e^{-x^2}\\,dx = \\sqrt{\\pi}$$\n\n" +
			"矩陣:\n\n" +
			"$$\n\\begin{pmatrix} 1 & 0 \\\\ 0 & 1 \\end{pmatrix}\n$$\n\n" +
			"邏輯與集合:$\\forall x \\in \\mathbb{R},\\ x^2 \\geq 0$、$A \\subseteq B \\Rightarrow A \\cup B = B$\n\n" +
			"## 8. Mermaid 圖表\n\n" +
			"### 流程圖\n\n" +
			"```mermaid\ngraph LR\n    A[輸入] --> B{驗證}\n    B -->|通過| C[處理]\n    B -->|失敗| D[錯誤]\n    C --> E[輸出]\n```\n\n" +
			"### 循序圖\n\n" +
			"```mermaid\nsequenceDiagram\n    使用者->>+伺服器: 請求\n    伺服器-->>-使用者: 回應\n```\n\n" +
			"### 甘特圖\n\n" +
			"```mermaid\ngantt\n    title 排程\n    dateFormat YYYY-MM-DD\n    section 階段一\n    設計  :a1, 2026-05-01, 7d\n    實作  :a2, after a1, 14d\n```\n\n" +
			"## 9. 水平線\n\n" +
			"---\n\n" +
			"## 結語\n\n" +
			"以上展示 Yehnote 支援的全部語法。試試切換 **👁 瀏覽** 看實際渲染,或按 **❓** 看完整速查表。\n",
	},
	{
		Key: "latex", Label: "📐 LaTeX 數學公式",
		Title: "數學公式範本",
		Content: "# 數學公式範本\n\n" +
			"## 行內公式\n\n" +
			"愛因斯坦質能方程式:$E = mc^2$\n\n" +
			"二次方程式的解:$x = \\dfrac{-b \\pm \\sqrt{b^2 - 4ac}}{2a}$\n\n" +
			"## 區塊公式\n\n" +
			"$$\\sum_{i=1}^{n} i = \\dfrac{n(n+1)}{2}$$\n\n" +
			"$$\\int_{-\\infty}^{\\infty} e^{-x^2}\\,dx = \\sqrt{\\pi}$$\n\n" +
			"## 矩陣\n\n" +
			"$$\n\\begin{pmatrix} a & b \\\\ c & d \\end{pmatrix}\n$$\n\n" +
			"## 邏輯與集合符號\n\n" +
			"- 全稱:$\\forall x \\in \\mathbb{R},\\ x^2 \\geq 0$\n" +
			"- 存在:$\\exists y \\in \\mathbb{N}$\n" +
			"- 子集:$A \\subseteq B$\n" +
			"- 聯集 / 交集:$A \\cup B$、$A \\cap B$\n" +
			"- 等價:$P \\Leftrightarrow Q$\n",
	},
	{
		Key: "mermaid", Label: "📊 Mermaid 圖表",
		Title: "圖表範本",
		Content: "# 圖表範本\n\n" +
			"## 流程圖\n\n" +
			"```mermaid\ngraph TD\n    A[開始] --> B{條件?}\n    B -->|是| C[執行 A]\n    B -->|否| D[執行 B]\n    C --> E[結束]\n    D --> E\n```\n\n" +
			"## 循序圖\n\n" +
			"```mermaid\nsequenceDiagram\n    使用者->>+前端: 提交表單\n    前端->>+後端: POST /api\n    後端-->>-前端: 200 OK\n    前端-->>-使用者: 顯示成功\n```\n\n" +
			"## 類別圖\n\n" +
			"```mermaid\nclassDiagram\n    class Note {\n        +id: string\n        +title: string\n        +save()\n    }\n```\n\n" +
			"## 甘特圖\n\n" +
			"```mermaid\ngantt\n    title 專案排程\n    dateFormat YYYY-MM-DD\n    section 開發\n    設計      :a1, 2026-05-01, 7d\n    實作      :a2, after a1, 14d\n    測試      :a3, after a2, 5d\n```\n",
	},
	{
		Key: "code", Label: "💻 程式碼片段",
		Title: "程式碼筆記",
		Content: "# 程式碼筆記\n\n" +
			"## Go\n\n" +
			"```go\npackage main\n\nimport \"fmt\"\n\nfunc main() {\n    fmt.Println(\"Hello, Yehnote!\")\n}\n```\n\n" +
			"## Python\n\n" +
			"```python\ndef fibonacci(n):\n    a, b = 0, 1\n    for _ in range(n):\n        a, b = b, a + b\n    return a\n\nprint(fibonacci(10))\n```\n\n" +
			"## JavaScript\n\n" +
			"```js\nconst fib = n => n < 2 ? n : fib(n - 1) + fib(n - 2);\nconsole.log(fib(10));\n```\n\n" +
			"## Shell\n\n" +
			"```bash\nfor f in *.md; do\n    echo \"處理 $f\"\ndone\n```\n",
	},
	{
		Key: "study", Label: "📚 學習筆記",
		Title: "學習筆記",
		Content: "# 主題名稱\n\n" +
			"> **日期**:\n" +
			"> **章節**:\n" +
			"> **參考**:書名 / 連結\n\n" +
			"## 重點摘要\n\n" +
			"- 第一點\n" +
			"- 第二點\n\n" +
			"## 詳細內容\n\n" +
			"### 概念 1\n\n" +
			"說明...\n\n" +
			"### 概念 2\n\n" +
			"說明...\n\n" +
			"## 範例\n\n" +
			"```\n範例程式或公式\n```\n\n" +
			"## 我的想法 / 延伸\n\n" +
			"- ...\n\n" +
			"## 待解決問題\n\n" +
			"- [ ] 問題 1\n" +
			"- [ ] 問題 2\n",
	},
	{
		Key: "meeting", Label: "🗒 會議記錄",
		Title: "會議記錄",
		Content: "# 會議記錄\n\n" +
			"**日期 / 時間**:\n" +
			"**地點**:\n\n" +
			"## 與會者\n\n" +
			"- @姓名1\n" +
			"- @姓名2\n\n" +
			"## 議程\n\n" +
			"1. 議題一\n" +
			"2. 議題二\n\n" +
			"## 討論摘要\n\n" +
			"### 議題一\n\n" +
			"- 結論:\n" +
			"- 待辦:\n\n" +
			"### 議題二\n\n" +
			"- 結論:\n" +
			"- 待辦:\n\n" +
			"## 下一步\n\n" +
			"- [ ] 任務 A(負責人:@xxx,期限:)\n" +
			"- [ ] 任務 B\n",
	},
	{
		Key: "slides", Label: "🎞 投影片",
		Title: "我的簡報",
		Content: "# 標題投影片\n\n副標題或作者\n\n---\n\n## 大綱\n\n- 第一節:背景\n- 第二節:核心觀念\n- 第三節:範例\n- 第四節:結論\n\n---\n\n## 第一節:背景\n\n用 `---` 切換到下一張水平投影片。\n用 `----` 切換到下層垂直投影片。\n\n----\n\n## 背景延伸\n\n這是一張垂直投影片(從上一張按 ↓ 進入)。\n\n----\n\n## 背景小結\n\n再按 ↓ 看下一張。\n\n---\n\n## 第二節:核心觀念\n\n支援 LaTeX:$E = mc^2$\n\n區塊公式:\n\n$$\\sum_{i=1}^{n} i = \\dfrac{n(n+1)}{2}$$\n\n---\n\n## Mermaid 圖表\n\n```mermaid\ngraph LR\n    A[輸入] --> B{判斷}\n    B -->|是| C[做事]\n    B -->|否| D[結束]\n```\n\n---\n\n## 程式碼\n\n```go\nfunc fib(n int) int {\n    if n < 2 { return n }\n    return fib(n-1) + fib(n-2)\n}\n```\n\n---\n\n## 結論\n\n- 重點 1\n- 重點 2\n- 重點 3\n\n> 在編輯模式按 **▶ 播放** 開始放映。按 `F` 全螢幕、`S` 看講者模式。\n",
	},
	{
		Key: "table", Label: "📋 表格",
		Title: "表格範本",
		Content: "# 表格範本\n\n" +
			"## 基本表格\n\n" +
			"| 欄位 1 | 欄位 2 | 欄位 3 |\n" +
			"| --- | --- | --- |\n" +
			"| A1 | B1 | C1 |\n" +
			"| A2 | B2 | C2 |\n\n" +
			"## 對齊(左/中/右)\n\n" +
			"| 左對齊 | 置中 | 右對齊 |\n" +
			"| :--- | :---: | ---: |\n" +
			"| foo | bar | 123 |\n" +
			"| longer text | mid | 4567 |\n\n" +
			"## 任務清單\n\n" +
			"- [x] 已完成項目\n" +
			"- [ ] 進行中項目\n" +
			"- [ ] 待辦項目\n",
	},
}
