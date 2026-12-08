<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>Превратите Linux, который у вас уже работает, в NAS.</strong><br>
Диски, пулы, общие папки, снимки, резервные копии и файловые службы в одном веб-интерфейсе. Каждое изменение записывается, поэтому удаление возвращает систему точно в прежнее состояние.</p>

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
Русский ·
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
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ Онлайн-демо</b></a> ·
  <a href="#install">Установка</a> ·
  <a href="../try-in-a-vm.md">Попробовать в ВМ</a> ·
  <a href="../features.md">Все возможности</a> ·
  <a href="#contribute">Участие</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">Обсуждения</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> Этот перевод сделан с помощью ИИ. Исправления от носителей языка очень приветствуются.

Большинство NAS-систем хотят *быть* вашей операционной системой: вы переустанавливаете машину и отдаёте её им. Haznedar — это программа, которую вы ставите на уже работающий Debian, Ubuntu, Fedora, Rocky, Alma, Arch или openSUSE. Она устанавливает только то, что нужно функции, через пакетный менеджер системы, и записывает каждый файл, пакет, службу и настройку, которых касается. `haznedar uninstall` откатывает всё; ваши пулы и файлы остаются.

> **Состояние: 0.2, ранняя версия.** Каждая функция, отмеченная готовой в [docs/features.md](../features.md), проходит наши сквозные тесты на настоящих ВМ: тест установки на девяти системах, тест функций на восьми из них. После удаления системы идентичны прежним. Сначала попробуйте на запасной машине или в ВМ и расскажите в [#5](https://github.com/onurbaydas/haznedar/issues/5), что не работает.

## Попробовать за 30 секунд

| | |
|---|---|
| **Просто посмотреть** | Пощёлкайте [онлайн-демо](https://onurbaydas.github.io/haznedar/demo/): вымышленный семейный NAS, ничего не нужно устанавливать, ничего не сохраняется. |
| **Одноразовая ВМ** | ВМ с Debian, двумя пустыми дисками и Haznedar внутри: [Попробовать в ВМ](../try-in-a-vm.md). |
| **Ваш сервер** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## Что умеет

- **Пулы без страха**: выберите диски, и Haznedar предложит самую надёжную схему (зеркало ZFS или RAIDZ, Btrfs RAID1, Linux RAID с ext4/XFS), по желанию с шифрованием LUKS2. Системные и занятые диски никогда не предлагаются.
- **Общие папки для любых устройств**: SMB для Windows и macOS (Time Machine, корзина, «Предыдущие версии»), NFS, WebDAV, SFTP, FTP/FTPS, S3, iSCSI и DLNA.
- **Снимки, резервные копии, репликация**: снимки ZFS и Btrfs по расписанию, репликация, зашифрованные копии через restic, синхронизация с облаком через rclone.
- **Каждое изменение записано**: каждое действие — транзакция; сбой шага откатывает всё, что было до него. Страница «Активность» показывает точные команды.
- **Замечает, когда диск умирает**: SMART, плановые самотесты и scrub, оповещения по e-mail, ntfy, Gotify, Slack, Discord или webhook, метрики Prometheus.

Всё остальное — в [полном списке возможностей](../features.md).

<a id="install"></a>
## Установка

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

Затем откройте `https://<сервер>:8421` и войдите как `root` или учётной записью из группы `wheel`, `sudo`, `admin` или `haznedar-admins`. Удаление (пулы и файлы остаются):

```sh
sudo haznedar uninstall
```

Проверено на Debian 12 и 13, Ubuntu 24.04 и 26.04, Fedora 44, Rocky Linux 10, AlmaLinux 9, Arch Linux и openSUSE Tumbleweed ([docs/support.md](../support.md)).

<a id="contribute"></a>
## Участие

- Перевести интерфейс: [русский](https://github.com/onurbaydas/haznedar/issues/9) и другие языки.
- Попробовать на непроверенной системе и рассказать в [#5](https://github.com/onurbaydas/haznedar/issues/5).
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## Лицензия

Свободное ПО под **GNU Affero General Public License v3.0 или более поздней** ([LICENSE](../../LICENSE)).
