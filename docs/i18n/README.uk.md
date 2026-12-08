<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>Перетворіть Linux, який у вас уже працює, на NAS.</strong><br>
Диски, пули, спільні папки, знімки, резервні копії та файлові служби в одному вебінтерфейсі. Кожна зміна записується, тож видалення повертає систему точно в попередній стан.</p>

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
Українська ·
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
  <a href="#install">Встановлення</a> ·
  <a href="../try-in-a-vm.md">Спробувати у ВМ</a> ·
  <a href="../features.md">Усі можливості</a> ·
  <a href="#contribute">Участь</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">Обговорення</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> Цей переклад зроблено за допомогою ШІ. Виправлення від носіїв мови дуже вітаються.

Більшість NAS-систем хочуть *бути* вашою операційною системою: ви перевстановлюєте машину й віддаєте її їм. Haznedar — це програма, яку ви ставите на вже робочий Debian, Ubuntu, Fedora, Rocky, Alma, Arch чи openSUSE. Вона встановлює лише те, що потрібно функції, через пакетний менеджер системи, і записує кожен файл, пакет, службу й налаштування, яких торкається. `haznedar uninstall` скасовує все; ваші пули й файли залишаються.

> **Стан: 0.2, рання версія.** Кожна функція, позначена готовою в [docs/features.md](../features.md), проходить наші наскрізні тести на справжніх ВМ: тест встановлення на дев'яти системах, тест функцій на восьми з них. Після видалення системи ідентичні попереднім. Спершу спробуйте на запасній машині або у ВМ і розкажіть у [#5](https://github.com/onurbaydas/haznedar/issues/5), що не працює.

## Спробувати за 30 секунд

| | |
|---|---|
| **Просто подивитися** | Перегляньте [онлайн-демо](https://onurbaydas.github.io/haznedar/demo/): вигаданий сімейний NAS, нічого не треба встановлювати, нічого не зберігається. |
| **Одноразова ВМ** | ВМ з Debian, двома порожніми дисками й Haznedar усередині: [Спробувати у ВМ](../try-in-a-vm.md). |
| **Ваш сервер** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## Що вміє

- **Пули без страху**: оберіть диски, і Haznedar запропонує найнадійнішу схему (дзеркало ZFS або RAIDZ, Btrfs RAID1, Linux RAID з ext4/XFS), за бажанням із шифруванням LUKS2. Системні й зайняті диски ніколи не пропонуються.
- **Спільні папки для будь-яких пристроїв**: SMB для Windows і macOS (Time Machine, кошик, «Попередні версії»), NFS, WebDAV, SFTP, FTP/FTPS, S3, iSCSI і DLNA.
- **Знімки, резервні копії, реплікація**: знімки ZFS і Btrfs за розкладом, реплікація, зашифровані копії через restic, синхронізація з хмарою через rclone.
- **Кожна зміна записана**: кожна дія — транзакція; збій кроку скасовує все, що було до нього. Сторінка «Активність» показує точні команди.
- **Помічає, коли диск помирає**: SMART, планові самотести й scrub, сповіщення електронною поштою, через ntfy, Gotify, Slack, Discord або webhook, метрики Prometheus.

Усе інше — у [повному списку можливостей](../features.md).

<a id="install"></a>
## Встановлення

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

Потім відкрийте `https://<сервер>:8421` і увійдіть як `root` або обліковим записом із групи `wheel`, `sudo`, `admin` чи `haznedar-admins`. Видалення (пули й файли залишаються):

```sh
sudo haznedar uninstall
```

Перевірено на Debian 12 і 13, Ubuntu 24.04 і 26.04, Fedora 44, Rocky Linux 10, AlmaLinux 9, Arch Linux і openSUSE Tumbleweed ([docs/support.md](../support.md)).

<a id="contribute"></a>
## Участь

- Перекласти інтерфейс українською чи іншою мовою (див. [CONTRIBUTING.md](../../CONTRIBUTING.md#translations)).
- Спробувати на неперевіреній системі й розповісти в [#5](https://github.com/onurbaydas/haznedar/issues/5).
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## Ліцензія

Вільне ПЗ під **GNU Affero General Public License v3.0 або новішою** ([LICENSE](../../LICENSE)).
