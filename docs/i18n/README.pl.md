<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>Zmień Linuksa, którego już używasz, w NAS.</strong><br>
Dyski, pule, udziały, migawki, kopie zapasowe i usługi plikowe w jednym interfejsie WWW. Każda zmiana jest zapisywana, więc odinstalowanie przywraca system dokładnie do poprzedniego stanu.</p>

<p align="center">
<a href="../../README.md">English</a> ·
<a href="README.tr.md">Türkçe</a> ·
<a href="README.de.md">Deutsch</a> ·
<a href="README.fr.md">Français</a> ·
<a href="README.es.md">Español</a> ·
<a href="README.pt-BR.md">Português</a> ·
<a href="README.it.md">Italiano</a> ·
Polski ·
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
  <a href="#install">Instalacja</a> ·
  <a href="../try-in-a-vm.md">Wypróbuj w maszynie wirtualnej</a> ·
  <a href="../features.md">Wszystkie funkcje</a> ·
  <a href="#contribute">Współpraca</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">Dyskusje</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> To tłumaczenie zostało wykonane przy pomocy AI. Poprawki od native speakerów są bardzo mile widziane.

Większość systemów NAS chce *być* Twoim systemem operacyjnym: instalujesz maszynę od nowa i oddajesz ją im. Haznedar to program, który instalujesz na Debianie, Ubuntu, Fedorze, Rocky, Almie, Archu lub openSUSE, które już masz. Instaluje tylko to, czego potrzebuje dana funkcja, przez systemowy menedżer pakietów, i zapisuje każdy plik, pakiet, usługę i ustawienie, którego dotyka. `haznedar uninstall` cofa wszystko; Twoje pule i pliki zostają.

> **Stan: 0.2, wczesny.** Każda funkcja oznaczona jako gotowa w [docs/features.md](../features.md) przechodzi nasze testy end-to-end na prawdziwych maszynach wirtualnych: test instalacji na dziewięciu systemach, test funkcji na ośmiu z nich. Po odinstalowaniu są identyczne jak wcześniej. Wypróbuj najpierw na zapasowej maszynie lub w VM i napisz w [#5](https://github.com/onurbaydas/haznedar/issues/5), co nie działa.

## Wypróbuj w 30 sekund

| | |
|---|---|
| **Tylko popatrzeć** | Przeklikaj [demo online](https://onurbaydas.github.io/haznedar/demo/): zmyślony rodzinny NAS, nic do instalowania, nic nie jest zapisywane. |
| **Jednorazowa VM** | Maszyna wirtualna z Debianem, dwoma pustymi dyskami i Haznedarem: [Wypróbuj w maszynie wirtualnej](../try-in-a-vm.md). |
| **Twój serwer** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## Co potrafi

- **Pule bez obaw**: wybierz dyski, a Haznedar zaleci najbezpieczniejszy układ (lustro ZFS lub RAIDZ, Btrfs RAID1, Linux RAID z ext4/XFS), opcjonalnie z szyfrowaniem LUKS2. Dyski systemowe i używane nigdy nie są proponowane.
- **Udziały dla każdego urządzenia**: SMB dla Windows i macOS (Time Machine, kosz, „Poprzednie wersje”), NFS, WebDAV, SFTP, FTP/FTPS, S3, iSCSI i DLNA.
- **Migawki, kopie, replikacja**: planowane migawki ZFS i Btrfs, replikacja, szyfrowane kopie zapasowe z restic, synchronizacja z chmurą przez rclone.
- **Każda zmiana zapisana**: każda akcja to transakcja; nieudany krok cofa wszystkie wcześniejsze. Strona Aktywność pokazuje dokładne polecenia.
- **Wie, kiedy dysk umiera**: SMART, planowane autotesty i scruby, alerty e-mailem, przez ntfy, Gotify, Slack, Discord lub webhook, metryki Prometheus.

Wszystko inne jest na [pełnej liście funkcji](../features.md).

<a id="install"></a>
## Instalacja

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

Następnie otwórz `https://<serwer>:8421` i zaloguj się jako `root` lub kontem z grupy `wheel`, `sudo`, `admin` albo `haznedar-admins`. Usuwanie (pule i pliki zostają):

```sh
sudo haznedar uninstall
```

Przetestowano na Debianie 12 i 13, Ubuntu 24.04 i 26.04, Fedorze 44, Rocky Linux 10, AlmaLinux 9, Arch Linux i openSUSE Tumbleweed ([docs/support.md](../support.md)).

<a id="contribute"></a>
## Współpraca

- Przetłumacz interfejs na polski lub inny język (zobacz [CONTRIBUTING.md](../../CONTRIBUTING.md#translations)).
- Wypróbuj na nieprzetestowanym systemie i opisz wynik w [#5](https://github.com/onurbaydas/haznedar/issues/5).
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## Licencja

Wolne oprogramowanie na licencji **GNU Affero General Public License v3.0 lub nowszej** ([LICENSE](../../LICENSE)).
