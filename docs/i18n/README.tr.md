<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>Zaten kullandığınız Linux'u bir NAS'a dönüştürün.</strong><br>
Diskler, havuzlar, paylaşımlar, anlık görüntüler, yedekler ve dosya servisleri tek bir web arayüzünden. Yapılan her değişiklik kaydedilir; kaldırdığınızda sistem tam olarak eski hâline döner.</p>

<p align="center">
<a href="../../README.md">English</a> ·
Türkçe ·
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
<a href="README.ko.md">한국어</a> ·
<a href="README.ar.md">العربية</a>
</p>

<p align="center">
  <a href="https://github.com/onurbaydas/haznedar/releases/latest"><img src="https://img.shields.io/github/v/release/onurbaydas/haznedar?style=flat&color=187a4e&label=s%C3%BCr%C3%BCm" alt="Son sürüm"></a>
  <a href="https://github.com/onurbaydas/haznedar/actions/workflows/ci.yml"><img src="https://github.com/onurbaydas/haznedar/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="../../LICENSE"><img src="https://img.shields.io/badge/Lisans-AGPL_3.0-blue.svg" alt="Lisans: AGPL-3.0"></a>
  <img src="https://img.shields.io/badge/Linux-amd64-333?logo=linux&logoColor=white" alt="Linux amd64">
</p>

<p align="center">
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ Canlı demo</b></a> ·
  <a href="#kurulum">Kurulum</a> ·
  <a href="../try-in-a-vm.md">Sanal makinede deneyin</a> ·
  <a href="../features.md">Tüm özellikler</a> ·
  <a href="#katki">Katkı</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">Tartışmalar</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar turu" width="100%"></p>

NAS sistemlerinin çoğu işletim sisteminizin *yerine geçmek* ister: makineyi baştan kurar ve
ona teslim edersiniz. Haznedar ise zaten kullandığınız Debian, Ubuntu, Fedora, Rocky, Alma,
Arch, openSUSE veya Alpine üzerine kurulan bir programdır. Yalnızca bir özelliğin ihtiyaç duyduğu
paketleri, sistemin kendi paket yöneticisiyle kurar. Dokunduğu her dosyayı, paketi, servisi ve
ayarı kaydeder. `haznedar uninstall` hepsini geri alır; havuzlarınız ve dosyalarınız yerinde
kalır.

