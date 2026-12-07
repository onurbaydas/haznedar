// Türkçe. Keys are the English text exactly as written in t('…') (and the step titles the server
// sends); {name}-style placeholders stay as they are. A key ending in a placeholder also matches
// server titles such as "Create pool tank".
export const tr: Record<string, string> = {
  // navigation and shell
  'Overview': 'Genel bakış', 'Storage': 'Depolama', 'Shares': 'Paylaşımlar', 'Users': 'Kullanıcılar', 'Activity': 'Etkinlik', 'Settings': 'Ayarlar',
  'Main': 'Ana menü', 'Language': 'Dil', 'Light or dark': 'Açık veya koyu tema', 'Sign out': 'Çıkış yap', 'Page not found.': 'Sayfa bulunamadı.',

  // sign-in
  'Sign in with an administrator account of this server.': 'Bu sunucunun yönetici hesabıyla oturum açın.',
  'User name': 'Kullanıcı adı', 'Password': 'Parola', 'Code from your authenticator app': 'Doğrulama uygulamanızdaki kod', 'Sign in': 'Oturum aç',

  // states
  'Online': 'Çevrimiçi', 'Healthy': 'Sağlıklı', 'Free': 'Boş', 'Done': 'Tamam', 'Degraded': 'Bozulmuş', 'Warning': 'Uyarı', 'Rebuilding': 'Yeniden oluşturuluyor',
  'Running': 'Çalışıyor', 'Locked': 'Kilitli', 'Has data': 'Veri içeriyor', 'Faulted': 'Arızalı', 'Failing': 'Arızalanıyor', 'Unavailable': 'Erişilemiyor',
  'Failed': 'Başarısız', 'In use': 'Kullanımda', 'In a pool': 'Bir havuzda', 'Unknown': 'Bilinmiyor',
  'online': 'çevrimiçi', 'degraded': 'bozulmuş', 'faulted': 'arızalı', 'locked': 'kilitli', 'unavailable': 'erişilemiyor',

  // job dialog
  'undone': 'geri alındı', 'Working… you can close this window once it has finished.': 'Çalışıyor… bittiğinde bu pencereyi kapatabilirsiniz.',
  'Done.': 'Tamamlandı.', 'It did not work, and nothing was changed.': 'İşlem başarısız oldu; sistemde hiçbir şey değiştirilmedi.',
  'Some changes could not be undone; they stay recorded and are undone on the next try or on uninstall:': 'Bazı değişiklikler geri alınamadı; kayıtlı kalıyorlar ve bir sonraki denemede ya da kaldırmada geri alınacaklar:',
  'Show the exact commands and files': 'Tam komutları ve dosyaları göster', 'Close': 'Kapat',

  // overview
  'Pool {name} is {state}.': '{name} havuzu {state}.', 'Disk {name} ({model}): {problem}': '{name} diski ({model}): {problem}',
  'Pool {name} is {pct}% full.': '{name} havuzu %{pct} dolu.', 'Create a storage pool from your disks': 'Disklerinizden bir depolama havuzu oluşturun',
  'Add the people who will use the shares': 'Paylaşımları kullanacak kişileri ekleyin', 'Create a shared folder': 'Paylaşılan bir klasör oluşturun',
  'Getting started': 'Başlarken', 'Health': 'Sağlık', 'Everything looks healthy.': 'Her şey sağlıklı görünüyor.', 'Pools': 'Havuzlar', 'No pools yet.': 'Henüz havuz yok.',
  'Disks': 'Diskler', '{n} disks, {free} free.': '{n} disk, {free} boş.', '{n} shared folders.': '{n} paylaşılan klasör.', 'This server': 'Bu sunucu',
  'Name': 'Ad', 'System': 'Sistem', 'Kernel': 'Çekirdek', 'Haznedar': 'Haznedar',

  // storage
  'New pool': 'Yeni havuz', 'Encrypted': 'Şifreli', 'Adopted': 'Sahiplenildi', 'Remove…': 'Kaldır…', '{used} used of {size}': '{size} alanın {used} kadarı kullanılıyor',
  'Disks and details': 'Diskler ve ayrıntılar', 'Disk': 'Disk', 'State': 'Durum',
  'No pools yet. A pool joins one or more disks into one storage space, with protection against disk failure when there are two or more.':
    'Henüz havuz yok. Havuz, bir veya daha fazla diski tek bir depolama alanında birleştirir; iki veya daha fazla diskle disk arızasına karşı koruma sağlar.',
  'Model': 'Model', 'Size': 'Boyut', 'Type': 'Tür', 'Use': 'Kullanım', 'pool {name}': '{name} havuzu', 'In pool {name}': '{name} havuzunda', 'no SMART': 'SMART yok', 'Details': 'Ayrıntılar',
  'Remove pool {name}': '{name} havuzunu kaldır', 'Stop using it, keep the data': 'Kullanmayı bırak, verileri koru',
  'The pool is unmounted and Haznedar forgets it. The disks keep everything; the pool can be adopted again later.':
    'Havuz ayrılır ve Haznedar onu unutur. Disklerdeki her şey yerinde kalır; havuz daha sonra yeniden sahiplenilebilir.',
  'Destroy it and erase the data': 'Yok et ve verileri sil', 'Everything on the pool is lost for good. The disks become free.': 'Havuzdaki her şey kalıcı olarak kaybolur. Diskler boşa çıkar.',
  'Type {name} to confirm': 'Onaylamak için {name} yazın', 'Cancel': 'Vazgeç', 'Destroy': 'Yok et', 'Remove': 'Kaldır', 'Disk {name}': '{name} diski',
  'Serial': 'Seri numarası', 'Stable path': 'Kalıcı yol',
  'This disk does not report SMART health (virtual disks and some USB adapters do not).': 'Bu disk SMART sağlık bilgisi vermiyor (sanal diskler ve bazı USB adaptörleri vermez).',
  'Temperature': 'Sıcaklık', 'Powered on': 'Çalışma süresi', '{n} hours': '{n} saat', 'Wear': 'Aşınma', 'Reallocated sectors': 'Yeniden ayrılan sektörler',
  'Pending sectors': 'Bekleyen sektörler', 'Run a short test': 'Kısa test çalıştır', 'Run a long test': 'Uzun test çalıştır',
  'The test runs inside the disk; check back later for the result.': 'Test diskin kendi içinde çalışır; sonuç için daha sonra tekrar bakın.',
  'Everything the disk reports': 'Diskin bildirdiği her şey',

  // pool wizard
  'Choose at least one disk.': 'En az bir disk seçin.', '1. Disks': '1. Diskler', '2. Name': '2. Ad', '3. How the disks are combined': '3. Diskler nasıl birleştirilsin',
  '4. Encryption': '4. Şifreleme', 'There are no unused disks. Disks with the system or in use are never offered.': 'Kullanılmayan disk yok. Sistem diski ve kullanımdaki diskler hiçbir zaman önerilmez.',
  'Disk {name} is not empty. Everything on it will be erased.': '{name} diski boş değil. Üzerindeki her şey silinecek.',
  'Type {name} to allow erasing it': 'Silinmesine izin vermek için {name} yazın', 'Pool name': 'Havuz adı',
  'Lower-case letters, digits and _. The pool appears at {path}.': 'Küçük harf, rakam ve _. Havuz {path} konumunda görünür.',
  'Recommended': 'Önerilen', 'Haznedar chooses the safest layout for these disks.': 'Haznedar bu diskler için en güvenli düzeni seçer.', 'Choose myself': 'Kendim seçeceğim',
  'Layout': 'Düzen', '{n}+ disks': '{n}+ disk', 'File system': 'Dosya sistemi', 'Compression': 'Sıkıştırma', 'recommended': 'önerilen', 'off': 'kapalı',
  '0 = detect': '0 = otomatik', 'Mount point': 'Bağlama noktası', 'optional': 'isteğe bağlı',
  'Encrypt the disks (LUKS2)': 'Diskleri şifrele (LUKS2)', 'Protects the data when a disk is stolen or sent for repair.': 'Bir disk çalındığında veya tamire gönderildiğinde verileri korur.',
  'Passphrase (12+ characters)': 'Parola (12+ karakter)', 'Passphrase again': 'Parola (tekrar)', 'Unlock automatically at boot': 'Açılışta otomatik kilidi aç',
  'A key file is kept on the system disk. Turn this off to type the passphrase after every restart: safer if the whole server is stolen.':
    'Sistem diskinde bir anahtar dosyası tutulur. Her yeniden başlatmada parolayı yazmak için bunu kapatın: sunucunun tamamı çalınırsa daha güvenlidir.',
  'Write the passphrase down somewhere safe. Without it the data cannot be recovered.': 'Parolayı güvenli bir yere yazın. Parola olmadan veriler kurtarılamaz.',
  'Summary': 'Özet', 'about {size} usable': 'yaklaşık {size} kullanılabilir', 'Hide the steps': 'Adımları gizle', 'What exactly will happen?': 'Tam olarak ne yapılacak?',
  'Create pool': 'Havuz oluştur',
  'On this system the ZFS module is compiled for the running kernel during setup, which takes several minutes. After a kernel update it must be rebuilt before the pool can be used again.':
    'Bu sistemde ZFS modülü kurulum sırasında çalışan çekirdek için derlenir; bu birkaç dakika sürer. Bir çekirdek güncellemesinden sonra havuz yeniden kullanılmadan önce modülün yeniden derlenmesi gerekir.', 'Btrfs': 'Btrfs', 'Linux RAID': 'Linux RAID', 'Linux RAID (mdadm)': 'Linux RAID (mdadm)', 'LVM': 'LVM', 'Single disk': 'Tek disk', 'ZFS': 'ZFS',
  'Checksums every block and repairs damage itself; snapshots, compression. The best choice when available.':
    'Her bloğun sağlama toplamını tutar ve bozulmayı kendisi onarır; anlık görüntü, sıkıştırma. Kullanılabiliyorsa en iyi seçim.',
  'Checksums, snapshots and compression, built into Linux.': 'Sağlama toplamı, anlık görüntü ve sıkıştırma; Linux\'a yerleşik.',
  'Classic Linux software RAID with ext4 or XFS on top: simple and fast, no checksums.': 'Üzerinde ext4 veya XFS bulunan klasik Linux yazılım RAID\'i: basit ve hızlı, sağlama toplamı yok.',
  'A volume group for block volumes (iSCSI) and file systems.': 'Blok birimleri (iSCSI) ve dosya sistemleri için bir birim grubu.',
  'One disk, one file system: no protection.': 'Tek disk, tek dosya sistemi: koruma yok.',
  'No protection: if any disk fails, everything in the pool is lost. Fastest and largest.': 'Koruma yok: herhangi bir disk arızalanırsa havuzdaki her şey kaybolur. En hızlı ve en büyük.',
  'No protection against a disk failure; keep backups.': 'Disk arızasına karşı koruma yok; yedek alın.',
  'Three copies of everything: any two disks can fail.': 'Her şeyin üç kopyası: herhangi iki disk arızalanabilir.',
  'Mirrored pairs, striped: one disk in each pair can fail.': 'Şeritlenmiş ayna çiftleri: her çiftten bir disk arızalanabilir.',
  "One disk's worth of parity: any one disk can fail.": 'Bir disklik eşlik: herhangi bir disk arızalanabilir.',
  "Two disks' worth of parity: any two disks can fail.": 'İki disklik eşlik: herhangi iki disk arızalanabilir.',
  "Three disks' worth of parity: any three disks can fail.": 'Üç disklik eşlik: herhangi üç disk arızalanabilir.',

  // shares
  'New share': 'Yeni paylaşım', 'Create a storage pool first; shares live on a pool.': 'Önce bir depolama havuzu oluşturun; paylaşımlar bir havuzda bulunur.',
  'Where': 'Konum', 'Access': 'Erişim', 'Shared over': 'Paylaşım yolu', 'limit {size}': 'sınır {size}', 'Edit': 'Düzenle', 'Delete…': 'Sil…', 'guests': 'misafirler', 'nobody yet': 'henüz kimse',
  'No shares yet. A share is a folder that people reach over the network from Windows, macOS, Linux or a phone.':
    'Henüz paylaşım yok. Paylaşım, insanların Windows, macOS, Linux veya telefondan ağ üzerinden eriştiği bir klasördür.',
  'Delete share {name}': '{name} paylaşımını sil', 'Stop sharing, keep the files': 'Paylaşmayı bırak, dosyaları koru',
  'The folder {path} and everything in it stays on the pool.': '{path} klasörü ve içindeki her şey havuzda kalır.', 'Delete the files too': 'Dosyaları da sil',
  'The folder and every file in it are deleted for good.': 'Klasör ve içindeki tüm dosyalar kalıcı olarak silinir.', 'Delete': 'Sil',
  'Each extra option needs the form "name = value".': 'Her ek seçenek "ad = değer" biçiminde olmalı.',
  'Turn on SMB, NFS or both, or the folder is not shared at all.': 'SMB\'yi, NFS\'i veya ikisini açın; aksi halde klasör hiç paylaşılmaz.',
  'Share {name}': '{name} paylaşımı', 'e.g. family, media, backup': 'örn. aile, medya, yedek', 'Pool': 'Havuz', 'Description': 'Açıklama',
  'Size limit in GB': 'GB cinsinden boyut sınırı', '0 = no limit': '0 = sınırsız', 'Who can use it': 'Kimler kullanabilir', 'There are no users yet.': 'Henüz kullanıcı yok.',
  'Add users': 'Kullanıcı ekle', 'has no SMB password yet': 'henüz SMB parolası yok', 'No access': 'Erişim yok', 'Read only': 'Salt okunur', 'Read and write': 'Okuma ve yazma', 'group': 'grup',
  'Windows, macOS and phones (SMB)': 'Windows, macOS ve telefonlar (SMB)', 'Share over SMB': 'SMB ile paylaş', 'Guests (no password)': 'Misafirler (parolasız)',
  'Not allowed': 'İzin yok', 'Can read': 'Okuyabilir', 'Can read and write': 'Okuyup yazabilir', 'Use as a Time Machine backup target for Macs': 'Mac\'ler için Time Machine yedekleme hedefi olarak kullan',
  'Time Machine size limit in GB': 'GB cinsinden Time Machine boyut sınırı', 'Keep deleted files in a .recycle folder': 'Silinen dosyaları .recycle klasöründe tut',
  'Show snapshots as "Previous Versions" in Windows': 'Anlık görüntüleri Windows\'ta "Önceki Sürümler" olarak göster', 'Advanced': 'Gelişmiş',
  'Visible when browsing the network': 'Ağa göz atarken görünsün', 'Require encryption (SMB3)': 'Şifreleme zorunlu olsun (SMB3)', 'Hide files a user cannot read': 'Kullanıcının okuyamadığı dosyaları gizle',
  'More smb.conf options, one per line': 'Ek smb.conf seçenekleri, satır başına bir tane', 'name = value': 'ad = değer',
  'Linux and Unix (NFS)': 'Linux ve Unix (NFS)', 'Share over NFS': 'NFS ile paylaş', 'NFS trusts the client computer: allow only addresses you trust.': 'NFS istemci bilgisayara güvenir: yalnızca güvendiğiniz adreslere izin verin.',
  'Computers': 'Bilgisayarlar', 'Root on the client': 'İstemcideki root', 'is treated as nobody (safe)': 'nobody sayılır (güvenli)', 'everyone is mapped to one user': 'herkes tek bir kullanıcıya eşlenir',
  'stays root (trusted hosts only)': 'root kalır (yalnızca güvenilen makineler)', 'Map to user': 'Eşlenecek kullanıcı', 'Security': 'Güvenlik',
  'Write data to disk before answering (sync, recommended)': 'Yanıt vermeden önce veriyi diske yaz (sync, önerilen)', 'More export options': 'Ek export seçenekleri',
  'Add computers': 'Bilgisayar ekle', 'Create share': 'Paylaşım oluştur', 'Save': 'Kaydet',

  // users
  'The two passwords are different.': 'İki parola birbirinden farklı.', 'Use at least 8 characters.': 'En az 8 karakter kullanın.', 'New user': 'Yeni kullanıcı',
  'Change password of {name}': '{name} parolasını değiştir', 'Groups of {name}': '{name} grupları', 'Delete user {name}': '{name} kullanıcısını sil', 'New group': 'Yeni grup',
  'Members of {name}': '{name} üyeleri', 'Delete group {name}': '{name} grubunu sil', 'Show system accounts': 'Sistem hesaplarını göster',
  'These are the accounts of this server. People use them to sign in to shares; they cannot log in to the server itself.':
    'Bunlar bu sunucunun hesaplarıdır. Kişiler paylaşımlara bunlarla giriş yapar; sunucunun kendisine oturum açamazlar.',
  'People': 'Kişiler', 'Groups': 'Gruplar', 'SMB': 'SMB', 'system': 'sistem', 'existing account': 'mevcut hesap', 'ready': 'hazır', 'no password': 'parola yok',
  'Set password': 'Parola belirle', 'No users yet.': 'Henüz kullanıcı yok.', 'Members': 'Üyeler', 'No groups yet. Groups make it easy to give many people the same access.':
    'Henüz grup yok. Gruplar birçok kişiye aynı erişimi vermeyi kolaylaştırır.', 'lower-case letters and digits': 'küçük harf ve rakamlar', 'Full name': 'Tam ad',
  'Password again': 'Parola (tekrar)', 'No groups yet.': 'Henüz grup yok.', 'The account is deleted. Files it owns stay where they are.': 'Hesap silinir. Sahip olduğu dosyalar yerinde kalır.',
  'The group is deleted; its members keep their accounts.': 'Grup silinir; üyeleri hesaplarını korur.',

  // activity
  'Refresh': 'Yenile', 'What was done': 'Yapılanlar', 'Changes to the system': 'Sistemdeki değişiklikler', 'Commands': 'Komutlar', 'When': 'Zaman', 'What': 'Ne', 'By': 'Kim',
  'Result': 'Sonuç', 'Nothing yet.': 'Henüz bir şey yok.',
  'Every change Haznedar has made to this server, grouped by what it belongs to. Uninstalling undoes all of them except your data.':
    'Haznedar\'ın bu sunucuda yaptığı her değişiklik, ait olduğu şeye göre gruplanmış. Kaldırma işlemi verileriniz dışında hepsini geri alır.',
  'kept on uninstall': 'kaldırmada korunur', 'unfinished': 'tamamlanmamış', 'Haznedar has not changed anything on this server yet.': 'Haznedar bu sunucuda henüz hiçbir şeyi değiştirmedi.',
  'The latest commands Haznedar ran, newest last. Passwords are never shown.': 'Haznedar\'ın çalıştırdığı son komutlar, en yenisi en altta. Parolalar asla gösterilmez.',

  // settings
  'Two-step sign-in is on.': 'İki adımlı oturum açma açık.', 'Two-step sign-in is off.': 'İki adımlı oturum açma kapalı.', 'Saved.': 'Kaydedildi.',
  'ZFS pools': 'ZFS havuzları', 'Btrfs pools': 'Btrfs havuzları', 'Linux RAID pools': 'Linux RAID havuzları', 'LVM volumes': 'LVM birimleri', 'Disk encryption': 'Disk şifreleme',
  'SMB shares': 'SMB paylaşımları', 'NFS shares': 'NFS paylaşımları', 'FTP': 'FTP', 'Backup (restic)': 'Yedekleme (restic)', 'Cloud sync (rclone)': 'Bulut eşitleme (rclone)', 'UPS': 'UPS',
  'Active Directory / LDAP': 'Active Directory / LDAP', 'Windows network discovery': 'Windows ağ keşfi', 'macOS/Linux discovery (mDNS)': 'macOS/Linux keşfi (mDNS)',
  'Media server (DLNA)': 'Medya sunucusu (DLNA)', 'Disk health (SMART)': 'Disk sağlığı (SMART)',
  'Two-step sign-in': 'İki adımlı oturum açma', 'Ask for a code from an authenticator app (Aegis, Google Authenticator, 1Password …) after the password.':
    'Paroladan sonra bir doğrulama uygulamasından (Aegis, Google Authenticator, 1Password …) kod iste.', 'On': 'Açık', 'Turn off': 'Kapat', 'Turn on': 'Aç',
  'Who can manage this server': 'Bu sunucuyu kimler yönetebilir', 'Members of these system groups can sign in here. root can always sign in.': 'Bu sistem gruplarının üyeleri burada oturum açabilir. root her zaman açabilir.',
  'Administrator groups': 'Yönetici grupları', 'This build has no PAM support: password sign-in is not available.': 'Bu derlemede PAM desteği yok: parolayla oturum açılamaz.',
  'API tokens': 'API anahtarları',
  'Scripts and other programs use a token instead of a password: send it as "Authorization: Bearer <token>". A token can do everything you can.':
    'Betikler ve diğer programlar parola yerine anahtar kullanır: "Authorization: Bearer <anahtar>" olarak gönderin. Bir anahtar sizin yapabildiğiniz her şeyi yapabilir.',
  'created {when}': '{when} oluşturuldu', 'last used {when}': 'son kullanım {when}', 'never used': 'hiç kullanılmadı', 'Revoke': 'İptal et', 'No tokens.': 'Anahtar yok.',
  'What will use it? e.g. backup script': 'Neyin kullanacağı? örn. yedekleme betiği', 'Create token': 'Anahtar oluştur', 'What this server can do': 'Bu sunucunun yapabildikleri',
  'Available': 'Kullanılabilir', 'Not available': 'Kullanılamaz', 'Operating system': 'İşletim sistemi', 'Package manager': 'Paket yöneticisi', 'Service manager': 'Servis yöneticisi',
  'Firewall': 'Güvenlik duvarı', 'none': 'yok', 'Security modules': 'Güvenlik modülleri', 'Removing Haznedar': 'Haznedar\'ı kaldırmak',
  'Run this on the server. It undoes every change Haznedar made and leaves your pools, files and accounts\' data in place:':
    'Bunu sunucuda çalıştırın. Haznedar\'ın yaptığı her değişikliği geri alır; havuzlarınız, dosyalarınız ve hesap verileriniz yerinde kalır:',
  'Turn on two-step sign-in': 'İki adımlı oturum açmayı etkinleştir',
  'Add this account to your authenticator app with the key below (or open the link on your phone), then type the code it shows.':
    'Bu hesabı aşağıdaki anahtarla doğrulama uygulamanıza ekleyin (veya bağlantıyı telefonunuzda açın), sonra gösterdiği kodu yazın.',
  'Open in authenticator app': 'Doğrulama uygulamasında aç', 'Code': 'Kod', 'Your new token': 'Yeni anahtarınız', 'Copy it now: it is shown only once.': 'Şimdi kopyalayın: yalnızca bir kez gösterilir.',
  'Copy': 'Kopyala',

  // titles of server plans and steps
  'Create pool {name}': '{name} havuzunu oluştur', 'Forget pool {name}': '{name} havuzunu unut', 'Destroy pool {name}': '{name} havuzunu yok et',
  'Create share {name}': '{name} paylaşımını oluştur', 'Change share {name}': '{name} paylaşımını değiştir',
  'Create user {name}': '{name} kullanıcısını oluştur', 'Change groups of {name}': '{name} gruplarını değiştir',
  'Create group {name}': '{name} grubunu oluştur', 'Change members of {name}': '{name} üyelerini değiştir',
  'Install the storage tools': 'Depolama araçlarını kur', 'add the OpenZFS repository': 'OpenZFS deposunu ekle', 'Check that the kernel supports it': 'Çekirdeğin desteklediğini denetle',
  'Check the disks once more': 'Diskleri bir kez daha denetle', 'Erase old signatures on the chosen disks': 'Seçilen disklerdeki eski imzaları sil', 'Encrypt the disks': 'Diskleri şifrele',
  'Encrypt the volume': 'Birimi şifrele', 'Partition the disk': 'Diski bölümle', 'Create the ZFS pool': 'ZFS havuzunu oluştur', 'Create the RAID array': 'RAID dizisini oluştur',
  'Create the Btrfs file system': 'Btrfs dosya sistemini oluştur', 'Create the volume group and thin pool': 'Birim grubunu ve ince havuzu oluştur',
  'Create the {name} file system': '{name} dosya sistemini oluştur', 'Mount it at {path}': '{path} konumuna bağla', 'Start the ZFS services': 'ZFS servislerini başlat',
  'Label the pool for SELinux': 'Havuzu SELinux için etiketle', 'Check the pool': 'Havuzu denetle', 'Arrange a clean hand-over': 'Temiz bir devir için hazırla',
  'Install what the share needs': 'Paylaşımın ihtiyaç duyduklarını kur', 'Create the folder': 'Klasörü oluştur', 'Set who may read and write': 'Kimlerin okuyup yazabileceğini ayarla',
  'Set the size limit': 'Boyut sınırını ayarla', 'Label the folder for Samba (SELinux)': 'Klasörü Samba için etiketle (SELinux)', 'Share it over SMB': 'SMB ile paylaş',
  'Share it over NFS': 'NFS ile paylaş', 'Stop sharing it over SMB': 'SMB paylaşımını durdur', 'Stop sharing it over NFS': 'NFS paylaşımını durdur', 'Check that it is served': 'Sunulduğunu denetle',
  'Stop sharing it': 'Paylaşmayı durdur', 'Delete the folder and every file in it': 'Klasörü ve içindeki tüm dosyaları sil', 'Keep the folder and its files': 'Klasörü ve dosyalarını koru',
  'Install Samba (for the password database)': 'Samba\'yı kur (parola veritabanı için)', 'Create the account': 'Hesabı oluştur', 'Set the password': 'Parolayı ayarla',
  'Set the new password': 'Yeni parolayı ayarla', 'Set group membership': 'Grup üyeliğini ayarla', 'Create the group': 'Grubu oluştur', 'Set the members': 'Üyeleri ayarla',
  'Stop using the pool': 'Havuzu kullanmayı bırak', 'Destroy the pool and its data': 'Havuzu ve verilerini yok et',

  // snapshots
  "Snapshots": "Anlık görüntüler",
  "Snapshots of {name}": "{name} anlık görüntüleri",
  "A snapshot keeps the share's files exactly as they were at that moment, and takes almost no space until files change. Snapshots are on the same disks: they protect against mistakes and ransomware, not against losing the pool. Keep backups too.": "Anlık görüntü, paylaşımdaki dosyaları o anki halleriyle saklar ve dosyalar değişene kadar neredeyse hiç yer kaplamaz. Anlık görüntüler aynı disklerdedir: hatalara ve fidye yazılımlarına karşı korur, havuzun kaybına karşı korumaz. Ayrıca yedek de alın.",
  "Automatic snapshots": "Otomatik anlık görüntüler",
  "Hourly": "Saatlik",
  "Daily": "Günlük",
  "Weekly": "Haftalık",
  "Monthly": "Aylık",
  "how many to keep": "kaç tane saklansın",
  "Use the recommended schedule": "Önerilen zamanlamayı kullan",
  "Save schedule": "Zamanlamayı kaydet",
  "Older snapshots are deleted automatically once more than the number to keep exist. Snapshots you take yourself are never deleted automatically.": "Saklanacak sayıdan fazlası olunca eski anlık görüntüler otomatik silinir. Kendi aldığınız anlık görüntüler hiçbir zaman otomatik silinmez.",
  "Automatic snapshots are off. Turning a schedule off keeps the snapshots it already took.": "Otomatik anlık görüntüler kapalı. Bir zamanlamayı kapatmak, daha önce aldığı anlık görüntüleri silmez.",
  "Take a snapshot now": "Şimdi anlık görüntü al",
  "Note (optional), e.g. before the big reorganisation": "Not (isteğe bağlı), örn. büyük düzenlemeden önce",
  "Take snapshot": "Anlık görüntü al",
  "Snapshot taken.": "Anlık görüntü alındı.",
  "Schedule saved. The first snapshots are taken within a minute.": "Zamanlama kaydedildi. İlk anlık görüntüler bir dakika içinde alınır.",
  "Snapshots ({n})": "Anlık görüntüler ({n})",
  "Windows users see these in a folder's Properties → Previous Versions.": "Windows kullanıcıları bunları bir klasörün Özellikler → Önceki Sürümler sekmesinde görür.",
  "Taken": "Alınma zamanı",
  "Kind": "Tür",
  "Holds": "Kapladığı",
  "taken by hand": "elle alındı",
  "not made by Haznedar": "Haznedar dışında alınmış",
  "Restore…": "Geri yükle…",
  "No snapshots yet.": "Henüz anlık görüntü yok.",
  "Where to find the files of a snapshot": "Bir anlık görüntünün dosyaları nerede",
  "On the server every snapshot is a read-only folder:": "Sunucuda her anlık görüntü salt okunur bir klasördür:",
  "Restore the share to {when}?": "Paylaşım {when} haline geri yüklensin mi?",
  "Every file in the share becomes as it was in this snapshot: changed files come back, deleted files return and files made since are removed.": "Paylaşımdaki her dosya bu anlık görüntüdeki haline döner: değişen dosyalar eski haline gelir, silinenler geri gelir, sonradan oluşturulanlar kaldırılır.",
  "A snapshot of the files as they are now is taken first, so you can go back.": "Önce dosyaların şimdiki halinin anlık görüntüsü alınır; böylece geri dönebilirsiniz.",
  "Restore": "Geri yükle",
  "Delete snapshot?": "Anlık görüntü silinsin mi?",
  "The snapshot from {when} is deleted for good. The share's current files are not affected.": "{when} tarihli anlık görüntü kalıcı olarak silinir. Paylaşımın şu anki dosyaları etkilenmez.",
  "snapshots need a share on a ZFS or Btrfs pool; this share is a plain folder": "anlık görüntüler için paylaşımın ZFS veya Btrfs havuzunda olması gerekir; bu paylaşım düz bir klasör",
  "Restore share {name} to {when}": "{name} paylaşımını {when} haline geri yükle",
  "Install the copying tool": "Kopyalama aracını kur",
  "Take a snapshot of the files as they are now": "Dosyaların şimdiki halinin anlık görüntüsünü al",
  "Copy the files of the snapshot back": "Anlık görüntüdeki dosyaları geri kopyala",
  // sign-in screen
  "Storage for the Linux you already run.": "Zaten kullandığınız Linux için depolama yönetimi.",
  "Disks, pools and shares in one place": "Diskler, havuzlar ve paylaşımlar tek yerde",
  "Every change recorded, every change undoable": "Her değişiklik kayıtlı, her değişiklik geri alınabilir",
  "Your data is never touched by an uninstall": "Kaldırma işlemi verilerinize asla dokunmaz",
  // overview tiles
  "Capacity": "Kapasite",
  "{used} used": "{used} kullanılıyor",
  "healthy": "sağlıklı",
  "{n} free": "{n} boş",
  "{n} users": "{n} kullanıcı",
  "Pools, disks and capacity are checked on every visit.": "Havuzlar, diskler ve kapasite her ziyarette denetlenir.",
  "Two copies of everything, on different disks: any one disk can fail.": "Her şeyin farklı disklerde iki kopyası: herhangi bir disk arızalanabilir.",
  "Two copies, striped over the disks: any one disk can fail.": "Disklere şeritlenmiş iki kopya: herhangi bir disk arızalanabilir.",
  "Parity RAID on Btrfs has a known write hole and is not recommended by its developers; use raid1 or raid1c3.": "Btrfs üzerinde eşlikli RAID'in bilinen bir yazma açığı (write hole) vardır ve geliştiricileri önermez; raid1 veya raid1c3 kullanın.",
  // disk kinds
  "virtual": "sanal",
  "hdd": "HDD",
  "ssd": "SSD",
  "nvme": "NVMe",
  "usb": "USB",
}
