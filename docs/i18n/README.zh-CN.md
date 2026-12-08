<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>把你正在用的 Linux 变成一台 NAS。</strong><br>
磁盘、存储池、共享、快照、备份和文件服务，全在一个网页界面里。每项更改都会被记录，因此卸载后系统会完全恢复原样。</p>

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
简体中文 ·
<a href="README.zh-TW.md">繁體中文</a> ·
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
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ 在线演示</b></a> ·
  <a href="#install">安装</a> ·
  <a href="../try-in-a-vm.md">在虚拟机中试用</a> ·
  <a href="../features.md">全部功能</a> ·
  <a href="#contribute">参与贡献</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">讨论区</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> 本译文由 AI 完成，非常欢迎母语者改进。

大多数 NAS 系统都想*成为*你的操作系统：你得重装机器，再把它交出去。Haznedar 是一个程序，装在你已有的 Debian、Ubuntu、Fedora、Rocky、Alma、Arch 或 openSUSE 上。它只通过系统自带的包管理器安装某项功能所需的东西，并记下它动过的每个文件、软件包、服务和设置。`haznedar uninstall` 会把这些全部撤销；你的存储池和文件保持不变。

> **状态：0.2，早期版本。** [docs/features.md](../features.md) 中标为完成的每项功能，都通过了我们在真实虚拟机上的端到端测试：安装测试覆盖九个系统，功能测试覆盖其中八个。卸载后，系统与之前完全一致。请先在备用机器或虚拟机上试用，并在 [#5](https://github.com/onurbaydas/haznedar/issues/5) 告诉我们哪里出了问题。

## 30 秒试用

| | |
|---|---|
| **只是看看** | 点击浏览[在线演示](https://onurbaydas.github.io/haznedar/demo/)：一个虚构的家庭 NAS，无需安装，任何操作都不会保存。 |
| **一次性虚拟机** | 一台带两块空盘并装好 Haznedar 的 Debian 虚拟机：[在虚拟机中试用](../try-in-a-vm.md)。 |
| **你的服务器** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## 功能

- **放心建池**：选好磁盘，Haznedar 会推荐最安全的布局（ZFS 镜像或 RAIDZ、Btrfs RAID1、带 ext4/XFS 的 Linux RAID），可选 LUKS2 加密。系统盘和正在使用的磁盘永远不会被列出。
- **适配每种设备的共享**：面向 Windows 和 macOS 的 SMB（Time Machine、回收站、“以前的版本”），以及 NFS、WebDAV、SFTP、FTP/FTPS、S3、iSCSI 和 DLNA。
- **快照、备份、复制**：定时 ZFS 和 Btrfs 快照、复制、用 restic 加密备份、用 rclone 同步到云端。
- **每项更改都有记录**：每个操作都是一个事务；某一步失败会撤销之前的所有步骤。“活动”页面会显示确切的命令。
- **磁盘将坏时提醒你**：SMART、定时自检和 scrub，通过邮件、ntfy、Gotify、Slack、Discord 或 webhook 告警，并提供 Prometheus 指标。

其他一切都在[完整功能列表](../features.md)中。

<a id="install"></a>
## 安装

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

然后打开 `https://<服务器>:8421`，以 `root` 或 `wheel`、`sudo`、`admin`、`haznedar-admins` 组中的账户登录。卸载（存储池和文件保留）：

```sh
sudo haznedar uninstall
```

已在 Debian 12 和 13、Ubuntu 24.04 和 26.04、Fedora 44、Rocky Linux 10、AlmaLinux 9、Arch Linux 和 openSUSE Tumbleweed 上测试（[docs/support.md](../support.md)）。

<a id="contribute"></a>
## 参与贡献

- 把界面翻译成中文或其他语言（见 [CONTRIBUTING.md](../../CONTRIBUTING.md#translations)）。
- 在尚未测试的系统上试用，并在 [#5](https://github.com/onurbaydas/haznedar/issues/5) 分享结果。
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## 许可证

自由软件，采用 **GNU Affero 通用公共许可证 v3.0 或更高版本**（[LICENSE](../../LICENSE)）。