> **Durum: 0.3, beta.** [docs/features.md](../features.md) dosyasında "bitti" olarak
> listelenen her özellik, gerçek sanal makinelerdeki uçtan uca testlerimizi geçiyor: kurulum
> testi on dört sistemde, özellik testi on üç sistemde (Alpine'de şimdilik havuzlar ve
> paylaşımlar, [docs/support.md](../support.md)). Kaldırmanın ardından
> sistem önceki hâliyle birebir aynı: paketler, `/etc` ve `/usr/local` altındaki her dosya
> (hash ile), birimler, servisler, bağlamalar, güvenlik duvarı, hesaplar. Henüz pek çok gerçek
> NAS cihazında çalışmadı ve güvenliğini proje dışından kimse incelemedi. Önce boş bir makinede
> ya da sanal makinede deneyin, neyin bozulduğunu
> [#5](https://github.com/onurbaydas/haznedar/issues/5)'te bize anlatın.

## 30 saniyede deneyin

| | |
|---|---|
| **Sadece bakmak** | [Çevrim içi demoyu](https://onurbaydas.github.io/haznedar/demo/) gezin: uydurma bir aile NAS'ı. Kurulacak bir şey yok, hiçbir değişiklik kaydedilmiyor. |
| **Deneme sanal makinesi** | İki boş diskli, içinde Haznedar olan bir Debian sanal makinesi, dört komutla: [Sanal makinede deneyin](../try-in-a-vm.md). |
| **Kendi sunucunuz** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## Neler var?

- **Korkusuzca havuz kurmak.** Diskleri seçin; Haznedar onlar için en güvenli düzeni önerir: ZFS
  ayna veya RAIDZ, Btrfs RAID1, ya da ext4/XFS ile Linux RAID. İsterseniz LUKS2 şifreleme. Çalışan
  sistemi taşıyan veya kullanımda olan diskler hiç sunulmaz. İçinde veri olan diskler ancak
  adlarını yazdıktan sonra kullanılabilir.
- **Her cihaz için paylaşım.**
  - Windows ve macOS için SMB: Time Machine, geri dönüşüm kutusu, "Önceki Sürümler".
  - Linux için NFS.
  - WebDAV, SFTP, FTP/FTPS, S3, iSCSI ve DLNA.
  - Kullanıcı ve grup bazında erişim, boyut sınırları.
- **Anlık görüntü, yedek, kopya.**
  - Saklama süreli, zamanlanmış ZFS ve Btrfs anlık görüntüleri.
  - Geri yüklemeden önce bir anlık görüntü daha alınır, böylece geri yükleme de geri alınabilir.
  - Başka bir havuza ya da sunucuya replikasyon, restic ile şifreli yedek, rclone ile bulut eşitleme.
- **Her değişiklik kayıt altında.**
  - Her işlem bir işlem bütünüdür: başarısız olan bir adım, kendinden öncekilerin hepsini geri alır.
  - Bir çökme, bir sonraki açılışta geri alınır.
  - Etkinlik sayfası neyin, kim tarafından, hangi komutlarla yapıldığını gösterir.
- **Ölmekte olan diski fark eder.**
  - SMART sağlığı, zamanlanmış öz testler ve scrub işlemleri.
  - E-posta, ntfy, Gotify, Telegram, Matrix, Pushover, Slack, Discord veya webhook ile uyarılar.
  - Prometheus metrikleri ([uyarı kuralları](../../contrib/prometheus) dahil).
- **Sade dil, açık ya da koyu tema.** Hiç sunucu kurmamış biri için yazıldı; her ayrıntı bir tık
  derinde. Türkçe ve İngilizce arayüz (Almanca, İspanyolca, Fransızca, Brezilya Portekizcesi ve Rusça makine destekli çevirilerle, anadili konuşanların gözden geçirmesini bekliyor), CLI ve token'lı REST API. Linux hesaplarınızla giriş,
  isteğe bağlı iki adımlı doğrulama.

Kota, var olan havuzları devralma, UPS ve Active Directory gibi diğer her şey, neyin bittiği ve
neyin hâlâ test edildiğiyle birlikte **[tam özellik listesinde](../features.md)**.

<a id="kurulum"></a>
## Kurulum

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

1. Kurulum betiği indirilen dosyanın SHA-256 özetini doğrular ve `haznedar install` komutunu
   çalıştırır. Bu komut servisi kurar ve firewalld ya da ufw etkinse 8421 numaralı portu açar.
2. Ardından `https://<sunucu>:8421` adresini açın ve kendinden imzalı sertifikayı bir kez kabul edin.
3. `root` olarak ya da `wheel`, `sudo`, `admin` veya `haznedar-admins` grubundaki bir hesapla giriş
   yapın.

Güncellemek için aynı komutu yeniden çalıştırın. Haznedar'ı ve yaptığı her değişikliği kaldırmak
için (havuzlarınız ve dosyalarınız kalır):

```sh
sudo haznedar uninstall
```

Desteklenen sistemler ve diğerlerinin neden (henüz) desteklenmediği: [docs/support.md](../support.md).

**Test edilen sistemler:**
- Debian 12 ve 13
- Ubuntu 24.04 ve 26.04
- Fedora 44
- Rocky Linux 10
- AlmaLinux 9
- Arch Linux
- openSUSE Tumbleweed

Tarihler ve sonuçlar [PROGRESS.md](../../PROGRESS.md) dosyasında.

Güvenlik sorunlarını lütfen gizli olarak bildirin: [SECURITY.md](../../SECURITY.md).

<a id="katki"></a>
## Katkı

Haznedar'ı tek bir kişi, yapay zekâ kodlama ajanlarıyla birlikte geliştiriyor; ajanların
kuralları [AGENTS.md](../../AGENTS.md) dosyasında. Sıradan bir yan projeden daha fazla göze ve
ele ihtiyacı var. **Her pull request okunur ve yanıtlanır.**

- **Çeviri:** arayüzü kendi dilinize çevirin, kısmi çeviri de işe yarar.
  [Almanca](https://github.com/onurbaydas/haznedar/issues/6) ·
  [İspanyolca](https://github.com/onurbaydas/haznedar/issues/7) ·
  [Fransızca](https://github.com/onurbaydas/haznedar/issues/8) ·
  [Rusça](https://github.com/onurbaydas/haznedar/issues/9) ·
  [Portekizce](https://github.com/onurbaydas/haznedar/issues/10)
- **Uyarı kanalı:** [Telegram](https://github.com/onurbaydas/haznedar/issues/11) ·
  [Matrix](https://github.com/onurbaydas/haznedar/issues/12) ·
  [Pushover](https://github.com/onurbaydas/haznedar/issues/13)
- **Test:** henüz denemediğimiz bir sistemde çalıştırın ve sonucu
  [#5](https://github.com/onurbaydas/haznedar/issues/5)'te anlatın. Arm64 kart, gerçek UPS ya da
  Active Directory alanı olanların raporları özellikle değerli.
- **İlk katkı için:** [tüm "good first issue"lar](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) ·
  [CONTRIBUTING.md](../../CONTRIBUTING.md)

## Lisans

Haznedar özgür yazılımdır: **GNU Affero Genel Kamu Lisansı v3.0 veya sonrası**
([LICENSE](../../LICENSE)). Kullanabilir, inceleyebilir, değiştirebilir ve paylaşabilirsiniz.
Değiştirilmiş bir Haznedar'ı başkalarına ağ üzerinden sunarsanız, kaynak kodunu da onlara sunmanız
gerekir.
