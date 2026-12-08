<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>Maak van de Linux die je al draait een NAS.</strong><br>
Schijven, pools, shares, snapshots, back-ups en bestandsdiensten vanuit één webinterface. Elke wijziging wordt vastgelegd, dus verwijderen zet het systeem precies terug zoals het was.</p>

<p align="center">
<a href="../../README.md">English</a> ·
<a href="README.tr.md">Türkçe</a> ·
<a href="README.de.md">Deutsch</a> ·
<a href="README.fr.md">Français</a> ·
<a href="README.es.md">Español</a> ·
<a href="README.pt-BR.md">Português</a> ·
<a href="README.it.md">Italiano</a> ·
<a href="README.pl.md">Polski</a> ·
Nederlands ·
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
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ Live demo</b></a> ·
  <a href="#install">Installeren</a> ·
  <a href="../try-in-a-vm.md">Probeer het in een VM</a> ·
  <a href="../features.md">Alle functies</a> ·
  <a href="#contribute">Bijdragen</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">Discussies</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> Deze vertaling is met AI gemaakt. Verbeteringen van moedertaalsprekers zijn erg welkom.

De meeste NAS-systemen willen je besturingssysteem *zijn*: je installeert de machine opnieuw en geeft hem uit handen. Haznedar is een programma dat je installeert op de Debian, Ubuntu, Fedora, Rocky, Alma, Arch of openSUSE die je al hebt. Het installeert alleen wat een functie nodig heeft, via de pakketbeheerder van het systeem, en noteert elk bestand, pakket, elke dienst en instelling die het aanraakt. `haznedar uninstall` draait alles terug; je pools en bestanden blijven.

> **Status: 0.2, vroeg.** Elke functie die in [docs/features.md](../features.md) als klaar staat, slaagt voor onze end-to-endtests op echte VM's: de installatietest op negen systemen, de functietest op acht daarvan. Na verwijderen zijn ze identiek aan daarvoor. Probeer het eerst op een reservemachine of in een VM en vertel in [#5](https://github.com/onurbaydas/haznedar/issues/5) wat er misgaat.

## Probeer het in 30 seconden

| | |
|---|---|
| **Alleen kijken** | Klik door de [online demo](https://onurbaydas.github.io/haznedar/demo/): een verzonnen gezins-NAS, niets te installeren, niets wordt opgeslagen. |
| **Wegwerp-VM** | Een Debian-VM met twee lege schijven en Haznedar erin: [Probeer het in een VM](../try-in-a-vm.md). |
| **Je server** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## Wat het doet

- **Pools zonder zorgen**: kies schijven en Haznedar raadt de veiligste indeling aan (ZFS-mirror of RAIDZ, Btrfs RAID1, Linux RAID met ext4/XFS), optioneel met LUKS2-versleuteling. Systeemschijven en schijven in gebruik worden nooit aangeboden.
- **Shares voor elk apparaat**: SMB voor Windows en macOS (Time Machine, prullenbak, "Vorige versies"), NFS, WebDAV, SFTP, FTP/FTPS, S3, iSCSI en DLNA.
- **Snapshots, back-ups, kopieën**: geplande ZFS- en Btrfs-snapshots, replicatie, versleutelde back-ups met restic, cloudsynchronisatie met rclone.
- **Elke wijziging vastgelegd**: elke actie is een transactie; een mislukte stap draait alles daarvoor terug. De pagina Activiteit toont de exacte commando's.
- **Merkt wanneer een schijf het begeeft**: SMART, geplande zelftests en scrubs, meldingen via e-mail, ntfy, Gotify, Slack, Discord of webhook, Prometheus-metrics.

Al het andere staat in de [volledige lijst met functies](../features.md).

<a id="install"></a>
## Installeren

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

Open daarna `https://<server>:8421` en meld je aan als `root` of met een account in de groep `wheel`, `sudo`, `admin` of `haznedar-admins`. Verwijderen (pools en bestanden blijven):

```sh
sudo haznedar uninstall
```

Getest op Debian 12 en 13, Ubuntu 24.04 en 26.04, Fedora 44, Rocky Linux 10, AlmaLinux 9, Arch Linux en openSUSE Tumbleweed ([docs/support.md](../support.md)).

<a id="contribute"></a>
## Bijdragen

- Vertaal de interface naar het Nederlands of een andere taal (zie [CONTRIBUTING.md](../../CONTRIBUTING.md#translations)).
- Probeer het op een ongetest systeem en vertel erover in [#5](https://github.com/onurbaydas/haznedar/issues/5).
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## Licentie

Vrije software onder de **GNU Affero General Public License v3.0 of later** ([LICENSE](../../LICENSE)).
