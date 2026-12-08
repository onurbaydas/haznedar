<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>Trasforma il Linux che usi già in un NAS.</strong><br>
Dischi, pool, condivisioni, snapshot, backup e servizi file da un'unica interfaccia web. Ogni modifica viene registrata, così la disinstallazione riporta il sistema esattamente com'era.</p>

<p align="center">
<a href="../../README.md">English</a> ·
<a href="README.tr.md">Türkçe</a> ·
<a href="README.de.md">Deutsch</a> ·
<a href="README.fr.md">Français</a> ·
<a href="README.es.md">Español</a> ·
<a href="README.pt-BR.md">Português</a> ·
Italiano ·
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
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ Demo online</b></a> ·
  <a href="#install">Installazione</a> ·
  <a href="../try-in-a-vm.md">Provalo in una VM</a> ·
  <a href="../features.md">Tutte le funzioni</a> ·
  <a href="#contribute">Contribuire</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">Discussioni</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> Questa traduzione è stata fatta con l'IA. I miglioramenti di madrelingua sono molto graditi.

La maggior parte dei sistemi NAS vuole *essere* il tuo sistema operativo: reinstalli la macchina e gliela consegni. Haznedar è un programma che installi sul Debian, Ubuntu, Fedora, Rocky, Alma, Arch o openSUSE che hai già. Installa solo ciò che serve a una funzione, con il gestore di pacchetti del sistema, e annota ogni file, pacchetto, servizio e impostazione che tocca. `haznedar uninstall` annulla tutto; i tuoi pool e file restano.

> **Stato: 0.2, iniziale.** Ogni funzione segnata come completata in [docs/features.md](../features.md) supera i nostri test end-to-end su VM reali: il test di installazione su nove sistemi, quello delle funzioni su otto di essi. Dopo la disinstallazione sono identici a prima. Provalo prima su una macchina di prova o in una VM e raccontaci cosa non va in [#5](https://github.com/onurbaydas/haznedar/issues/5).

## Provalo in 30 secondi

| | |
|---|---|
| **Solo guardare** | Esplora la [demo online](https://onurbaydas.github.io/haznedar/demo/): un NAS di famiglia inventato, niente da installare, niente viene salvato. |
| **VM usa e getta** | Una VM Debian con due dischi vuoti e Haznedar dentro: [Provalo in una VM](../try-in-a-vm.md). |
| **Il tuo server** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## Cosa fa

- **Pool senza paura**: scegli i dischi e Haznedar consiglia la disposizione più sicura (mirror ZFS o RAIDZ, Btrfs RAID1, RAID Linux con ext4/XFS), con cifratura LUKS2 opzionale. Dischi di sistema o in uso non vengono mai proposti.
- **Condivisioni per ogni dispositivo**: SMB per Windows e macOS (Time Machine, cestino, "Versioni precedenti"), NFS, WebDAV, SFTP, FTP/FTPS, S3, iSCSI e DLNA.
- **Snapshot, backup, copie**: snapshot ZFS e Btrfs pianificati, replica, backup cifrati con restic, sincronizzazione cloud con rclone.
- **Ogni modifica registrata**: ogni azione è una transazione; un passo che fallisce annulla tutto ciò che lo precede. La pagina Attività mostra i comandi esatti.
- **Si accorge quando un disco sta cedendo**: SMART, autotest e scrub pianificati, avvisi via e-mail, ntfy, Gotify, Slack, Discord o webhook, metriche Prometheus.

Tutto il resto è nell'[elenco completo delle funzioni](../features.md).

<a id="install"></a>
## Installazione

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

Poi apri `https://<server>:8421` e accedi come `root` o con un account dei gruppi `wheel`, `sudo`, `admin` o `haznedar-admins`. Per rimuoverlo (pool e file restano):

```sh
sudo haznedar uninstall
```

Testato su Debian 12 e 13, Ubuntu 24.04 e 26.04, Fedora 44, Rocky Linux 10, AlmaLinux 9, Arch Linux e openSUSE Tumbleweed ([docs/support.md](../support.md)).

<a id="contribute"></a>
## Contribuire

- Tradurre l'interfaccia in italiano o in un'altra lingua (vedi [CONTRIBUTING.md](../../CONTRIBUTING.md#translations)).
- Provarlo su un sistema non ancora testato e raccontarlo in [#5](https://github.com/onurbaydas/haznedar/issues/5).
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## Licenza

Software libero con licenza **GNU Affero General Public License v3.0 o successiva** ([LICENSE](../../LICENSE)).
