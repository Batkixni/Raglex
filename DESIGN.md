# Raglex `DESIGN.md` — 視覺系統、互動語言與介面設計規範

> 適用版本：**Raglex v0.5.4**（Go + MyGo `v1.0.0-beta.4` 響應式原生引擎）

本文件定義 **Raglex** 的設計哲學、色彩系統、字體與間距尺度、動態物理（Motion）、MyGo 1.0 響應式互動準則、品牌識別使用規範，以及所有核心視圖的介面設計標準。  
所有 UI 變更與新功能開發皆應以此文件為準，確保全平台視覺一致、零系統雜訊與絲滑低佔用體驗。

---

## 一、設計哲學（Studio Editorial）

Raglex 是為設計師、插畫師、攝影師、剪輯師與視覺創作者打造的原生日常工作台——**素材本身才是主角，介面必須克制、沉穩、零干擾，但在每一次點選、捲動與拖曳瞬間提供高精準度的物理回饋。**

1. **純粹無彩色介面（Pure Achromatic Chrome）**：預設介面全面採用無彩度中性灰階（深色 `#111111 / #18181B / #EDEDED`、淺色 `#FFFFFF / #F4F4F5 / #18181B`），絕不混入冷藍色或玻璃霓虹高光，讓使用者作品與照片承載 100% 的色彩注意力。
2. **無邊框層次（Borderless Surface Depth）**：避免生硬框線切割畫面，以「底層畫布 → 側邊／卡片表層 → 浮起元件 → 柔和陰影」的微階明度差與極細 `1px` 分隔線（`chromeHairline`）建立空間結構。
3. **品牌識別集中於系統圖示**：標誌性的橘紅色（`#FF5C33`）保留於 App 系統圖示，介面內部則依主題預設維持高對比單色強調（`controlOn`），並允許使用者在偏好設定自由覆寫四組核心色碼或啟用毛玻璃半透明模式。
4. **物理真實、零彈跳的動態（Critically Damped Motion）**：所有位移、側邊欄開合、膠囊滑移、滾輪緩衝與拖拉排序皆採臨界阻尼彈簧（`Bounce: 0`），果斷、跟手、不晃眼。
5. **效能即體驗（Zero-Jank Reactive UI）**：透過細粒度訊號、保留節點清單（`gui.For`）、區塊化虛擬捲動與獨立卡片縮圖解碼管線，即使十萬張素材圖庫也能維持流暢捲動與極低記憶體／磁碟佔用。

---

## 二、品牌識別與 Logo 規範

Raglex 嚴格區分 **App 系統圖示（App Icon）** 與 **介面內品牌標誌（Chrome Brand Mark）** 兩種用途，不可混用：

| 資產檔案 | 用途位置 | 視覺規格 |
| :--- | :--- | :--- |
| [Logo.png](./Logo.png)（512×512）<br>[ui/app_icon.png](./ui/app_icon.png)（256×256） | 執行檔圖示、工作列／Dock、桌面捷徑、歡迎頁中央主視覺（68×68） | **深黑灰圓角方形（Squircle，超橢圓 `n = 4.6`）**，微垂直漸層 `#26262B → #111114` 搭配極細頂部邊緣微光，中央為原版銳利 Raglex 圖騰填充 **`#FF5C33`**。 |
| [ui/logo.png](./ui/logo.png)（256×256） | Windows / Linux 側邊欄左上角（20×20）、歡迎頁左上標題列（15×15）、新手教學頂欄（20×20） | **原版滿版單色標誌（Full Monochrome）**：深色模式呈現純白 `#FFFFFF`、淺色模式呈現純黑 `#000000`，不加背景框、不加陰影。 |

---

## 三、色彩系統（Color Tokens）

定義於 [ui/theme.go](./ui/theme.go)，支援在 **偏好設定 → 一般** 切換深色／淺色／跟隨系統、選用 5 套內建工作室預設、自訂 4 組核心色碼（`canvas` / `surface` / `accent` / `text`），或開啟半透明毛玻璃（Glass / Vibrancy）模式。

### 1. 預設深色模式（Studio Dark）

