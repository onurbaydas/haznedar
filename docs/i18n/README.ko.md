<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>지금 쓰고 있는 Linux를 NAS로 바꾸세요.</strong><br>
디스크, 풀, 공유, 스냅샷, 백업, 파일 서비스를 하나의 웹 화면에서. 모든 변경이 기록되므로 제거하면 시스템이 원래대로 정확히 돌아갑니다.</p>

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
<a href="README.ja.md">日本語</a> ·
한국어 ·
<a href="README.ar.md">العربية</a>
</p>

<p align="center">
  <a href="https://github.com/onurbaydas/haznedar/releases/latest"><img src="https://img.shields.io/github/v/release/onurbaydas/haznedar?style=flat&color=187a4e&label=release" alt="release"></a>
  <a href="https://github.com/onurbaydas/haznedar/actions/workflows/ci.yml"><img src="https://github.com/onurbaydas/haznedar/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="../../LICENSE"><img src="https://img.shields.io/badge/License-AGPL_3.0-blue.svg" alt="AGPL-3.0"></a>
</p>

<p align="center">
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ 온라인 데모</b></a> ·
  <a href="#install">설치</a> ·
  <a href="../try-in-a-vm.md">VM에서 써 보기</a> ·
  <a href="../features.md">전체 기능</a> ·
  <a href="#contribute">기여하기</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">토론</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> 이 번역은 AI로 작성되었습니다. 원어민의 개선을 환영합니다.

대부분의 NAS 시스템은 여러분의 운영체제 *자체*가 되려고 합니다. 기계를 새로 설치하고 넘겨줘야 하죠. Haznedar는 이미 쓰고 있는 Debian, Ubuntu, Fedora, Rocky, Alma, Arch, openSUSE 위에 설치하는 프로그램입니다. 기능에 필요한 것만 시스템의 패키지 관리자로 설치하고, 건드린 모든 파일·패키지·서비스·설정을 기록합니다. `haznedar uninstall`은 이를 모두 되돌리며, 풀과 파일은 그대로 남습니다.

> **상태: 0.2, 초기 단계.** [docs/features.md](../features.md)에서 완료로 표시된 모든 기능은 실제 VM에서 엔드투엔드 테스트를 통과합니다. 설치 테스트는 9개 시스템, 기능 테스트는 그중 8개 시스템입니다. 제거 후에는 이전과 똑같은 상태가 됩니다. 먼저 여분의 기계나 VM에서 써 보고, 문제가 있으면 [#5](https://github.com/onurbaydas/haznedar/issues/5)에 알려 주세요.

## 30초 만에 써 보기

| | |
|---|---|
| **구경만** | [온라인 데모](https://onurbaydas.github.io/haznedar/demo/)를 둘러보세요. 가상의 가족용 NAS로, 설치할 것도 없고 아무것도 저장되지 않습니다. |
| **일회용 VM** | 빈 디스크 두 개와 Haznedar가 들어 있는 Debian VM: [VM에서 써 보기](../try-in-a-vm.md). |
| **내 서버** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## 할 수 있는 일

- **걱정 없는 풀 만들기**: 디스크를 고르면 가장 안전한 구성(ZFS 미러 또는 RAIDZ, Btrfs RAID1, ext4/XFS의 Linux RAID)을 추천하며, LUKS2 암호화도 선택할 수 있습니다. 시스템 디스크나 사용 중인 디스크는 절대 제시되지 않습니다.
- **모든 기기를 위한 공유**: Windows와 macOS용 SMB(Time Machine, 휴지통, '이전 버전'), NFS, WebDAV, SFTP, FTP/FTPS, S3, iSCSI, DLNA.
- **스냅샷, 백업, 복제**: 예약된 ZFS·Btrfs 스냅샷, 복제, restic 암호화 백업, rclone 클라우드 동기화.
- **모든 변경 기록**: 각 작업은 트랜잭션이며, 한 단계가 실패하면 그 이전 단계를 모두 되돌립니다. 활동 페이지에서 정확한 명령을 볼 수 있습니다.
- **디스크 이상을 감지**: SMART, 예약된 자가 진단과 scrub, 이메일·ntfy·Gotify·Slack·Discord·webhook 알림, Prometheus 지표.

나머지는 [전체 기능 목록](../features.md)에 있습니다.

<a id="install"></a>
## 설치

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

그다음 `https://<서버>:8421`을 열고 `root` 또는 `wheel`, `sudo`, `admin`, `haznedar-admins` 그룹의 계정으로 로그인하세요. 제거(풀과 파일은 남음):

```sh
sudo haznedar uninstall
```

Debian 12·13, Ubuntu 24.04·26.04, Fedora 44, Rocky Linux 10, AlmaLinux 9, Arch Linux, openSUSE Tumbleweed에서 테스트했습니다([docs/support.md](../support.md)).

<a id="contribute"></a>
## 기여하기

- 화면을 한국어나 다른 언어로 번역하기([CONTRIBUTING.md](../../CONTRIBUTING.md#translations) 참고).
- 테스트되지 않은 시스템에서 써 보고 [#5](https://github.com/onurbaydas/haznedar/issues/5)에 결과 공유하기.
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## 라이선스

**GNU Affero General Public License v3.0 이상**의 자유 소프트웨어입니다([LICENSE](../../LICENSE)).
