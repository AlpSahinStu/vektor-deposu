# Dağıtık Vektör Deposu — Şablon

Sistem Programlama 2026–2027 dönem ödevinin şablon reposudur. Ödevin bütün
ayrıntıları (mimari, görevler, testler, puanlama, takvim) ödev metninde
anlatılmaktadır. Bu dosyada yalnızca şablonun nasıl çalıştırıldığı yer almaktadır.

### 📄 [Ödev metni için tıklayınız](odev/ODEV-METNI.md)

- [Ödevin akışı: bir cümle sisteme nasıl girer, bir soru nasıl cevaplanır?](odev/ODEV-AKISI.md)
- [Uygulama: ödevdeki sistem çağrılarının C ve Go örnekleri](uygulama/README.md)

Şablon ilk günden uçtan uca çalışmaktadır: küme kurulmakta, masallar yüklenmekte,
sorular anlamca aranmakta ve dil modeli cevap üretmektedir. Ancak kayıtlar yalnızca
bellekte ve tek kopya tutulmaktadır; bir düğüm `kill -9` ile öldürüldüğünde kayıtlar
kaybolmaktadır. Bu eksikleri gidermek sizin görevinizdir.

## Repo nasıl kullanılmalıdır?

- Bu repo, grubun **yalnızca bir üyesi** tarafından fork'lanmalıdır (sağ üstteki
  **Fork** düğmesi). Diğer üyeler bu fork'a collaborator olarak eklenmeli
  (Settings → Collaborators) ve bütün grup aynı fork üzerinde çalışmalıdır.
- Biten ödev, fork'un `main` dalına **push** edilmeli ya da dallardan pull request
  açılarak fork'un içinde **merge** edilmelidir. Şablon repoya
  (`Omu-Ceng-Research/vektor-deposu`) pull request açılmamalıdır.
