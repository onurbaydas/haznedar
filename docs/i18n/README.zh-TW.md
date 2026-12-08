<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>把你正在使用的 Linux 變成一台 NAS。</strong><br>
磁碟、儲存池、共用、快照、備份和檔案服務，全在一個網頁介面裡。每項變更都會被記錄，因此解除安裝後系統會完全恢復原狀。</p>

<p align="center">
<a href="../../README.md">English</a> ·
<a href="README.tr.md">Türkçe</a> ·
<a href="README.de.md">Deutsch</a> ·
<a href="README.fr.md">Français</a> ·
<a href="README.es.md">Español</a> ·
<a href="README.pt-BR.md">Português</a> ·
<a href="README.it.md">Italiano</a> ·
<a href="README.pl.md">Polski</a> ·
<a href="README.nl.md">Nederlands</a> ·
<a href="README.ru.md">Русский</a> ·
<a href="README.uk.md">Українська</a> ·
<a href="README.zh-CN.md">简体中文</a> ·
繁體中文 ·
<a href="README.ja.md">日本語</a> ·
<a href="README.ko.md">한국어</a> ·
<a href="README.ar.md">العربية</a>
</p>

<p align="center">
  <a href="https://github.com/onurbaydas/haznedar/releases/latest"><img src="https://img.shields.io/github/v/release/onurbaydas/haznedar?style=flat&color=187a4e&label=release" alt="release"></a>
  <a href="https://github.com/onurbaydas/haznedar/actions/workflows/ci.yml"><img src="https://github.com/onurbaydas/haznedar/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="../../LICENSE"><img src="https://img.shields.io/badge/License-AGPL_3.0-blue.svg" alt="AGPL-3.0"></a>
</p>

<p align="center">
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ 線上展示</b></a> ·
  <a href="#install">安裝</a> ·
  <a href="../try-in-a-vm.md">在虛擬機中試用</a> ·
  <a href="../features.md">全部功能</a> ·
  <a href="#contribute">參與貢獻</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">討論區</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> 本譯文由 AI 完成，非常歡迎母語者改進。

大多數 NAS 系統都想*成為*你的作業系統：你得重灌機器，再把它交出去。Haznedar 是一個程式，裝在你已有的 Debian、Ubuntu、Fedora、Rocky、Alma、Arch 或 openSUSE 上。它只透過系統內建的套件管理員安裝某項功能所需的東西，並記下它動過的每個檔案、套件、服務和設定。`haznedar uninstall` 會把這些全部復原；你的儲存池和檔案保持不變。

> **狀態：0.2，早期版本。** [docs/features.md](../features.md) 中標為完成的每項功能，都通過了我們在真實虛擬機上的端對端測試：安裝測試涵蓋九個系統，功能測試涵蓋其中八個。解除安裝後，系統與之前完全一致。請先在備用機器或虛擬機上試用，並在 [#5](https://github.com/onurbaydas/haznedar/issues/5) 告訴我們哪裡出了問題。

## 30 秒試用

| | |
|---|---|
| **只是看看** | 點選瀏覽[線上展示](https://onurbaydas.github.io/haznedar/demo/)：一個虛構的家庭 NAS，無需安裝，任何操作都不會儲存。 |
| **拋棄式虛擬機** | 一台帶兩顆空碟並裝好 Haznedar 的 Debian 虛擬機：[在虛擬機中試用](../try-in-a-vm.md)。 |
| **你的伺服器** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## 功能

- **放心建池**：選好磁碟，Haznedar 會推薦最安全的配置（ZFS 鏡像或 RAIDZ、Btrfs RAID1、搭配 ext4/XFS 的 Linux RAID），可選 LUKS2 加密。系統碟和正在使用的磁碟永遠不會被列出。
- **適合每種裝置的共用**：給 Windows 和 macOS 的 SMB（Time Machine、資源回收筒、「以前的版本」），以及 NFS、WebDAV、SFTP、FTP/FTPS、S3、iSCSI 和 DLNA。
- **快照、備份、複寫**：排程 ZFS 和 Btrfs 快照、複寫、用 restic 加密備份、用 rclone 同步到雲端。
- **每項變更都有紀錄**：每個動作都是一筆交易；某一步失敗會復原之前的所有步驟。「活動」頁面會顯示確切的指令。
- **磁碟快壞時提醒你**：SMART、排程自我檢測和 scrub，透過電子郵件、ntfy、Gotify、Slack、Discord 或 webhook 告警，並提供 Prometheus 指標。

其他一切都在[完整功能列表](../features.md)中。

<a id="install"></a>
## 安裝

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

然後開啟 `https://<伺服器>:8421`，以 `root` 或 `wheel`、`sudo`、`admin`、`haznedar-admins` 群組中的帳號登入。解除安裝（儲存池和檔案保留）：

```sh
sudo haznedar uninstall
```

已在 Debian 12 和 13、Ubuntu 24.04 和 26.04、Fedora 44、Rocky Linux 10、AlmaLinux 9、Arch Linux 和 openSUSE Tumbleweed 上測試（[docs/support.md](../support.md)）。

<a id="contribute"></a>
## 參與貢獻

- 把介面翻譯成中文或其他語言（見 [CONTRIBUTING.md](../../CONTRIBUTING.md#translations)）。
- 在尚未測試的系統上試用，並在 [#5](https://github.com/onurbaydas/haznedar/issues/5) 分享結果。
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## 授權條款

自由軟體，採用 **GNU Affero 通用公共授權條款 v3.0 或更新版本**（[LICENSE](../../LICENSE)）。
