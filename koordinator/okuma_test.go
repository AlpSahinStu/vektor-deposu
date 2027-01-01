package koordinator

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"reflect"
	"testing"
	"time"

	"google.golang.org/grpc"

	"vektordeposu/dugum"
	"vektordeposu/kumepb"
	"vektordeposu/vektor"
)

type denemeKumesi struct {
	*ShardYerlesim
	t        *testing.T
	depolar  map[uint32]dugum.Depo
	sunucu   map[uint32]*grpc.Server
	hazirlik context.Context
}

type donmusDugum struct{ dugum.Sunucu }

func (d *donmusDugum) Getir(ctx context.Context, _ *kumepb.GetirIstek) (*kumepb.GetirCevap, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (d *donmusDugum) Ara(ctx context.Context, _ *kumepb.AraIstek) (*kumepb.AraCevap, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func yeniDeneme(t *testing.T, saglam, donmus int) *denemeKumesi {
	t.Helper()
	kume, err := YeniKume(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &denemeKumesi{t: t, depolar: map[uint32]dugum.Depo{}, sunucu: map[uint32]*grpc.Server{}, hazirlik: t.Context()}
	if d.ShardYerlesim, err = YeniShardYerlesim(kume, 2, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for range saglam {
		depo := dugum.YeniBellekDepo()
		d.dugumEkle(depo, &dugum.Sunucu{Depo: depo})
	}
	for range donmus {
		d.dugumEkle(dugum.YeniBellekDepo(), &donmusDugum{})
	}
	return d
}

func (d *denemeKumesi) dugumEkle(depo dugum.Depo, s kumepb.DugumServer) {
	d.t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		d.t.Fatal(err)
	}
	g := grpc.NewServer()
	kumepb.RegisterDugumServer(g, s)
	go g.Serve(ln)
	d.t.Cleanup(g.Stop)
	c, err := d.kume.UyeOl(d.hazirlik, &kumepb.UyeOlIstek{Adres: ln.Addr().String()})
	if err != nil {
		d.t.Fatal(err)
	}
	d.depolar[c.DugumId], d.sunucu[c.DugumId] = depo, g
}

func (d *denemeKumesi) canlandir() {
	for _, u := range d.kume.CanliUyeler() {
		d.kume.KalpAtisi(d.hazirlik, &kumepb.KalpAtisiIstek{DugumId: u.ID})
	}
}

func (d *denemeKumesi) oluSay(id uint32) {
	d.kume.mu.Lock()
	d.kume.uyeler[id].Canli = false
	d.kume.mu.Unlock()
}

func (d *denemeKumesi) yaz(id uint64, metin string, v []float32, dugumler ...uint32) {
	d.t.Helper()
	for _, n := range dugumler {
		if err := d.depolar[n].Kaydet(id, metin, vektor.Kodla(v)); err != nil {
			d.t.Fatal(err)
		}
	}
}

func (d *denemeKumesi) ekle(id uint64, metin string, v []float32, dugumler ...uint32) {
	d.t.Helper()
	d.yaz(id, metin, v, dugumler...)
	d.katalog[id] = dugumler
}

func rastgeleVektor(r *rand.Rand) []float32 {
	v := make([]float32, vektor.Boyut)
	var kare float64
	for i := range v {
		v[i] = r.Float32() - 0.5
		kare += float64(v[i]) * float64(v[i])
	}
	for i := range v {
		v[i] /= float32(math.Sqrt(kare))
	}
	return v
}

func metinOf(id uint64) string { return fmt.Sprintf("Cümle %d.", id) }

// T2: bir düğüm ölünce GET ve ASK sonuçları değişmemeli.
func TestT2DugumOlunce(t *testing.T) {
	d := yeniDeneme(t, 5, 0)
	r := rand.New(rand.NewPCG(1, 1))
	tek := dugum.YeniBellekDepo()
	const kayit = 10_000
	for id := uint64(0); id < kayit; id++ {
		v := rastgeleVektor(r)
		a := uint32(id%5) + 1
		d.ekle(id, metinOf(id), v, a, a%5+1)
		tek.Kaydet(id, metinOf(id), vektor.Kodla(v))
	}
	sorgular := make([][]float32, 20)
	beklenen := make([][]vektor.Sonuc, 20)
	for i := range sorgular {
		sorgular[i] = rastgeleVektor(r)
		beklenen[i], _ = tek.Ara(sorgular[i], 10)
	}
	denetle := func(asama string, cevap, sorulan int) {
		t.Helper()
		d.canlandir()
		for i, q := range sorgular {
			s, c, n, _ := d.Sor(t.Context(), vektor.Kodla(q), 10)
			if c != cevap || n != sorulan {
				t.Fatalf("%s: cevap %d/%d, beklenen %d/%d", asama, c, n, cevap, sorulan)
			}
			if !reflect.DeepEqual(s, beklenen[i]) {
				t.Fatalf("%s: %d. sorgunun sonucu değişti:\n%v\n%v", asama, i, s, beklenen[i])
			}
		}
		for id := uint64(0); id < kayit; id++ {
			if id%1000 == 0 {
				d.canlandir()
			}
			if m, err := d.Getir(t.Context(), id); err != nil || m != metinOf(id) {
				t.Fatalf("%s: Getir(%d) = %q, %v", asama, id, m, err)
			}
		}
	}
	denetle("çökmeden önce", 5, 5)
	d.sunucu[3].Stop()
	denetle("düğüm öldü, henüz CANLI görünüyor", 4, 5)
	d.oluSay(3)
	denetle("düğüm OLU sayıldı", 4, 4)
}

func TestGetirHatalari(t *testing.T) {
	d := yeniDeneme(t, 3, 0)
	v := rastgeleVektor(rand.New(rand.NewPCG(2, 2)))
	d.ekle(1, "bir", v, 1, 2)
	if _, err := d.Getir(t.Context(), 99); !errors.Is(err, ErrBulunamadi) {
		t.Errorf("katalogda olmayan id: %v", err)
	}
	d.yaz(5, "yarım", v, 1) // düğümde var, katalogda yok
	if _, err := d.Getir(t.Context(), 5); !errors.Is(err, ErrBulunamadi) {
		t.Errorf("yarım kalmış ADD: %v", err)
	}
	d.oluSay(1)
	d.oluSay(2) // OLU görünüyorlar ama çalışıyorlar: yine de denenmeli
	if m, err := d.Getir(t.Context(), 1); err != nil || m != "bir" {
		t.Errorf("OLU görünen düğüm denenmedi: %q, %v", m, err)
	}
	d.sunucu[1].Stop()
	d.sunucu[2].Stop()
	if _, err := d.Getir(t.Context(), 1); !errors.Is(err, ErrErisilemez) {
		t.Errorf("bütün kopyalar ölü: %v", err)
	}
}

func TestDonmusDugum(t *testing.T) {
	d := yeniDeneme(t, 3, 2)
	v := rastgeleVektor(rand.New(rand.NewPCG(3, 3)))
	d.ekle(1, "bir", v, 4, 2)

	basla := time.Now()
	m, err := d.Getir(t.Context(), 1)
	if sure := time.Since(basla); err != nil || m != "bir" || sure > 1500*time.Millisecond {
		t.Errorf("Getir = %q, %v (%v)", m, err, sure)
	}
	basla = time.Now()
	s, c, n, _ := d.Sor(t.Context(), vektor.Kodla(v), 5)
	if sure := time.Since(basla); sure > 2500*time.Millisecond {
		t.Errorf("Sor %v sürdü, en fazla 2 sn olmalıydı", sure)
	}
	if c != 3 || n != 5 || len(s) != 1 || s[0].Metin != "bir" {
		t.Errorf("Sor = %v, %d/%d", s, c, n)
	}
}

func TestSorAyiklama(t *testing.T) {
	d := yeniDeneme(t, 3, 0)
	r := rand.New(rand.NewPCG(4, 4))
	q := rastgeleVektor(r)
	d.yaz(100, "yarım", q, 2, 3)
	d.yaz(101, "yarım", q, 2, 3)
	d.yaz(1, "eski deneme", q, 1)
	for id := uint64(1); id <= 3; id++ {
		d.ekle(id, metinOf(id), rastgeleVektor(r), 2, 3)
	}
	s, _, _, _ := d.Sor(t.Context(), vektor.Kodla(q), 3)
	idler := map[uint64]bool{}
	for _, x := range s {
		idler[x.ID] = true
		if x.Metin != metinOf(x.ID) {
			t.Errorf("yanlış metin: %v", x)
		}
	}
	if len(s) != 3 || len(idler) != 3 {
		t.Errorf("sonuçlar: %v", s)
	}
}
