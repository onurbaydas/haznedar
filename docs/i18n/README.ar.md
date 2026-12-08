<p align="center"><img src="../assets/logo.svg" alt="Haznedar" width="320"></p>

<p align="center"><strong>حوِّل نظام لينكس الذي تستخدمه بالفعل إلى NAS.</strong><br>
الأقراص ومجمّعات التخزين والمشاركات واللقطات والنسخ الاحتياطية وخدمات الملفات من واجهة ويب واحدة. يُسجَّل كل تغيير، لذا تعيد إزالة التثبيت النظام تمامًا كما كان.</p>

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
<a href="README.ko.md">한국어</a> ·
العربية
</p>

<p align="center">
  <a href="https://github.com/onurbaydas/haznedar/releases/latest"><img src="https://img.shields.io/github/v/release/onurbaydas/haznedar?style=flat&color=187a4e&label=release" alt="release"></a>
  <a href="https://github.com/onurbaydas/haznedar/actions/workflows/ci.yml"><img src="https://github.com/onurbaydas/haznedar/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="../../LICENSE"><img src="https://img.shields.io/badge/License-AGPL_3.0-blue.svg" alt="AGPL-3.0"></a>
</p>

<p align="center">
  <a href="https://onurbaydas.github.io/haznedar/demo/"><b>▶ عرض تجريبي مباشر</b></a> ·
  <a href="#install">التثبيت</a> ·
  <a href="../try-in-a-vm.md">جرّبه في آلة افتراضية</a> ·
  <a href="../features.md">كل الميزات</a> ·
  <a href="#contribute">المساهمة</a> ·
  <a href="https://github.com/onurbaydas/haznedar/discussions">النقاشات</a>
</p>

<p align="center"><img src="../assets/screenshots/tour.gif" alt="Haznedar" width="100%"></p>

> [!NOTE]
> أُنجزت هذه الترجمة بمساعدة الذكاء الاصطناعي. نرحّب كثيرًا بتحسينات المتحدثين الأصليين.

معظم أنظمة NAS تريد أن *تكون* نظام تشغيلك: تعيد تثبيت الجهاز وتسلّمه لها. أما Haznedar فهو برنامج تثبّته على Debian أو Ubuntu أو Fedora أو Rocky أو Alma أو Arch أو openSUSE الموجود لديك. يثبّت فقط ما تحتاجه الميزة عبر مدير حزم النظام، ويسجّل كل ملف وحزمة وخدمة وإعداد يلمسه. يتراجع `haznedar uninstall` عن كل ذلك، وتبقى مجمّعاتك وملفاتك.

> **الحالة: 0.2، مرحلة مبكرة.** كل ميزة مُعلَّمة بأنها مكتملة في [docs/features.md](../features.md) تجتاز اختباراتنا الشاملة على آلات افتراضية حقيقية: اختبار التثبيت على تسعة أنظمة، واختبار الميزات على ثمانية منها. بعد إزالة التثبيت تعود الأنظمة مطابقة لما كانت عليه. جرّبه أولًا على جهاز احتياطي أو آلة افتراضية، وأخبرنا بما لا يعمل في [#5](https://github.com/onurbaydas/haznedar/issues/5).

## جرّبه في 30 ثانية

| | |
|---|---|
| **مجرد نظرة** | تصفّح [العرض التجريبي](https://onurbaydas.github.io/haznedar/demo/): NAS عائلي متخيَّل، لا شيء لتثبيته، ولا يُحفظ أي تغيير. |
| **آلة افتراضية مؤقتة** | آلة Debian افتراضية بقرصين فارغين وفيها Haznedar: [جرّبه في آلة افتراضية](../try-in-a-vm.md). |
| **خادمك** | `curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh \| sudo sh` |

## ماذا يفعل

- **مجمّعات بلا خوف**: اختر الأقراص وسيقترح Haznedar أكثر الترتيبات أمانًا (مرآة ZFS أو RAIDZ، أو Btrfs RAID1، أو Linux RAID مع ext4/XFS)، مع تشفير LUKS2 اختياري. لا تُعرض أبدًا أقراص النظام أو الأقراص المستخدمة.
- **مشاركات لكل جهاز**: SMB لويندوز وmacOS (‏Time Machine، سلة المحذوفات، «الإصدارات السابقة»)، وNFS وWebDAV وSFTP وFTP/FTPS وS3 وiSCSI وDLNA.
- **لقطات ونسخ احتياطية ونسخ متماثل**: لقطات ZFS وBtrfs مجدولة، ونسخ متماثل، ونسخ احتياطية مشفّرة باستخدام restic، ومزامنة سحابية باستخدام rclone.
- **كل تغيير مُسجَّل**: كل إجراء معاملة؛ وإذا فشلت خطوة يُتراجع عن كل ما قبلها. تعرض صفحة النشاط الأوامر الدقيقة.
- **ينبّهك عندما يوشك قرص على التلف**: ‏SMART، واختبارات ذاتية وscrub مجدولة، وتنبيهات عبر البريد أو ntfy أو Gotify أو Slack أو Discord أو webhook، ومقاييس Prometheus.

كل ما عدا ذلك موجود في [القائمة الكاملة للميزات](../features.md).

<a id="install"></a>
## التثبيت

```sh
curl -fsSL https://github.com/onurbaydas/haznedar/releases/latest/download/install.sh | sudo sh
```

ثم افتح `https://<الخادم>:8421` وسجّل الدخول بحساب `root` أو بحساب في إحدى المجموعات `wheel` أو `sudo` أو `admin` أو `haznedar-admins`. للإزالة (تبقى المجمّعات والملفات):

```sh
sudo haznedar uninstall
```

جُرِّب على Debian 12 و13، وUbuntu 24.04 و26.04، وFedora 44، وRocky Linux 10، وAlmaLinux 9، وArch Linux، وopenSUSE Tumbleweed ‏([docs/support.md](../support.md)).

<a id="contribute"></a>
## المساهمة

- ترجمة الواجهة إلى العربية أو لغة أخرى (انظر [CONTRIBUTING.md](../../CONTRIBUTING.md#translations)).
- تجربته على نظام لم يُختبر بعد ومشاركة النتيجة في [#5](https://github.com/onurbaydas/haznedar/issues/5).
- [Good first issues](https://github.com/onurbaydas/haznedar/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [CONTRIBUTING.md](../../CONTRIBUTING.md)

## الترخيص

برمجيات حرة بموجب **رخصة جنو أفيرو العمومية الإصدار 3.0 أو أحدث** ‏([LICENSE](../../LICENSE)).
