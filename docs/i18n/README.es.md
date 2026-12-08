<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>Convierta el Linux que ya usa en un NAS.</strong><br>
Discos, pools, recursos compartidos, instantáneas, copias de seguridad y servicios de archivos desde una sola interfaz web. Cada cambio queda registrado, así que desinstalar deja el sistema exactamente como estaba.</p>

<p align="center">
<a href="../../README.md">English</a> ·
<a href="README.tr.md">Türkçe</a> ·
<a href="README.de.md">Deutsch</a> ·
<a href="README.fr.md">Français</a> ·
Español ·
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
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ Demo en línea</b></a> ·
  <a href="#install">Instalación</a> ·
  <a href="../try-in-a-vm.md">Probar en una VM</a> ·
  <a href="../features.md">Todas las funciones</a> ·
  <a href="#contribute">Contribuir</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">Discusiones</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> Esta traducción se hizo con IA. Las mejoras de hablantes nativos son muy bienvenidas.

La mayoría de los sistemas NAS quieren *ser* su sistema operativo: reinstala la máquina y se la entrega. Haznedar es un programa que se instala sobre el Debian, Ubuntu, Fedora, Rocky, Alma, Arch u openSUSE que ya tiene. Solo instala lo que una función necesita, con el gestor de paquetes del sistema, y anota cada archivo, paquete, servicio y ajuste que toca. `haznedar uninstall` lo deshace todo; sus pools y archivos se quedan.

> **Estado: 0.2, temprano.** Cada función marcada como terminada en [docs/features.md](../features.md) pasa nuestras pruebas de extremo a extremo en VM reales: la prueba de instalación en nueve sistemas y la de funciones en ocho de ellos. Tras desinstalar, quedan idénticos a antes. Pruébelo primero en una máquina de repuesto o una VM y cuéntenos qué falla en [#5](https://github.com/onurbaydas/haznedar/issues/5).

## Pruébelo en 30 segundos

| | |
|---|---|
| **Solo mirar** | Recorra la [demo en línea](https://onurbaydas.github.io/haznedar/demo/): un NAS familiar inventado, nada que instalar, nada se guarda. |
| **VM desechable** | Una VM Debian con dos discos vacíos y Haznedar dentro: [Probar en una VM](../try-in-a-vm.md). |
| **Su servidor** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## Qué hace

- **Pools sin miedo**: elija los discos y Haznedar recomienda la disposición más segura (espejo ZFS o RAIDZ, Btrfs RAID1, RAID de Linux con ext4/XFS), con cifrado LUKS2 opcional. Nunca ofrece discos del sistema ni discos en uso.
- **Recursos compartidos para cada dispositivo**: SMB para Windows y macOS (Time Machine, papelera, «Versiones anteriores»), NFS, WebDAV, SFTP, FTP/FTPS, S3, iSCSI y DLNA.
- **Instantáneas, copias, réplicas**: instantáneas ZFS y Btrfs programadas, replicación, copias cifradas con restic, sincronización en la nube con rclone.
- **Cada cambio registrado**: cada acción es una transacción; un paso que falla deshace todos los anteriores. La página Actividad muestra los comandos exactos.
- **Avisa cuando un disco falla**: SMART, autopruebas y scrubs programados, alertas por correo, ntfy, Gotify, Slack, Discord o webhook, métricas de Prometheus.

Todo lo demás está en la [lista completa de funciones](../features.md).

<a id="install"></a>
## Instalación

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

Luego abra `https://<servidor>:8421` e inicie sesión como `root` o con una cuenta de los grupos `wheel`, `sudo`, `admin` o `haznedar-admins`. Para quitarlo (los pools y archivos se quedan):

```sh
sudo haznedar uninstall
```

Probado en Debian 12 y 13, Ubuntu 24.04 y 26.04, Fedora 44, Rocky Linux 10, AlmaLinux 9, Arch Linux y openSUSE Tumbleweed ([docs/support.md](../support.md)).

<a id="contribute"></a>
## Contribuir

- Traducir la interfaz: [español](https://github.com/onurbaydas/haznedar/issues/7) y otros idiomas.
- Probarlo en un sistema no probado y contarlo en [#5](https://github.com/onurbaydas/haznedar/issues/5).
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## Licencia

Software libre bajo la **GNU Affero General Public License v3.0 o posterior** ([LICENSE](../../LICENSE)).