| Token | Hex / RGBA | 用途 |
| :--- | :--- | :--- |
| `canvas` | `#111111` | 最底層畫布與主工作區背景 |
| `surface` | `#18181B` | 側邊欄、頂部工作列、右側檢閱欄（Inspector）、設定群組卡片 |
| `surfaceRaised` | `#1F1F23` | 懸浮 Toast、下拉選單、彈窗卡片、預覽浮層 |
| `surfaceMuted` | `#27272A` | 次要按鈕、輸入框底、懸停背景 |
| `surfaceActive` | `#323236` | 按下狀態、滑條軌道底色 |
| `ink` | `#FAFAFA` | 主要標題與正文文字 |
| `inkSecondary` | `#A1A1AA` | 輔助資訊、次要圖示 |
| `inkMuted` | `#71717A` | 群組標籤、計數數字、弱化提示 |
| `inkFaint` | `#52525B` | 最弱輔助提示、空白狀態說明 |
| `controlOn` / `Accent` | `#EDEDED`（文字 `#141416`） | 主按鈕（Primary CTA）、開啟開關、滑條進度、多選勾選、焦點強調 |
| `pillTrack` / `pillActive` | `#141417` / `#2C2C31` | 分段控制軌道與共享滑動膠囊 |
| `Selection` | `rgba(255, 255, 255, 0.14)` | 文字選取、框選矩形半透明填色 |
| `danger` | `#E07A7A` | 柔和玫瑰紅（僅用於永久刪除警告、遺失檔案標記） |
| `paper` / `paperGrid` | `#141416` / `rgba(255,255,255,0.06)` | 白板畫布底色與微點陣格線 |

### 2. 預設淺色模式（Studio Light）

| Token | Hex / RGBA | 用途 |
| :--- | :--- | :--- |
| `canvas` | `#FFFFFF` | 主工作區底色 |
| `surface` | `#F4F4F5` | 側邊欄、工具列、設定區塊 |
| `surfaceRaised` | `#FFFFFF` | 卡片、彈窗、懸浮膠囊 |
| `surfaceMuted` / `surfaceActive` | `#E4E4E7` / `#D4D4D8` | 懸停與按下態 |
| `ink` / `inkSecondary` / `inkMuted` | `#18181B` / `#71717A` / `#A1A1AA` | 主次與弱化文字 |
| `controlOn` / `Accent` | `#18181B`（文字 `#FFFFFF`） | 高對比主強調色（Hover `#27272A` / Pressed `#09090B`） |
| `danger` | `#B91C1C` | 危險／永久刪除警示 |
| `paper` | `#F5F5F4` | 暖紙白板畫布底色 |

### 3. 內建工作室主題預設與毛玻璃模式

| 預設 ID | 明暗 | `canvas` | `surface` | `accent` | `text` |
| :--- | :--- | :--- | :--- | :--- | :--- |
| Default（Studio Dark） | Dark | `#111111` | `#18181B` | `#EDEDED` | `#FAFAFA` |
| `graphite` | Dark | `#18191C` | `#222428` | `#E4E4E7` | `#F4F5F7` |
| `warm` | Light | `#F6F3EE` | `#EDE8DF` | `#1F1B17` | `#1F1B17` |
| `midnight` | Dark | `#090A0D` | `#12141A` | `#FFFFFF` | `#FAFAFA` |
| `glass` | Dark + Vibrancy | `#0C0C10` | `#18181E` | `#EDEDED` | `#FAFAFA` |

- **毛玻璃模式（`ov.glass`）**：支援透明度調整（`glassAlpha` `0.25–0.96`，預設 `0.85`）；側邊欄採 `alpha × 0.78`（下限 `0.20`），表層與膠囊切換為半透明疊加層，並以極細 `chromeHairline` 維持輪廓清晰。

