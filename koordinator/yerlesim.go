package koordinator

import (
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"slices"
	"sync"
	"time"

	"vektordeposu/kumepb"
	"vektordeposu/vektor"
)

// Yerlesim, kayıtların hangi düğümlerde saklanacağına karar veren ve kayıtları
// o düğümlerden geri toplayan katmandır. İstemci sunucusu (sunucu.go) yalnızca
// bu arayüzü kullanmaktadır; kume.conf'taki YERLESIM değeriyle seçilmektedir:
//
//	YERLESIM=basit   BasitYerlesim (basit_yerlesim.go): hazır, geçici
//	YERLESIM=shard   ShardYerlesim (aşağıda): ★ sizin yazacağınız
type Yerlesim interface {
	// Ekle, kaydı R düğüme yazmaktadır. nil döndüyse kayıt R düğümde fsync ile
	// yazılmış ve katalog da diske fsync ile yazılmıştır ("OK bir sözdür").
	// Hatalar: ErrVar, ErrYetersizKopya.
	Ekle(ctx context.Context, id uint64, metin string, v []byte) error

	// Getir, kaydın metnini kopyaların bulunduğu düğümlerden okumaktadır.
	// Hatalar: ErrBulunamadi (katalogda yok), ErrErisilemez (bütün kopyalar ölü).
	Getir(ctx context.Context, id uint64) (string, error)

	// Sor, soru vektörüne en yakın k kaydı bulmaktadır. cevapVeren/sorgulanan,
	// istemciye "RESULTS n 4/5" biçiminde bildirilmektedir.
	Sor(ctx context.Context, v []byte, k int) (sonuclar []vektor.Sonuc, cevapVeren, sorgulanan int, err error)

	// Toplam, katalogdaki kayıt sayısıdır (STATS çıktısının TOPLAM satırı).
	Toplam() int
}

var (
	ErrVar           = errors.New("VAR")
	ErrYetersizKopya = errors.New("YETERSIZ_KOPYA")
	ErrBulunamadi    = errors.New("NOT_FOUND")
	ErrErisilemez    = errors.New("ERISILEMEZ")
	ErrYapilmadi     = errors.New("henüz yazılmadı")
)

// ★★★ BURADAN SONRASI SİZİN YAZACAĞINIZ KISIMDIR (Görev B: shard koordinasyonu) ★★★
//
// ShardYerlesim, kayıtları shard'lara bölmekte ve her shard'ı R düğümde
// saklamaktadır. Ayrıntılar ödev dokümanının "Görev B" bölümündedir. Özet:
//
//   - Shard haritası: hangi shard hangi düğümlerde? Shard sayısını, id → shard
//     eşlemesini ve yeni katılan düğümlerin nasıl kullanılacağını kurgulayınız.
//     Yük dengesi ölçütü: 10.000 ADD sonrasında her düğümdeki kayıt sayısı
//     ortalamanın ±%20'si içinde olmalıdır.
//   - Ekle: id katalogda varsa ErrVar. Aynı id için eşzamanlı iki Ekle'den yalnızca
//     biri başarılı olmalıdır. R düğüme Kaydet isteklerini PARALEL gönderiniz
//     (zaman aşımı 3 sn); başarısız olanların yerine başka canlı düğüm deneyiniz.
//     R onay toplanamazsa ErrYetersizKopya. R onay geldiyse katalog.log'a ekleyiniz
//     → fsync → nil.
//   - Katalog: katalog.log yalnızca sona ekleme ile yazılmaktadır, biçimi sizin
//     tasarımınızdır. Koordinatör kill -9 ile öldürülüp yeniden başlatıldığında
//     katalog diskten yüklenmelidir. Katalogda olmayan bir id, bir düğümde bulunsa
//     bile hiçbir cevapta görünmemelidir.
//   - Getir: kopyaları sırayla deneyiniz (canlılar önce, her biri 1 sn zaman aşımı).
//     Hiçbiri cevap vermezse ErrErisilemez.
//   - Sor: bütün canlı düğümlere PARALEL sorunuz (zaman aşımı 2 sn), sonuçları
//     birleştiriniz, aynı id'yi bir kez sayınız, katalogda olmayanları atınız,
//     en iyi k taneyi döndürünüz (vektor.EnIyiK hazırdır).
//
// Düğümlerin listesi ve onlara gRPC istemcisi kume.go'dadır:
// kume.CanliUyeler(), kume.Uye(id), kume.Istemci(id).

const (
	toplamShard  = 256
	kaydetSuresi = 3 * time.Second
)

type ShardYerlesim struct {
	kume           *Kume
	kopya          int    // R
	veri           string // katalog.log'un klasörü
	mu             sync.RWMutex
	katalog        map[uint64][]uint32
	ekleniyor      map[uint64]bool
	shardSahipleri [toplamShard][]uint32
}

// YeniShardYerlesim, katalogu diskten yükleyip yerleşimi hazırlamaktadır.
func YeniShardYerlesim(kume *Kume, kopya int, veri string) (*ShardYerlesim, error) {
	y := &ShardYerlesim{
		kume:      kume,
		kopya:     kopya,
		veri:      veri,
		katalog:   map[uint64][]uint32{},
		ekleniyor: map[uint64]bool{},
	}
	return y, nil
}

