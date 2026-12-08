<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>Transforme o Linux que você já usa em um NAS.</strong><br>
Discos, pools, compartilhamentos, snapshots, backups e serviços de arquivos em uma única interface web. Cada mudança é registrada, então a desinstalação devolve o sistema exatamente como era.</p>

<p align="center">
<a href="../../README.md">English</a> ·
<a href="README.tr.md">Türkçe</a> ·
<a href="README.de.md">Deutsch</a> ·
<a href="README.fr.md">Français</a> ·
<a href="README.es.md">Español</a> ·
Português ·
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
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ Demo online</b></a> ·
  <a href="#install">Instalação</a> ·
  <a href="../try-in-a-vm.md">Testar em uma VM</a> ·
  <a href="../features.md">Todos os recursos</a> ·
  <a href="#contribute">Contribuir</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">Discussões</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> Esta tradução foi feita com IA. Melhorias de falantes nativos são muito bem-vindas.

A maioria dos sistemas NAS quer *ser* o seu sistema operacional: você reinstala a máquina e entrega a ele. O Haznedar é um programa que você instala no Debian, Ubuntu, Fedora, Rocky, Alma, Arch ou openSUSE que já tem. Ele instala só o que um recurso precisa, pelo gerenciador de pacotes do sistema, e anota cada arquivo, pacote, serviço e ajuste que toca. `haznedar uninstall` desfaz tudo; seus pools e arquivos ficam.

> **Estado: 0.2, inicial.** Cada recurso marcado como pronto em [docs/features.md](../features.md) passa nos nossos testes de ponta a ponta em VMs reais: o teste de instalação em nove sistemas e o de recursos em oito deles. Depois da desinstalação, ficam idênticos a antes. Teste primeiro em uma máquina reserva ou VM e conte o que falhou em [#5](https://github.com/onurbaydas/haznedar/issues/5).

## Teste em 30 segundos

| | |
|---|---|
| **Só olhar** | Navegue pela [demo online](https://onurbaydas.github.io/haznedar/demo/): um NAS familiar inventado, nada para instalar, nada é salvo. |
| **VM descartável** | Uma VM Debian com dois discos vazios e o Haznedar dentro: [Testar em uma VM](../try-in-a-vm.md). |
| **Seu servidor** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## O que ele faz

- **Pools sem medo**: escolha os discos e o Haznedar recomenda o layout mais seguro (espelho ZFS ou RAIDZ, Btrfs RAID1, RAID Linux com ext4/XFS), com criptografia LUKS2 opcional. Discos do sistema ou em uso nunca são oferecidos.
- **Compartilhamentos para todo aparelho**: SMB para Windows e macOS (Time Machine, lixeira, "Versões anteriores"), NFS, WebDAV, SFTP, FTP/FTPS, S3, iSCSI e DLNA.
- **Snapshots, backups, cópias**: snapshots ZFS e Btrfs agendados, replicação, backups criptografados com restic, sincronização com a nuvem via rclone.
- **Toda mudança registrada**: cada ação é uma transação; um passo que falha desfaz tudo o que veio antes. A página Atividade mostra os comandos exatos.
- **Percebe quando um disco está morrendo**: SMART, autotestes e scrubs agendados, alertas por e-mail, ntfy, Gotify, Slack, Discord ou webhook, métricas Prometheus.

Todo o resto está na [lista completa de recursos](../features.md).

<a id="install"></a>
## Instalação

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

Depois abra `https://<servidor>:8421` e entre como `root` ou com uma conta dos grupos `wheel`, `sudo`, `admin` ou `haznedar-admins`. Para remover (pools e arquivos ficam):

```sh
sudo haznedar uninstall
```

Testado no Debian 12 e 13, Ubuntu 24.04 e 26.04, Fedora 44, Rocky Linux 10, AlmaLinux 9, Arch Linux e openSUSE Tumbleweed ([docs/support.md](../support.md)).

<a id="contribute"></a>
## Contribuir

- Traduzir a interface: [português](https://github.com/onurbaydas/haznedar/issues/10) e outros idiomas.
- Testar em um sistema ainda não testado e contar em [#5](https://github.com/onurbaydas/haznedar/issues/5).
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## Licença

Software livre sob a **GNU Affero General Public License v3.0 ou posterior** ([LICENSE](../../LICENSE)).