### 4. 樹狀導引線與標籤／資料夾識別色規則
- 標籤與資料夾支援柔和識別色（於設定頁可一鍵關閉為全中性無色風格）。
- 側邊欄子資料夾與子標籤左側使用**單一不間斷的細中性導引線**（深色 `rgba(255,255,255,0.22)`、淺色 `rgba(24,24,27,0.18)`），絕不分段、絕不隨標籤顏色染色。
- 具備子節點的項目左側固定顯示 `12×12` 向量展開／收合箭頭（`iconChevronDown` / `iconChevronRgt`）與 `20×20` 獨立點擊熱區。

---

## 四、圓角、排版與間距尺度

### 4 階圓角尺度（[ui/theme.go](./ui/theme.go)）
- `radiusControl = 12px`：按鈕、輸入框、素材卡片、分段控制軌道、側邊欄導覽列
- `radiusPanel = 16px`：浮動面板、右側檢閱欄區塊、白板預覽卡、彈出選單
- `radiusSurface = 20px`：歡迎卡、偏好設定彈窗、新手教學彈窗、標籤管理彈窗、快速跳轉彈窗
- `radiusPill = 9999px`：懸浮 Toast、標籤藥丸、圓形圖示按鈕、專注模式退出膠囊、開關軌道

### 字級層次
- **Hero Display（28px Bold，字距 `-0.5`）**：歡迎頁標題、專案頁 Hero 標題
- **Section Heading（15–16px Bold）**：彈窗頁首、設定群組與分區標題
- **Body / UI Control（12–13px）**：清單項目、按鈕、設定標籤、單行檔名（統一 `s.SingleLine(true)` 防止擠壓換行）
- **Meta / Micro（10–11px）**：素材尺寸、項目計數、側邊欄區段標頭、快捷鍵徽章

---

## 五、動態系統與 MyGo 1.0 響應式互動規範

所有動態與響應式輔助統一由 [ui/theme.go](./ui/theme.go) 與 [ui/reactive.go](./ui/reactive.go) 管理：

### 1. Motion Tokens

| Token | 參數 | 使用場景 |
| :--- | :--- | :--- |
| `springResponsive` | `Stiffness: 520, Damping: 44` | 按鈕點擊微縮放、即時觸覺回饋 |
| `springGentle` | `Stiffness: 340, Damping: 34` | 素材卡片懸停微抬與圖片微縮放 |
| `springSnappy` | `Duration: 260ms, Bounce: 0` | 開關滑塊、側邊欄拖拉排序列滑移（`Position: true`）、子樹展開 |
| `springSidebar` | `Duration: 280ms, Bounce: 0` | 側邊欄與右側檢閱欄開合寬度＋透明度過渡（`Width: true, Opacity: true`） |
| `springSmooth` | `Duration: 400ms, Bounce: 0` | 彈窗與面板切換、資料夾 ↔ 標籤水平切換（`X: ±14px`）、懸浮 Toast 進出 |
| `springMorph` | `Duration: 420ms, Bounce: 0` | 分段控制與側邊導覽的共享背景膠囊滑動（`glidingPillBg`） |
| `smoothWheelAnim` | `Duration: 150ms, Bounce: 0` | 滑鼠滾輪分段平滑捲動（`smoothScrollView` / `attachSmoothWheel`） |
| `animFast` | `160ms, easeArcStandard` | 顏色與透明度快速過渡、懸停反饋、專注模式退出膠囊 |
| `animCardFade` | `220ms, easeArcEnter` | 素材卡片進場（錯落間隔 `arcStaggerItem = 35ms`） |
| `animStandard` | `240ms, easeArcEnter` | 彈窗與視圖標準進場過渡 |

