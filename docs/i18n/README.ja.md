<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>いま使っている Linux を NAS に。</strong><br>
ディスク、プール、共有、スナップショット、バックアップ、ファイルサービスをひとつの Web 画面で。すべての変更が記録されるので、アンインストールするとシステムは元どおりに戻ります。</p>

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
<a href="README.zh-TW.md">繁體中文</a> ·
日本語 ·
<a href="README.ko.md">한국어</a> ·
<a href="README.ar.md">العربية</a>
</p>

<p align="center">
  <a href="https://github.com/onurbaydas/haznedar/releases/latest"><img src="https://img.shields.io/github/v/release/onurbaydas/haznedar?style=flat&color=187a4e&label=release" alt="release"></a>
  <a href="https://github.com/onurbaydas/haznedar/actions/workflows/ci.yml"><img src="https://github.com/onurbaydas/haznedar/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="../../LICENSE"><img src="https://img.shields.io/badge/License-AGPL_3.0-blue.svg" alt="AGPL-3.0"></a>
</p>

<p align="center">
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ オンラインデモ</b></a> ·
  <a href="#install">インストール</a> ·
  <a href="../try-in-a-vm.md">VM で試す</a> ·
  <a href="../features.md">全機能</a> ·
  <a href="#contribute">コントリビュート</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">ディスカッション</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> この翻訳は AI によるものです。ネイティブスピーカーによる改善を歓迎します。

多くの NAS システムは、あなたの OS *そのもの*になろうとします。マシンを入れ直して明け渡すことになります。Haznedar は、すでにお使いの Debian、Ubuntu、Fedora、Rocky、Alma、Arch、openSUSE にインストールするプログラムです。機能に必要なものだけをシステムのパッケージマネージャーで入れ、触れたファイル・パッケージ・サービス・設定をすべて記録します。`haznedar uninstall` ですべて元に戻り、プールとファイルはそのまま残ります。

> **状態: 0.2、初期段階。** [docs/features.md](../features.md) で完了とした機能はすべて、実際の VM でのエンドツーエンドテストに合格しています。インストールテストは 9 システム、機能テストはそのうち 8 システムです。アンインストール後は以前とまったく同じ状態に戻ります。まずは予備のマシンか VM で試し、うまくいかない点を [#5](https://github.com/onurbaydas/haznedar/issues/5) で教えてください。

## 30 秒で試す

| | |
|---|---|
| **見るだけ** | [オンラインデモ](https://onurbaydas.github.io/haznedar/demo/)を操作してみてください。架空の家庭用 NAS で、インストール不要、変更は保存されません。 |
| **使い捨て VM** | 空ディスク 2 台と Haznedar 入りの Debian VM: [VM で試す](../try-in-a-vm.md)。 |
| **あなたのサーバー** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## できること

- **安心してプール作成**: ディスクを選ぶと、最も安全な構成（ZFS ミラーまたは RAIDZ、Btrfs RAID1、ext4/XFS の Linux RAID）を提案します。LUKS2 暗号化も選べます。システムディスクや使用中のディスクは決して候補に出ません。
- **どんな機器にも共有を**: Windows と macOS 向けの SMB（Time Machine、ごみ箱、「以前のバージョン」）、NFS、WebDAV、SFTP、FTP/FTPS、S3、iSCSI、DLNA。
- **スナップショット、バックアップ、レプリケーション**: ZFS・Btrfs の定期スナップショット、レプリケーション、restic による暗号化バックアップ、rclone によるクラウド同期。
- **すべての変更を記録**: 各操作はトランザクションで、途中の手順が失敗するとそれまでの手順をすべて元に戻します。アクティビティ画面に実際のコマンドが表示されます。
- **ディスクの異常に気づく**: SMART、定期セルフテストと scrub、メール・ntfy・Gotify・Slack・Discord・webhook での通知、Prometheus メトリクス。

そのほかは[全機能の一覧](../features.md)にあります。

<a id="install"></a>
## インストール

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

その後 `https://<サーバー>:8421` を開き、`root` または `wheel`・`sudo`・`admin`・`haznedar-admins` グループのアカウントでサインインします。削除するには（プールとファイルは残ります）:

```sh
sudo haznedar uninstall
```

Debian 12・13、Ubuntu 24.04・26.04、Fedora 44、Rocky Linux 10、AlmaLinux 9、Arch Linux、openSUSE Tumbleweed でテスト済み（[docs/support.md](../support.md)）。

<a id="contribute"></a>
## コントリビュート

- 画面を日本語などに翻訳する（[CONTRIBUTING.md](../../CONTRIBUTING.md#translations) を参照）。
- 未テストのシステムで試し、結果を [#5](https://github.com/onurbaydas/haznedar/issues/5) で共有する。
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## ライセンス

**GNU Affero General Public License v3.0 以降**のフリーソフトウェアです（[LICENSE](../../LICENSE)）。