func shardNo(id uint64) int {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, id)
	return int(crc32.ChecksumIEEE(b) % toplamShard)
}

func (y *ShardYerlesim) shardSayilari() map[uint32]int {
	dugumShardSayisi := map[uint32]int{}
	for _, sahipler := range y.shardSahipleri {
		for _, dugumID := range sahipler {
			dugumShardSayisi[dugumID]++
		}
	}
	return dugumShardSayisi
}

func (y *ShardYerlesim) shardAta(shard int, canlilar []Uye) {
	dugumShardSayisi := y.shardSayilari()
	azdanCoga := slices.Clone(canlilar)
	slices.SortStableFunc(azdanCoga, func(a, b Uye) int {
		return dugumShardSayisi[a.ID] - dugumShardSayisi[b.ID]
	})
	for _, dugum := range azdanCoga[:y.kopya] {
		y.shardSahipleri[shard] = append(y.shardSahipleri[shard], dugum.ID)
	}
}

func (y *ShardYerlesim) dengele(canlilar []Uye) {
	dugumShardSayisi := y.shardSayilari()
	for _, alici := range canlilar {
		for _, sahipler := range y.shardSahipleri {
			if len(sahipler) == 0 || slices.Contains(sahipler, alici.ID) {
				continue
			}

			yer := 0
			for i, dugumID := range sahipler {
				if dugumShardSayisi[dugumID] > dugumShardSayisi[sahipler[yer]] {
					yer = i
				}
			}

			yuklu := sahipler[yer]
			fark := dugumShardSayisi[yuklu] - dugumShardSayisi[alici.ID]
			if fark <= 1 {
				continue
			}

			dugumShardSayisi[yuklu]--
			dugumShardSayisi[alici.ID]++
			sahipler[yer] = alici.ID
		}
	}
}

func (y *ShardYerlesim) adaylar(id uint64, canlilar []Uye) []uint32 {
	shard := shardNo(id)
	if len(y.shardSahipleri[shard]) == 0 {
		y.shardAta(shard, canlilar)
	}
	y.dengele(canlilar)

	var sahipler, yedekler []uint32
	for _, dugum := range canlilar {
		if slices.Contains(y.shardSahipleri[shard], dugum.ID) {
			sahipler = append(sahipler, dugum.ID)
		} else {
			yedekler = append(yedekler, dugum.ID)
		}
	}

	sirali := sahipler
	for i := range yedekler {
		sirali = append(sirali, yedekler[(shard+i)%len(yedekler)])
	}
	return sirali
}

func (y *ShardYerlesim) Ekle(ctx context.Context, id uint64, metin string, v []byte) error {
	canlilar := y.kume.CanliUyeler()

	y.mu.Lock()
	if _, var_ := y.katalog[id]; var_ || y.ekleniyor[id] {
		y.mu.Unlock()
		return ErrVar
	}
	if len(canlilar) < y.kopya {
		y.mu.Unlock()
		return ErrYetersizKopya
	}
	y.ekleniyor[id] = true
	adaylar := y.adaylar(id, canlilar)
	y.mu.Unlock()

	defer func() {
		y.mu.Lock()
		delete(y.ekleniyor, id)
		y.mu.Unlock()
	}()

	istek := &kumepb.KaydetIstek{Id: id, Metin: metin, Vektor: v}
	var onaylar []uint32
	for len(onaylar) < y.kopya && len(adaylar) > 0 {
		n := min(y.kopya-len(onaylar), len(adaylar))
		onaylar = append(onaylar, y.paralelKaydet(ctx, adaylar[:n], istek)...)
		adaylar = adaylar[n:]
	}
	if len(onaylar) < y.kopya {
		return ErrYetersizKopya
	}

	y.mu.Lock()
	y.katalog[id] = onaylar
	y.mu.Unlock()
	return nil
}

func (y *ShardYerlesim) paralelKaydet(ctx context.Context, dugumler []uint32, istek *kumepb.KaydetIstek) []uint32 {
	ctx, iptal := context.WithTimeout(ctx, kaydetSuresi)
	defer iptal()

	tamam := make([]bool, len(dugumler))
	var bekle sync.WaitGroup
	for i, d := range dugumler {
		bekle.Add(1)
		go func() {
			defer bekle.Done()
			c, err := y.kume.Istemci(d)
			if err != nil {
				return
			}
			_, err = c.Kaydet(ctx, istek)
			tamam[i] = err == nil
		}()
	}
	bekle.Wait()

	var onaylar []uint32
	for i, d := range dugumler {
		if tamam[i] {
			onaylar = append(onaylar, d)
		}
	}
	return onaylar
}

func (y *ShardYerlesim) Getir(ctx context.Context, id uint64) (string, error) {
	// TODO
	return "", ErrYapilmadi
}

func (y *ShardYerlesim) Sor(ctx context.Context, v []byte, k int) ([]vektor.Sonuc, int, int, error) {
	// TODO
	return nil, 0, 0, ErrYapilmadi
}

func (y *ShardYerlesim) Toplam() int {
	y.mu.RLock()
	defer y.mu.RUnlock()
	return len(y.katalog)
}