### 2. MyGo 1.0 響應式與動畫準則（必守規範）
1. **共享膠囊滑移（`glidingPillBg`）**：透過 `Transition{Animation: springMorph, Match: glidingPillMatch(group), Position: true, Size: true}` 置於選中項目首位，且外層軌道容器（如 `sidebar-nav-track`、`sb-browse-seg`）必須維持常駐掛載於 `gui.Dynamic` 之外，確保跨頁／跨項滑移穩定觸發。
2. **保留節點清單（`gui.For`）**：凡支援拖拉排序或原地更新的清單（側邊欄專案、資料夾樹、標籤樹），一律使用 `gui.For` 以穩定 ID 為鍵，並將列內容綁定於細粒度訊號（`arcNavRowReactive`）；換位時節點全程保留，自動觸發 MyGo 原生 `Position: true` 彈簧滑移且絕不中斷拖曳狀態。
3. **禁止在 `gui.Dynamic` 內呼叫 `el.Size()`**：量測元素尺寸必須提升至外層以 `settledSize(el)` 或 `gui.NewMemo`（寬度區間分階）處理，避免無窮重建或尺寸閃爍。
4. **避免 `gui.Dynamic` 內的 `Exit` 殘影重疊**：由 `gui.Dynamic` 頻繁替換的區域不掛載會與新舊節點同時疊影的 `Exit` 過渡；切換主畫面或分類窗格時優先使用 `gui.DynamicOn` 搭配 `Enter`。
5. **平滑滾輪統一封裝**：所有垂直捲動容器皆使用 `smoothScrollView(ss)`，攔截非精準滑鼠滾輪刻痕並以 `ScrollState.ScrollTo` 臨界阻尼彈簧驅動，同時保留觸控板 1:1 原生慣性手勢。

---

## 六、視窗框架、跨平台 Chrome 與響應式規範

### 1. 跨平台無邊框頂欄
- **macOS（`useMacChrome`）**：採 `TitleBarHidden` 保留原生左上角紅黃綠交通燈（透過 `macTrafficLightSpacer` 精準預留間距），將帳號與偏好設定快捷鍵置於側邊欄頂欄右側，全站快捷鍵自動顯示原生符號（`⌘ ⌥ ⇧ ⌃`）。
- **Windows / Linux**：採 `TitleBarHidden` ＋ `HideWindowButtons`，自繪 `— □ ×` 視窗控制鍵並於最大化按鈕掛載 `.MaximizeButton()` 支援 Windows 11 Snap Layouts；頂欄空白區全面掛載 `.DragWindow()`。

### 2. 三欄骨架與零 Glitch 寬度拖曳
- **左側邊欄**：預設 `240px`（拖曳範圍鎖定 `204–340px` 防止文字直排擠爆），支援工具列按鈕與 `Ctrl+B`／`⌘B` 收合；關閉時左下角浮現精簡展開按鈕。
- **右側檢閱欄（Inspector）**：預設 `316px`（拖曳範圍 `260–460px`），**未選取素材時自動完全隱藏**，選取素材或進入快速預覽時平滑展開；手動收合時右下角浮現展開按鈕。
- **固定 `1px` 分隔線 ＋ `7px` 無位移浮動握把**：側邊欄與檢閱欄交界處繪製固定 `1px` 視覺細線（`chromeHairline`），上方以絕對定位疊加 `7px` 拖曳熱區（`CursorResizeEW`），拉動全程不改變版面流寬度、無閃爍回彈。
- **頂部工作列兩段響應式降級（`workspaceBar`）**：
  - `< 920px`（`compact`）：收起縮放滑條、將文字按鈕降級為精簡圖示並縮短標題寬度（`150px`）。
  - `< 740px`（`tight`）：隱藏素材計數徽章、標題限寬 `110px`，確保右側視窗控制鍵永遠不被截斷。

### 3. 專注模式、快速跳轉與懸浮回饋
- **專注模式（Focus Mode，`Ctrl+Alt+C`）**：一鍵同時隱藏左側邊欄、頂部工作列與右側檢閱欄，讓素材畫布佔滿 100% 視窗；僅於右上角保留半透明退出膠囊（平時 `Opacity: 0.32`，懸停平滑浮現至 `0.96`）。
- **快速跳轉（Quick Goto，`Ctrl+T`／`⌘T` 或側邊欄 `⌘` 按鈕）**：類 Spotlight 模糊搜尋彈窗，支援鍵盤上下鍵與 `Enter` 即時跳轉至任一資料夾、標籤、專案、白板或篩選視圖。
- **非侵入式回饋（Floating Toast）**：匯入完成、套用標籤、複製連結、備份或同步狀態一律以底部置中懸浮膠囊提示（單行訊息 ＋ 可選 Undo 動作 ＋ `×` 關閉），自動滑出隱藏且絕不擠壓主畫面。