- Teslim, fork'un `main` dalına konan `v1.0` etiketiyle, en geç **3 Ocak 2027 Pazar 23.59**
  yapılmaktadır (ayrıntılar: [ödev metni, 11.1](odev/ODEV-METNI.md#111-teslim)).
- 3 ve 4 kişilik gruplar için önerilen iş bölümü ve haftalık plan
  [ödev metninin 10. bölümünde](odev/ODEV-METNI.md#10-çalışma-takvimi-ve-iş-bölümü) verilmektedir.

```bash
git clone https://github.com/<fork-sahibi>/vektor-deposu
cd vektor-deposu
# ... çalışma ...
git push origin main
git tag v1.0 && git push origin v1.0      # teslim
```

## İçindekiler

| Bileşen | Dosya | Durum |
|---|---|---|
| Küme üyeliği: katılım, kalp atışı, CANLI/OLU | `koordinator/kume.go`, `dugum/uyelik.go` | hazır |
| gRPC arayüzü ve üretilmiş kodu | `proto/kume.proto`, `kumepb/` | hazır |
| Düğümler arası mesaj (Selam) | `dugum/sunucu.go`, `dugum/uyelik.go` | hazır |
| İstemci protokolü (ADD, GET, ASK, ANSWER, STATS, QUIT) | `koordinator/protokol.go`, `koordinator/sunucu.go` | hazır |
| Embedding modeli (çocuk process, pipe) | `koordinator/embedder.go`, `cmd/sahte-embedder` | hazır |
| Dil modeli ile cevap üretme | `koordinator/uretici.go` | hazır |
| Tek komutla çalıştırma | `docker-compose.yml`, `Dockerfile`, `.env` | hazır |
| Ölçüm ve test araçları (`yuk`, `onbellek`, `strace-dugum.sh`) | `cmd/yuk`, `cmd/onbellek`, `scripts/strace-dugum.sh` | hazır |
| **Görev A:** sistem çağrılarıyla diske yazma | `dugum/disk.go` | **★ sizin** |
| **Görev B:** shard koordinasyonu, katalog | `koordinator/yerlesim.go` | **★ sizin** |
| Çökme testi scripti | `scripts/cokme-testi.sh` | **★ sizin** |
| Geçici yerine-koyucular | `dugum/bellek.go`, `koordinator/basit_yerlesim.go` | hazır, sonra kullanılmayacak |

## 1. Gereksinimler

- Docker Desktop (Windows, macOS) ya da Docker Engine (Linux)
- `go-baslangic` reposundaki ortam. İmajlar ilk çalıştırmada kendiliğinden
  indirilmektedir (toplam ~2,5 GB, bir kez).
- Docker Desktop'ta en az 4 GB bellek ayrılmış olmalıdır (Settings → Resources).

## 2. Tek komutla çalıştırma

Repo klasöründe:

```bash
docker compose up --build
```

1 koordinatör (gerçek embedding modeliyle), 5 depolama düğümü ve dil modeli
başlamaktadır. Düğümler kendiliğinden kümeye katılmakta ve birbirlerine selam
göndermektedir. Durdurmak için Ctrl+C'ye basınız.

Arka planda çalıştırmak ve günlükleri izlemek için:

```bash
docker compose up --build -d
docker compose logs -f koordinator
docker compose logs -f dugum
```

## 3. Masalınızı yükleme ve soru sorma

Grubunuza verilen `grup-NN.txt` dosyasını `veri/` klasörüne kopyalayınız. Sonra:

```bash
docker compose exec koordinator bash /kod/scripts/yukle.sh /kod/veri/grup-NN.txt
docker compose exec koordinator bash /kod/scripts/sor.sh "ASK 3 Kahramanın atının adı neydi?"
docker compose exec koordinator bash /kod/scripts/sor.sh "ANSWER 5 Kahramanın atının adı neydi?"
docker compose exec koordinator bash /kod/scripts/sor.sh STATS
```

Masalınız gelene kadar `veri/ornek-masal.txt` dosyası kullanılabilir; örnek
sorular ve beklenen cevaplar `veri/ornek-sorular.txt` dosyasındadır.
Bütün soruları tek seferde sormak ve beklenen cevabın bulunup bulunmadığını görmek için:

```bash
docker compose exec koordinator yuk soru-testi /kod/veri/ornek-sorular.txt          # yalnızca ASK
docker compose exec koordinator yuk soru-testi -answer /kod/veri/ornek-sorular.txt  # ANSWER da (yavaş)
```

Hazır `BellekDepo` ile 25 sorunun 21'inde doğru cümle ilk 5 sonuç içinde gelmektedir. Kendi
kodunuzla da aynı sonuç alınmalıdır. Kendi masalınız için aynı biçimde (`soru<TAB>beklenen`)
bir soru dosyası yazabilirsiniz.

Komutları elle yazmak için koordinatöre bağlanınız:

```bash
docker compose exec koordinator nc localhost 7000
```

Embedding modelinin metinleri nasıl sayılara çevirdiğini kümeden bağımsız görmek için:

```bash
docker compose exec koordinator vektorle /kod/veri/ornek-masal.txt
docker compose exec koordinator vektorle -sor "Değerli eşyayı kim çaldı?" /kod/veri/ornek-masal.txt
```

## 4. Kümeyle oynama

| Amaç | Komut |
|---|---|
| Düğüm sayısını 8 yapmak | `docker compose up -d --scale dugum=8` |
| 3. düğümü `kill -9` ile öldürmek | `docker kill -s KILL vektor-deposu-dugum-3` |
| 3. düğümü yeniden başlatmak | `docker start vektor-deposu-dugum-3` |
| Koordinatörü öldürmek | `docker kill -s KILL vektor-deposu-koordinator-1` |
| Embedder'ı öldürmek | `docker compose exec koordinator pkill -9 -f model-embedder` |
| 3. düğümün sistem çağrılarını izlemek | `docker compose exec --index 3 dugum sh -c 'strace -f -p $(pidof dugum)'` |
| 3. düğümün veri klasörüne bakmak | `docker compose exec --index 3 dugum ls -l /veri/dugum-3` |
| Kümeyi durdurmak (veriler kalır) | `docker compose down` |
| Kümeyi verileriyle birlikte silmek | `docker compose down -v` |

### 4.1 Ölçüm araçları

Ölçümler (ödev metni, bölüm 8) için şu araçlar hazır verilmektedir. Yük ölçümlerinde
`.env` dosyasında `EMBEDDER=sahte-embedder` kullanınız; gerçek model cümle başına 30–100 ms
harcadığı için sizin kodunuzun süresini gölgelemektedir.

| Amaç | Komut | Ölçüm |
|---|---|---|
| 10.000 ADD gönderip saniyedeki ADD sayısını ve gecikmeyi ölçmek | `docker compose exec koordinator yuk ekle -n 10000 -es 8` | M2 |
| 100 ASK gönderip gecikme dağılımını ölçmek | `docker compose exec koordinator yuk sor -n 100 -k 10` | M1, M4 |
| Bir düğümün sistem çağrılarını bir komut süresince saymak | `bash scripts/strace-dugum.sh 1 yuk ekle -n 1000 -es 1` | M3 |
| Bir dosyanın yüzde kaçının sayfa önbelleğinde olduğunu görmek | `docker compose exec --index 1 dugum onbellek durum /veri/dugum-1/vektor.dat` | M1, M5 |
| Bir dosyayı önbellekten atmak (soğuk önbellek; root gerekmez) | `docker compose exec --index 1 dugum onbellek bosalt /veri/dugum-1/vektor.dat` | M1, M5 |
| Bir komutun süresini, CPU zamanını ve page fault sayılarını görmek | `/usr/bin/time -v <komut>` | M1, M5 |

- `yuk ekle` her seferinde aynı cümleleri üretmektedir (`-tohum`); id'ler `-ilk` ile verilmektedir. Aynı id ikinci kez gönderilirse `ERROR VAR` alınmaktadır.
- `yuk` bilgisayarınızdan da çalıştırılabilmektedir: `go run ./cmd/yuk -adres 127.0.0.1:7000 sor -n 100`.
- `onbellek bosalt`, `posix_fadvise(POSIX_FADV_DONTNEED)` ile yalnızca verilen dosyanın sayfalarını atmaktadır; `echo 3 > /proc/sys/vm/drop_caches` gibi bütün sistemi etkilememekte ve Docker Desktop'ta da çalışmaktadır. Ardından `onbellek durum` ile %0'a indiği doğrulanmalıdır.
- `strace-dugum.sh` çıktısı `strace-dugum-<no>.txt` dosyasına da yazılmaktadır. R=2 ve 5 düğümde her kayıt yalnızca 2 düğüme gittiği için seçilen düğüm isteklerin bir kısmını görmektedir.

## 5. Ayarlar

`.env` (docker compose kendiliğinden okumaktadır):

| Değişken | Değerler |
|---|---|
| `DUGUM_SAYISI` | düğüm sayısı (varsayılan 5) |
| `DEPO` | `bellek` (hazır) · `disk` (Görev A) |
| `EMBEDDER` | `model-embedder` (gerçek model) · `sahte-embedder` (testler, hızlı ve deterministik) |

`kume.conf` (koordinatör):

| Değişken | Değerler |
|---|---|
| `KOPYA` | her kaydın kaç düğümde saklanacağı, R (varsayılan 2) |
| `YERLESIM` | `basit` (hazır) · `shard` (Görev B) |

Ayar değiştirildikten sonra `docker compose up --build -d` komutunu tekrar çalıştırınız.

## 6. Geliştirme döngüsü

Kodu değiştirdikten sonra yalnızca şu komut yeterlidir; değişen imajlar yeniden
derlenmekte ve değişen konteynerler yeniden başlatılmaktadır:

```bash
docker compose up --build -d
```

Docker Compose olmadan, process'ler hâlinde (strace ve `kill -9` denemeleri için
en kolay yol) `go-baslangic` ortamının içinde:

```bash
bash scripts/yerel-kume.sh 3 disk        # 1 koordinatör + 3 düğüm, sahte-embedder ile
kill -9 $(cat veri/log/dugum-2.pid)
strace -f -e trace=write,fsync -p $(cat veri/log/dugum-1.pid)
bash scripts/yerel-kume.sh durdur
```

## 7. Grupta çok makineli çalıştırma

Gruplar 3–4 kişiden oluşmaktadır; sistem en az iki makinede çalıştırılmaktadır.
Makineler iki türe ayrılmaktadır:

| Makine | Sayı | Çalışan | Script |
|---|---|---|---|
| Dil modeli makinesi | 1 | llama.cpp sunucusu (port 8081) | `scripts/dil-modeli.sh` |
| Küme makineleri | en az 1 | koordinatör (yalnızca birinde, port 7000/7001) ve düğümler (port 7101–7109) | `scripts/kume-makinesi.sh` |

**Her grup dil modelini kendi bilgisayarlarından birinde çalıştırmaktadır;** bölüm
tarafından ortak bir dil modeli sunucusu verilmemektedir. Ekran kartı
gerekmemektedir: Qwen3.5-4B (`orta`) yalnızca işlemciyle de çalışmaktadır (dizüstü
bir işlemcide bir cevap yaklaşık 10–30 saniye). **Dil modeli makinesi olarak belleği
en fazla olan (en az 8 GB) bilgisayarı seçiniz.** Grupta NVIDIA ekran kartlı bir
bilgisayar varsa o seçilip 9B modeli (`buyuk --gpu`) kullanılabilmektedir. Grup
sayısına göre dağılım şöyledir:

| Grup | Dil modeli makinesi | Küme makineleri |
|---|---|---|
| 3 kişi | A | B: koordinatör ve düğümler; C: düğümler |
| 4 kişi | A | B: koordinatör ve düğümler; C ve D: düğümler |

Dil modeli makinesi de isterse düğüm çalıştırabilmektedir (düğümler az bellek
kullanmaktadır). Bütün makineler aynı ağda olmalı ve güvenlik duvarı ilgili
portlara izin vermelidir.

### 7.1 Dil modeli makinesi

```bash
bash scripts/dil-modeli.sh kucuk         # Qwen3.5-0.8B, indirme yok, ~1,5 GB RAM
bash scripts/dil-modeli.sh orta          # Qwen3.5-4B, ~3 GB bir kez indirilir, ~4 GB RAM (önerilen)
bash scripts/dil-modeli.sh buyuk --gpu   # Qwen3.5-9B, ~5,7 GB, NVIDIA ekran kartıyla
```

Script modeli indirmekte (SHA-256 ile doğrulamaktadır), sunucuyu başlatmakta,
bir deneme sorusu göndermekte ve koordinatör makinesinde çalıştırılacak komutu
basmaktadır. Sunucu arka planda çalışmaya devam etmektedir:

```bash
bash scripts/dil-modeli.sh dene          # bir soru gönderip süresini ölçer
docker logs -f vektor-dil-modeli         # günlükler
bash scripts/dil-modeli.sh durdur
```

### 7.2 Küme makineleri

Koordinatör makinesinde (dil modeli 10.0.0.7'de çalışıyorsa):

```bash
bash scripts/kume-makinesi.sh koordinator 10.0.0.7
```

Her düğüm **ayrı bir terminalde** başlatılmaktadır; koordinatör makinesi de
düğüm çalıştırabilmektedir. Koordinatörün IP'si 10.0.0.5 ise:

```bash
bash scripts/kume-makinesi.sh dugum 10.0.0.5 1     # 1. terminal
bash scripts/kume-makinesi.sh dugum 10.0.0.5 2     # 2. terminal
```

Düğümün adı makinenin IP'sinin son sayısından ve düğüm numarasından
oluşmaktadır: 10.0.0.12 makinesindeki 2. düğüm `dugum-122` adını almakta ve
7102 portunu dinlemektedir. Aynı komut tekrar çalıştırıldığında düğüm aynı
kimlikle ve aynı veri klasörüyle kümeye geri dönmektedir.

| Amaç | Komut |
|---|---|
| Düğümü `kill -9` ile öldürmek | `docker kill -s KILL dugum-122` |
| Düğümü düzgünce durdurmak | düğümün terminalinde Ctrl+C |
| Düğümün sistem çağrılarını izlemek | `docker exec dugum-122 sh -c 'strace -f -p $(pidof dugum)'` |
| Bu makinedeki kümeyi durdurmak | `bash scripts/kume-makinesi.sh durdur` |

Depo türü `.env` dosyasındaki `DEPO` değişkeninden alınmaktadır. IP
kendiliğinden bulunamazsa (Windows/WSL'de) `ipconfig` ile bakılan adres
verilmelidir:

```bash
IP=10.0.0.12 bash scripts/kume-makinesi.sh dugum 10.0.0.5 1
```

Tek başına geliştirme yaparken (dil modeli makinesine erişim yokken) koordinatör
`yok` ile başlatılabilmektedir; o durumda ANSWER dışındaki bütün komutlar
çalışmaktadır:

```bash
bash scripts/kume-makinesi.sh koordinator yok
```

## 8. gRPC kodunun yeniden üretilmesi

`proto/kume.proto` değiştirilirse `kumepb/` yeniden üretilmelidir. `protoc`,
`protoc-gen-go` ve `protoc-gen-go-grpc` kurulu bir ortamda:

```bash
protoc --go_out=. --go_opt=module=vektordeposu --go-grpc_out=. --go-grpc_opt=module=vektordeposu proto/kume.proto
```

Değişikliğin gerekçesi README'nize yazılmalıdır.

## Üye 4 (Muzaffer Faruk Özdemir) — T5 Yükleyici, M1 (`read` vs `mmap`) Ölçümü ve Çok Makineli Kurulumve Çok Makineli Kurulum

### 1.000.000 Kayıt Üretici (`cmd/yukleyici`)
Düğümün `dugum/disk.go` biçimine (`metin.dat` ve 1544 baytlık `vektor.dat`) birebir uygun 1.000.000 kayıt (~1,54 GB) üreten araçtır. Her kayıtta `fsync` yapmak yerine 4 MB `bufio` tamponuyla ardışık yazar ve en sonda `Sync()` çağırır:

~~~bash
go run ./cmd/yukleyici -klasor "$HOME/t5-veri" -n 1000000
~~~

### M1: `read` vs `mmap` Karşılaştırması ve T5 (< 2 sn) (`cmd/m1`)
Üretilen 1.000.000 kayıtlık `vektor.dat` üzerinde aynı sorgu vektörüyle paralel brute-force iç çarpım araması yapılmıştır. Soğuk testlerde `posix_fadvise(POSIX_FADV_DONTNEED)` ile sayfa önbelleği boşaltılmış, page fault sayıları `getrusage` ile ölçülmüştür:

~~~bash
go run ./cmd/m1 -dosya "$HOME/t5-veri/vektor.dat"
~~~

| Yöntem | Önbellek | Süre (sn) | T5 (<2 sn) | Minor Fault | Major Fault | En İyi ID | Skor |
|---|---|---:|---|---:|---:|---:|---:|
| `read` | soğuk | 1.496 | GECTI | 377718 | 0 | 12346 | 1.0007 |
| `read` | sıcak | 0.727 | GECTI | 126 | 0 | 12346 | 1.0007 |
| `mmap` | soğuk | 0.586 | GECTI | 22824 | 11594 | 12346 | 1.0007 |
| `mmap` | sıcak | 0.153 | GECTI | 23562 | 0 | 12346 | 1.0007 |
| `mmap+seq` | soğuk | 0.696 | GECTI | 22940 | 11480 | 12346 | 1.0007 |
| `mmap+seq` | sıcak | 0.139 | GECTI | 23575 | 0 | 12346 | 1.0007 |

**Yorum:** `read` yönteminde 1,54 GB veri önce kullanıcı alanına kopyalandığı için ek bellek ayrımı (soğukta 377.718 minor fault) ve kopyalama maliyeti oluşmaktadır. `mmap` ile dosya doğrudan çekirdek sayfa önbelleğinden okunduğundan soğuk önbellekte ~2,5x, sıcak önbellekte (`MADV_SEQUENTIAL` ile 0,139 sn) ~5,2x daha hızlı sonuç alınmıştır. Tüm senaryolar 2 saniye sınırının altında kalarak T5'i geçmiştir.

### Çok Makineli Kurulum (T6) Notları
- Tüm makineler aynı yerel ağda olmalı; `7000`, `7001`, `7101–7109` ve `8081` portları güvenlik duvarında açık olmalıdır.
- Windows/WSL ortamında otomatik IP algılanamazsa Windows tarafında `ipconfig` ile bulunan yerel ağ IP'si `IP=<adres>` ortam değişkeniyle verilmelidir:
  `IP=10.0.0.12 bash scripts/kume-makinesi.sh dugum <koordinator-ip> 1`

## Üye 2 (Emirhan Güler) — `Getir` ve `Sor` (`koordinator/okuma.go`)

### `Getir` (GET)
- Kaydın hangi düğümlerde olduğu katalogdan okunur. Id katalogda yoksa hiçbir düğüme sorulmadan `NOT_FOUND` dönülür.
- Önce `CANLI`, sonra `OLU` görünen kopyalar sırayla denenir; her biri en fazla 1 saniye beklenir. `OLU` görünen düğüm de denenir, çünkü yeniden başlamış ama kalp atışı henüz ulaşmamış olabilir.
- Hiçbir kopya cevap vermezse `ERROR ERISILEMEZ` dönülür.

### `Sor` (ASK)
- Soru vektörü bütün canlı düğümlere aynı anda gönderilir. 2 saniyelik süre hepsi için ortaktır; düğüm sayısı artınca toplam bekleme artmaz. Geç kalan düğüm sonucu durdurmaz, yalnızca `RESULTS n 4/5` satırındaki cevap sayısını düşürür.
- Her kayıt `R` düğümde olduğu için birden çok kez gelir; aynı id bir kez sayılır.
- Yarım kalmış bir ADD düğümde kayıt bırakmış olabilir. Bu yüzden katalogda olmayan ya da katalogda o düğümün kopyası olarak görünmeyen kayıtlar atılır. Atılanların yerine gerçek sonuç kalsın diye her düğümden `k` yerine `k + 10` sonuç istenir (en fazla 100).
- `R = 2` iken bir düğüm ölse de her kaydın diğer kopyası cevap verdiği için sonuç değişmez.

### Testler
`go test ./koordinator` komutu, gerçek gRPC düğümleriyle şunları denetler: bir düğüm ölünce 10.000 GET ve 20 ASK sonucunun aynı kalması, donmuş düğümde sürelerin aşılmaması, hata cevapları, tekrar eden ve yarım kalmış kayıtların ayıklanması.

### T2: bir düğüm `kill -9` ile ölünce
5 düğüm, `KOPYA=2`, `DEPO=disk` ve `sahte-embedder` ile (`bash scripts/yerel-kume.sh 5 disk`) 10.000 kayıt eklenmiş, ardından `kill -9 $(cat veri/log/dugum-3.pid)` ile bir düğüm öldürülmüştür. 10.000 GET ve 20 sabit `ASK 10` sorgusu üç ayrı anda tekrarlanmıştır:

| An | Doğru dönen GET | `ASK` ilk satırı | `ASK` sonuçları |
|---|---:|---|---|
| Çökmeden önce | 10.000 / 10.000 | `RESULTS 10 5/5` | — |
| Çökmeden hemen sonra (düğüm hâlâ `CANLI` görünüyor) | 10.000 / 10.000 | `RESULTS 10 4/5` | öncekiyle aynı |
| 8 sn sonra (düğüm `OLU`) | 10.000 / 10.000 | `RESULTS 10 4/4` | öncekiyle aynı |

### M4 (bonus): `ASK 10` süresi, 1, 3 ve 5 düğüm
Her düğümde yaklaşık 20.000 kayıt olacak şekilde üç küme kurulmuştur. Tek düğümde iki kopya tutulamadığı için o kümede `KOPYA=1` kullanılmıştır.

~~~bash
yuk ekle -n 20000 -es 16    # 3 düğümde -n 30000, 5 düğümde -n 50000
yuk sor -n 100 -k 10        # bir ısınma turundan sonra 3 tekrar
~~~

Makine: Intel Core i9-14900HX (24 çekirdek), 32 GB bellek, NVMe SSD, Windows 11, Docker Desktop (WSL2). Bütün düğümler aynı makinede ayrı process olarak çalışmıştır; `DEPO=disk`, `sahte-embedder`, sıcak önbellek.

| Düğüm | `KOPYA` | Toplam kayıt | Düğüm başına kayıt | 1. tekrar | 2. tekrar | 3. tekrar | Ortalama (ms) | p95 (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 1 | 20.000 | 20.000 | 8,12 | 7,99 | 8,09 | **8,07** | 8,70 |
| 3 | 2 | 30.000 | 19.917 – 20.042 | 8,70 | 8,76 | 8,81 | **8,76** | 9,30 |
| 5 | 2 | 50.000 | 19.922 – 20.118 | 9,39 | 9,53 | 9,52 | **9,48** | 10,46 |

**Yorum:** Düğüm sayısı 1'den 5'e çıkınca taranan vektör sayısı 5 katına çıkmış (20.000 → 100.000), süre ise yalnızca %17 artmıştır (8,07 → 9,48 ms). Düğümler sırayla sorulsaydı süre düğüm sayısıyla orantılı artardı. Sorgu bütün düğümlere aynı anda gönderildiği için süreyi düğüm sayısı değil en geç cevap veren düğüm belirlemektedir; scatter-gather beklentiyi karşılamaktadır. Kalan artışın nedenleri: koordinatör daha çok sonucu birleştirip katalogla karşılaştırmakta, en geç gelen cevap beklenmekte ve bütün düğümler aynı makinenin çekirdeklerini paylaşmaktadır.
