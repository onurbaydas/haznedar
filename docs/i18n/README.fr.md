<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>Transformez le Linux que vous utilisez déjà en NAS.</strong><br>
Disques, pools, partages, instantanés, sauvegardes et services de fichiers dans une seule interface web. Chaque modification est enregistrée : la désinstallation remet le système exactement dans son état d'origine.</p>

<p align="center">
<a href="../../README.md">English</a> ·
<a href="README.tr.md">Türkçe</a> ·
<a href="README.de.md">Deutsch</a> ·
Français ·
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
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ Démo en ligne</b></a> ·
  <a href="#install">Installation</a> ·
  <a href="../try-in-a-vm.md">Essayer dans une VM</a> ·
  <a href="../features.md">Toutes les fonctions</a> ·
  <a href="#contribute">Contribuer</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">Discussions</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> Cette traduction a été faite avec une IA. Les corrections de locuteurs natifs sont les bienvenues.

La plupart des systèmes NAS veulent *être* votre système d'exploitation : vous réinstallez la machine et la leur confiez. Haznedar est un programme que vous installez sur le Debian, Ubuntu, Fedora, Rocky, Alma, Arch ou openSUSE que vous avez déjà. Il n'installe que ce dont une fonction a besoin, avec le gestionnaire de paquets du système, et note chaque fichier, paquet, service et réglage qu'il touche. `haznedar uninstall` annule tout ; vos pools et vos fichiers restent.

> **État : 0.2, jeune.** Chaque fonction marquée comme terminée dans [docs/features.md](../features.md) passe nos tests de bout en bout sur de vraies VM : le test d'installation sur neuf systèmes, le test des fonctions sur huit d'entre eux. Après désinstallation, ils sont identiques à avant. Essayez d'abord sur une machine de test ou une VM, et dites-nous ce qui ne marche pas dans [#5](https://github.com/onurbaydas/haznedar/issues/5).

## Essayer en 30 secondes

| | |
|---|---|
| **Juste regarder** | Parcourez la [démo en ligne](https://onurbaydas.github.io/haznedar/demo/) : un NAS familial imaginaire, rien à installer, rien n'est enregistré. |
| **VM jetable** | Une VM Debian avec deux disques vides et Haznedar dedans : [Essayer dans une VM](../try-in-a-vm.md). |
| **Votre serveur** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## Ce qu'il fait

- **Des pools sans crainte** : choisissez les disques, Haznedar recommande la disposition la plus sûre (miroir ZFS ou RAIDZ, Btrfs RAID1, RAID Linux avec ext4/XFS), chiffrement LUKS2 en option. Les disques système ou utilisés ne sont jamais proposés.
- **Des partages pour chaque appareil** : SMB pour Windows et macOS (Time Machine, corbeille, « Versions précédentes »), NFS, WebDAV, SFTP, FTP/FTPS, S3, iSCSI et DLNA.
- **Instantanés, sauvegardes, copies** : instantanés ZFS et Btrfs planifiés, réplication, sauvegardes chiffrées avec restic, synchronisation cloud avec rclone.
- **Chaque modification consignée** : chaque action est une transaction ; une étape qui échoue annule tout ce qui précède. La page Activité montre les commandes exactes.
- **Prévient quand un disque faiblit** : SMART, auto-tests et scrubs planifiés, alertes par e-mail, ntfy, Gotify, Slack, Discord ou webhook, métriques Prometheus.

Tout le reste est dans la [liste complète des fonctions](../features.md).

<a id="install"></a>
## Installation

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

Ouvrez ensuite `https://<serveur>:8421` et connectez-vous en `root` ou avec un compte des groupes `wheel`, `sudo`, `admin` ou `haznedar-admins`. Pour désinstaller (pools et fichiers conservés) :

```sh
sudo haznedar uninstall
```

Testé sur Debian 12 et 13, Ubuntu 24.04 et 26.04, Fedora 44, Rocky Linux 10, AlmaLinux 9, Arch Linux et openSUSE Tumbleweed ([docs/support.md](../support.md)).

<a id="contribute"></a>
## Contribuer

- Traduire l'interface : [français](https://github.com/onurbaydas/haznedar/issues/8) et d'autres langues.
- L'essayer sur un système non testé et raconter le résultat dans [#5](https://github.com/onurbaydas/haznedar/issues/5).
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## Licence

Logiciel libre sous **GNU Affero General Public License v3.0 ou ultérieure** ([LICENSE](../../LICENSE)).
