package main

import (
	"bufio"
	"encoding/binary"
	"flag"
	"fmt"
	"hash/crc32"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"

	"vektordeposu/vektor"
)

const metinBaslik = 8 + 4 + 4

func main() {
	klasor := flag.String("klasor", "t5-veri", "metin.dat ve vektor.dat yazilacak klasor")
	adet := flag.Int("n", 1_000_000, "uretilecek kayit sayisi")
	ilk := flag.Uint64("ilk", 1, "baslangic id degeri")
	tohum := flag.Uint64("tohum", 42, "rastgele sayi uretici tohumu")
	flag.Parse()

	if vektor.Bayt != vektor.Boyut*4 {
		fmt.Fprintf(os.Stderr, "beklenmeyen vektor boyutu: Boyut=%d Bayt=%d\n", vektor.Boyut, vektor.Bayt)
		os.Exit(1)
	}
	vektorKayit := 8 + vektor.Bayt

	if err := os.MkdirAll(*klasor, 0o755); err != nil {
		hataCik("klasor olusturma", err)
	}

	metinYol := filepath.Join(*klasor, "metin.dat")
	vektorYol := filepath.Join(*klasor, "vektor.dat")

	metinF, err := os.Create(metinYol)
	if err != nil {
		hataCik("metin.dat olusturma", err)
	}
	defer metinF.Close()

	vektorF, err := os.Create(vektorYol)
	if err != nil {
		hataCik("vektor.dat olusturma", err)
	}
	defer vektorF.Close()

	const tamponBoyut = 4 << 20 // 4 MB ardisik yazma tamponu
	mw := bufio.NewWriterSize(metinF, tamponBoyut)
	vw := bufio.NewWriterSize(vektorF, tamponBoyut)

	var mBas [metinBaslik]byte
	vKayit := make([]byte, vektorKayit)
	vec := make([]float64, vektor.Boyut)
	metinBuf := make([]byte, 0, 256)

	rng := rand.New(rand.NewPCG(*tohum, 1))
	basla := time.Now()

	for i := 0; i < *adet; i++ {
		id := *ilk + uint64(i)

		// metin.dat: [id: uint64][uzunluk: uint32][crc32: uint32][metin]
		metinBuf = fmt.Appendf(metinBuf[:0], "Kayit %d: sistem programlama T5 performans testi cumlesi (%d).", id, i%1000)
		binary.LittleEndian.PutUint64(mBas[0:8], id)
		binary.LittleEndian.PutUint32(mBas[8:12], uint32(len(metinBuf)))
		binary.LittleEndian.PutUint32(mBas[12:16], crc32.ChecksumIEEE(metinBuf))

		if _, err := mw.Write(mBas[:]); err != nil {
			hataCik("metin baslik yazma", err)
		}
		if _, err := mw.Write(metinBuf); err != nil {
			hataCik("metin icerik yazma", err)
		}

		// vektor.dat: [id: uint64][Boyut x float32] (L2 normalize edilmis)
		var kareToplam float64
		for j := 0; j < vektor.Boyut; j++ {
			val := rng.Float64()*2 - 1
			vec[j] = val
			kareToplam += val * val
		}
		invNorm := float32(1.0 / math.Sqrt(kareToplam))
		binary.LittleEndian.PutUint64(vKayit[0:8], id)
		for j := 0; j < vektor.Boyut; j++ {
			binary.LittleEndian.PutUint32(vKayit[8+j*4:12+j*4], math.Float32bits(float32(vec[j])*invNorm))
		}

		if _, err := vw.Write(vKayit); err != nil {
			hataCik("vektor yazma", err)
		}

		if (i+1)%200_000 == 0 {
			fmt.Printf("  %d / %d kayit yazildi (%.1f sn)\n", i+1, *adet, time.Since(basla).Seconds())
		}
	}

	if err := mw.Flush(); err != nil {
		hataCik("metin flush", err)
	}
	if err := vw.Flush(); err != nil {
		hataCik("vektor flush", err)
	}
	if err := metinF.Sync(); err != nil {
		hataCik("metin sync", err)
	}
	if err := vektorF.Sync(); err != nil {
		hataCik("vektor sync", err)
	}

	mbInfo, _ := metinF.Stat()
	vbInfo, _ := vektorF.Stat()
	fmt.Printf("Tamamlandi: %d kayit, %.2f sn\n", *adet, time.Since(basla).Seconds())
	fmt.Printf("  %s: %.2f MB (%d bayt)\n", metinYol, float64(mbInfo.Size())/(1<<20), mbInfo.Size())
	fmt.Printf("  %s: %.2f MB (%d bayt)\n", vektorYol, float64(vbInfo.Size())/(1<<20), vbInfo.Size())
}

func hataCik(ad string, err error) {
	fmt.Fprintf(os.Stderr, "HATA (%s): %v\n", ad, err)
	os.Exit(1)
}