---

## 七、主要視圖與核心互動設計標準

### 1. 資料庫視圖（Library）
- **三種排版模式**：**Bento 雜誌拼貼**（首張焦點放大 2×2 建立視覺節奏）、**瀑布流 Masonry**（完整保留原圖長寬比）、**標準網格 Grid**（整齊對齊，便於快速比對檔名與規格）。
- **高密度低佔用虛擬化管線**：
  - 採 `240px` 區塊化捲動同步（`settledScrollY`）僅掛載可視區與預載緩衝卡片。
  - 每張卡片綁定獨立響應式位圖訊號（`bitmapSigs`），透過 **6 條背景 LIFO 優先解碼佇列**、**160 張 LRU 快取**與 **`640px` 降採樣解碼（`DecodeBitmapScaled`）**，單張縮圖載入僅重繪自身，絕不重建整頁。
  - Camera RAW（`.ARW` / `.CR3` / `.CR2` / `.NEF` / `.RAF` / `.DNG` / `.ORF` / `.RW2`）僅於捲動至可視範圍或檢視時才優先解碼內嵌預覽，兼顧速度與低記憶體上限。
- **多選、圈選與安全刪除**：空白處拖曳拉出半透明選取框；選取多筆時底部浮現批次動作條（加標籤、加入資料夾、加入專案、送到白板、批量改名、刪除）。單筆與批次刪除共用統一確認彈窗，當包含索引／捷徑檔案時提供**「同時永久刪除硬碟實體檔案」**勾選框（每次開啟強制重置為未勾選，勾選後轉為紅色警示與紅色 `永久刪除` 按鈕，並內建防誤刪資料夾保護）。
- **全格式內嵌預覽（Inline Preview）**：支援圖片、Camera RAW、影片／GIF、音訊、Markdown 與程式碼檔案直接在工作區預覽檢視。

### 2. 側邊欄雙模式導覽（Folders ↔ Tags）
- **固定區段**：全部素材、未分類／未加標籤、最近、隨機、遺失檔案（有遺失時才顯示）、標籤管理、白板列表、專案列表。
- **底部雙模式切換器（`sb-browse-seg`）**：固定於側邊欄底欄上方，透過水平滑動膠囊在 **資料夾（Folders，支援平行多資料夾階層）** 與 **標籤（Tags，支援巢狀父子標籤）** 之間平滑切換。
- **即時拖拉排序與素材投遞**：專案、資料夾與標籤皆支援將素材拖放歸類（外層 `wrap` 承接 `assetBatchDrag` 高亮邊框），以及自身列拖拉排序（內層 `btn` 承接排序拖曳，拖曳中維持 `Opacity: 0.24` 佔位並由 `gui.For` 驅動相鄰列平滑彈簧讓位）。
- **即時雲端同步進度條**：同步進行時於底部切換器上方平滑展開精簡進度條，待機時自動收合不佔空間。

### 3. 右側檢閱欄（Inspector）
- **資訊架構由上而下**：
  1. 預覽縮圖（點擊進入快速預覽）＋ 5 顆 `14px` 圓形主色盤（點擊即複製 HEX）。
  2. 可編輯的**來源標題（Source Title）**、**來源網址**（附一鍵複製完整網址按鈕）與評分星星。
  3. **點擊切換式「開啟／複製」動作選單**（嚴禁懸停誤觸展開，點擊開啟包含開啟檔案、在資料夾顯示、複製路徑等操作）。
  4. **標籤與 Laya 智慧建議**、**所屬資料夾與專案**（`+ 加入專案` 彈出選單）、**備註**與**檔案中繼資料**（尺寸、比例、格式、大小、儲存模式）。

