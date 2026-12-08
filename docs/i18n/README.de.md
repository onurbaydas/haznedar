<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>Machen Sie aus dem Linux, das Sie schon betreiben, ein NAS.</strong><br>
Festplatten, Pools, Freigaben, Snapshots, Backups und Dateidienste in einer Weboberfläche. Jede Änderung wird aufgezeichnet, daher stellt eine Deinstallation das System genau wieder her.</p>

<p align="center">
<a href="../../README.md">English</a> ·
<a href="README.tr.md">Türkçe</a> ·
Deutsch ·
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
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ Live-Demo</b></a> ·
  <a href="#install">Installation</a> ·
  <a href="../try-in-a-vm.md">In einer VM ausprobieren</a> ·
  <a href="../features.md">Alle Funktionen</a> ·
  <a href="#contribute">Mitmachen</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">Diskussionen</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> Diese Übersetzung wurde mit KI erstellt. Verbesserungen von Muttersprachlern sind sehr willkommen.

Die meisten NAS-Systeme wollen Ihr Betriebssystem *sein*: Sie installieren den Rechner neu und geben ihn ab. Haznedar ist ein Programm, das Sie auf dem Debian, Ubuntu, Fedora, Rocky, Alma, Arch oder openSUSE installieren, das Sie schon haben. Es installiert nur, was eine Funktion braucht, über den Paketmanager des Systems, und schreibt jede Datei, jedes Paket, jeden Dienst und jede Einstellung auf, die es anfasst. `haznedar uninstall` nimmt alles zurück; Ihre Pools und Dateien bleiben.

> **Status: 0.2, früh.** Jede in [docs/features.md](../features.md) als fertig markierte Funktion besteht unsere End-to-End-Tests auf echten VMs: den Installationstest auf neun Systemen, den Funktionstest auf acht davon. Nach der Deinstallation sind sie identisch mit vorher. Probieren Sie es zuerst auf einem Ersatzrechner oder in einer VM und berichten Sie in [#5](https://github.com/onurbaydas/haznedar/issues/5), was nicht geht.

## In 30 Sekunden ausprobieren

| | |
|---|---|
| **Nur ansehen** | Klicken Sie sich durch die [Online-Demo](https://onurbaydas.github.io/haznedar/demo/): ein ausgedachtes Familien-NAS, nichts zu installieren, nichts wird gespeichert. |
| **Wegwerf-VM** | Eine Debian-VM mit zwei leeren Platten und Haznedar darin: [In einer VM ausprobieren](../try-in-a-vm.md). |
| **Ihr Server** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## Was es kann

- **Pools ohne Angst**: Platten wählen, Haznedar empfiehlt das sicherste Layout (ZFS-Spiegel oder RAIDZ, Btrfs RAID1, Linux-RAID mit ext4/XFS), optional mit LUKS2-Verschlüsselung. Systemplatten und belegte Platten werden nie angeboten.
- **Freigaben für jedes Gerät**: SMB für Windows und macOS (Time Machine, Papierkorb, „Vorgängerversionen“), NFS, WebDAV, SFTP, FTP/FTPS, S3, iSCSI und DLNA.
- **Snapshots, Backups, Kopien**: geplante ZFS- und Btrfs-Snapshots, Replikation, verschlüsselte Backups mit restic, Cloud-Sync mit rclone.
- **Jede Änderung protokolliert**: Jede Aktion ist eine Transaktion; ein fehlgeschlagener Schritt macht alles davor rückgängig. Die Aktivitätsseite zeigt die genauen Befehle.
- **Merkt, wenn eine Platte stirbt**: SMART, geplante Selbsttests und Scrubs, Warnungen per E-Mail, ntfy, Gotify, Slack, Discord oder Webhook, Prometheus-Metriken.

Alles Weitere steht in der [vollständigen Funktionsliste](../features.md).

<a id="install"></a>
## Installation

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

Dann `https://<server>:8421` öffnen und sich als `root` oder mit einem Konto der Gruppe `wheel`, `sudo`, `admin` oder `haznedar-admins` anmelden. Entfernen (Pools und Dateien bleiben):

```sh
sudo haznedar uninstall
```

Getestet auf Debian 12 und 13, Ubuntu 24.04 und 26.04, Fedora 44, Rocky Linux 10, AlmaLinux 9, Arch Linux und openSUSE Tumbleweed ([docs/support.md](../support.md)).

<a id="contribute"></a>
## Mitmachen

- Die Oberfläche übersetzen: [Deutsch](https://github.com/onurbaydas/haznedar/issues/6) und weitere Sprachen.
- Auf einem ungetesteten System ausprobieren und in [#5](https://github.com/onurbaydas/haznedar/issues/5) berichten.
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## Lizenz

Freie Software unter der **GNU Affero General Public License v3.0 oder später** ([LICENSE](../../LICENSE)).
