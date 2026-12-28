//go:build linux

package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"

	"vektordeposu/vektor"
)

const vektorKayit = 8 + vektor.Bayt // 1544 bayt

type sonucSatir struct {
	ad       string
	soguk    bool
	sureSn   float64
	minflt   int64
	majflt   int64
	enIyiID  uint64
	enIyiSkr float32
}

func onbellektenAt(fd int) {
	const posixFadvDontNeed = 4
	syscall.Syscall6(syscall.SYS_FADVISE64, uintptr(fd), 0, 0, posixFadvDontNeed, 0, 0)
}

func sorguOku(yol string, adet int) []float32 {
	f, err := os.Open(yol)
	if err != nil {
		hataCik("sorgu okuma", err)
	}
	defer f.Close()

	hedef := 12345
	if adet <= hedef {
		hedef = adet / 2
	}
	buf := make([]byte, vektorKayit)
	if _, err := f.ReadAt(buf, int64(hedef)*vektorKayit); err != nil {
		hataCik("sorgu kaydi okuma", err)
	}
	sorgu := make([]float32, vektor.Boyut)
	for j := 0; j < vektor.Boyut; j++ {
		sorgu[j] = math.Float32frombits(binary.LittleEndian.Uint32(buf[8+j*4:])) + 0.001
	}
	return sorgu
}

func araParalel(veri []byte, adet int, sorgu []float32, k int, isci int) []vektor.Sonuc {
	if isci < 1 {
		isci = 1
	}
	if isci > adet {
		isci = adet
	}

	parcaSonuclari := make([][]vektor.Sonuc, isci)
	var wg sync.WaitGroup
	adim := (adet + isci - 1) / isci

	for w := 0; w < isci; w++ {
		bas := w * adim
		bit := bas + adim
		if bas >= adet {
			break
		}
		if bit > adet {
			bit = adet
		}

		wg.Add(1)
		go func(idx, bas, bit int) {
			defer wg.Done()
			eniyi := make([]vektor.Sonuc, k)
			for i := range eniyi {
				eniyi[i].Skor = -math.MaxFloat32
			}
			for i := bas; i < bit; i++ {
				r := veri[i*vektorKayit : (i+1)*vektorKayit]
				var s float32
				for j := 0; j < vektor.Boyut; j++ {
					s += math.Float32frombits(binary.LittleEndian.Uint32(r[8+j*4:])) * sorgu[j]
				}
				if s > eniyi[k-1].Skor {
					id := binary.LittleEndian.Uint64(r[0:8])
					p := k - 1
					for p > 0 && eniyi[p-1].Skor < s {
						eniyi[p] = eniyi[p-1]
						p--
					}
					eniyi[p] = vektor.Sonuc{ID: id, Skor: s}
				}
			}
			parcaSonuclari[idx] = eniyi
		}(w, bas, bit)
	}
	wg.Wait()

	var tum []vektor.Sonuc
	for _, p := range parcaSonuclari {
		for _, s := range p {
			if s.Skor > -math.MaxFloat32 {
				tum = append(tum, s)
			}
		}
	}
	return vektor.EnIyiK(tum, k)
}

func olc(yol, mod string, soguk, seq bool, sorgu []float32, k, isci int) sonucSatir {
	f, err := os.Open(yol)
	if err != nil {
		hataCik("dosya acma", err)
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		hataCik("stat", err)
	}
	boy := int(st.Size())
	adet := boy / vektorKayit
	fd := int(f.Fd())

	if soguk {
		onbellektenAt(fd)
	}

	var once, sonra syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &once)
	basla := time.Now()

	var sonuclar []vektor.Sonuc
	switch mod {
	case "read":
		b := make([]byte, boy)
		if _, err := io.ReadFull(f, b); err != nil {
			hataCik("read", err)
		}
		sonuclar = araParalel(b, adet, sorgu, k, isci)
	case "mmap":
		m, err := syscall.Mmap(fd, 0, boy, syscall.PROT_READ, syscall.MAP_SHARED)
		if err != nil {
			hataCik("mmap", err)
		}
		if seq {
			_ = syscall.Madvise(m, syscall.MADV_SEQUENTIAL)
		}
		sonuclar = araParalel(m, adet, sorgu, k, isci)
		_ = syscall.Munmap(m)
	default:
		hataCik("mod", fmt.Errorf("gecersiz mod: %s", mod))
	}

	sure := time.Since(basla).Seconds()
	syscall.Getrusage(syscall.RUSAGE_SELF, &sonra)

	ad := mod
	if seq {
		ad = "mmap+seq"
	}
	var enIyiID uint64
	var enIyiSkr float32
	if len(sonuclar) > 0 {
		enIyiID = sonuclar[0].ID
		enIyiSkr = sonuclar[0].Skor
	}
	return sonucSatir{
		ad:       ad,
		soguk:    soguk,
		sureSn:   sure,
		minflt:   sonra.Minflt - once.Minflt,
		majflt:   sonra.Majflt - once.Majflt,
		enIyiID:  enIyiID,
		enIyiSkr: enIyiSkr,
	}
}

func main() {
	dosya := flag.String("dosya", "", "vektor.dat dosya yolu (ornek: $HOME/t5-veri/vektor.dat)")
	k := flag.Int("k", 5, "en iyi k sonuc")
	es := flag.Int("es", runtime.NumCPU(), "paralel isci (goroutine) sayisi")
	flag.Parse()

	if *dosya == "" {
		fmt.Fprintln(os.Stderr, "kullanim: go run ./cmd/m1 -dosya ~/t5-veri/vektor.dat [-k 5] [-es N]")
		os.Exit(2)
	}

	st, err := os.Stat(*dosya)
	if err != nil {
		hataCik("dosya bulunamadi", err)
	}
	adet := int(st.Size()) / vektorKayit
	if adet == 0 {
		hataCik("dosya bos", fmt.Errorf("kayit sayisi 0"))
	}

	fmt.Printf("Dosya: %s | Kayit: %d | Boyut: %.2f MB | Isci: %d | k=%d\n\n",
		*dosya, adet, float64(st.Size())/(1<<20), *es, *k)

	sorgu := sorguOku(*dosya, adet)

	senaryolar := []struct {
		mod   string
		soguk bool
		seq   bool
	}{
		{"read", true, false},
		{"read", false, false},
		{"mmap", true, false},
		{"mmap", false, false},
		{"mmap", true, true},
		{"mmap", false, true},
	}

	fmt.Println("| Yontem | Onbellek | Sure (sn) | T5 (<2 sn) | Minor Fault | Major Fault | En Iyi ID | Skor |")
	fmt.Println("|---|---|---|---|---|---|---|---|")

	for _, s := range senaryolar {
		r := olc(*dosya, s.mod, s.soguk, s.seq, sorgu, *k, *es)
		onb := "sicak"
		if r.soguk {
			onb = "soguk"
		}
		t5 := "GECTI"
		if r.sureSn >= 2.0 {
			t5 = "KALDI"
		}
		fmt.Printf("| %-8s | %-6s | %9.3f | %-10s | %11d | %11d | %9d | %.4f |\n",
			r.ad, onb, r.sureSn, t5, r.minflt, r.majflt, r.enIyiID, r.enIyiSkr)
		runtime.GC()
	}
}

func hataCik(ad string, err error) {
	fmt.Fprintf(os.Stderr, "HATA (%s): %v\n", ad, err)
	os.Exit(1)
}