### 4. 專案視圖（Project）與白板（Board）
- **專案頁（Project）**：簡潔現代的 Studio 版頭——大字體專案標題（28px）＋ 統計徽章 ＋ 精簡操作按鈕（編輯專案、新增白板），下方清楚呈現說明文字、關聯標籤藥丸、微型預覽白板卡片（`paintBoardMiniPreview` 即時繪製畫布內容）與專案素材庫。
- **白板（Board）**：無限平鋪點陣畫布，支援多圖自由拼貼、**多行換行文字方塊**（可調字級與標註色）、可收合懸浮工具列、虛擬化左側素材匣（避免大量素材導致閃爍或 CPU 飆升），以及一鍵開啟**置頂參考浮窗（Always-on-Top Reference Window）**。

### 5. 標籤管理（Tags View）與批量重新命名（Batch Rename）
- **標籤管理頁**：採精簡一致的扁平群組模組設計，支援展開／收合階層、調整顏色、重新命名與快速整理未分類標籤。
- **批量重新命名彈窗**：雙欄佈局——左側為可開關與排序的規則積木（模板／尋找取代／序號／大小寫），右側為即時雙欄預覽表（原檔名 → 新檔名，撞名柔和標示）；底部明確顯示影響檔案數、磁碟同步開關與執行按鈕，完成後 Toast 提供一鍵復原（Undo）。

### 6. 以圖搜圖、主色篩選與 Laya / Ollaya 智慧建議
- **色彩篩選**：工具列色輪按鈕展開精簡色系篩選條，或點選檢閱欄主色盤快速檢索相近色調。
- **以圖搜圖**：支援直接拖曳圖片進入搜尋框啟動相似搜尋，於搜尋列呈現「參考縮圖小藥丸 ＋ 相似度滑條 ＋ 模式切換（視覺像素 / 語意向量）」。
- **非強制智慧建議**：高信心度自動標記附帶輕量識別標示；中信心度建議以半透明虛線藥丸出現在 Inspector 標籤區旁，單擊套用、點 `×` 忽略。

### 7. 偏好設定（Preferences — 10 大分類扁平群組卡片）
採用「左側固定分類導覽 ＋ 右側扁平群組卡片」結構（[ui/settings.go](./ui/settings.go)）：
1. **一般（General）**：介面語言（繁體中文 / English / 日本語）、主題模式、5 套內建預設、4 組自訂色碼、毛玻璃開關與透明度、側邊欄顯示項目。
2. **快捷鍵（Shortcuts）**：全域快捷鍵自訂與一鍵重設（macOS 自動以原生符號呈現）。
3. **帳號（Account）**：Raglex Cloud 登入與用量狀態。
4. **同步與協作（Sync & Collaboration）**：零知識端對端加密（AES-256-GCM 預設開啟、顯示／複製／另存 `0o600` 金鑰檔／載入金鑰檔）、選擇性同步、單一使用者協作管理、一鍵清空遠端同步資料（`POST /v1/sync/reset`）。
5. **資料庫（Database）**：資料庫路徑、容量統計、備份與還原。
6. **匯入（Import）**：預設儲存模式（複製／移動／索引）、監控資料夾管理。
7. **瀏覽器擴充（Browser Extension）**：Chrome / Edge 與 Firefox / Zen 伴侶擴充安裝、離線收件匣資料夾綁定（免開啟桌面端亦可存圖並保留完整來源標題與網址）。
8. **伺服器與分享（Server & Sharing）**：內建本機伺服器開關、Port 設定、區網網址與 QR Code、已發佈分享連結管理、遠端主機設定。
9. **AI 與搜尋（AI & Search）**：本機向量索引進度、Laya / Ollaya 端點 URL、模型名稱與自動分類信心度門檻。
10. **插件（Plugins）**：附帶專屬圖示的插件卡片列表、官方市集（`Batkixni/raglex-plugins`）瀏覽安裝、開關、重載與日誌檢視。

### 8. 官方網站與 Web 分享檢視器
- 官方網站與三語文件中心（繁體中文 / English / 日本語）建置於 Astro 5（[website/](./website)），上線於 `https://raglex.sorai.tw` 與 `https://raglex.sorai.tw/docs`。
- Web 分享檢視器與桌面端嚴格共用 `#111111` / `#18181B` / `#FAFAFA` 無邊框工作室美學與響應式瀑布流／白板檢視，讓收到連結的客戶或團隊成員擁有與原生桌面端一致的視覺體驗。
