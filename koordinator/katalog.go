package koordinator

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	shardSatiri = "S"
	kayitSatiri = "K"
)

type katalogDosyasi struct {
	mu              sync.Mutex
	dosya           *os.File
	dosyadakiSahipler [toplamShard][]uint32
	bozuk           error
}

func satirYap(tur string, no uint64, dugumIDleri []uint32) string {
	var s strings.Builder
	fmt.Fprintf(&s, "%s %d", tur, no)
	for _, dugumID := range dugumIDleri {
		fmt.Fprintf(&s, " %d", dugumID)
	}
	return fmt.Sprintf("%s %08x\n", s.String(), crc32.ChecksumIEEE([]byte(s.String())))
}

func satirCoz(satir string) (tur string, no uint64, dugumIDleri []uint32, ok bool) {
	son := strings.LastIndexByte(satir, ' ')
	if son < 0 || satir[son+1:] != fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(satir[:son]))) {
		return "", 0, nil, false
	}
	parcalar := strings.Fields(satir[:son])
	if len(parcalar) < 3 {
		return "", 0, nil, false
	}
	no, err := strconv.ParseUint(parcalar[1], 10, 64)
	if err != nil {
		return "", 0, nil, false
	}
	for _, p := range parcalar[2:] {
		dugumID, err := strconv.ParseUint(p, 10, 32)
		if err != nil {
			return "", 0, nil, false
		}
		dugumIDleri = append(dugumIDleri, uint32(dugumID))
	}
	return parcalar[0], no, dugumIDleri, true
}

func (y *ShardYerlesim) katalogAc() error {
	dosya, err := os.OpenFile(filepath.Join(y.veri, "katalog.log"), os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if err := y.katalogYukle(dosya); err != nil {
		dosya.Close()
		return err
	}
	y.kayitDefteri.dosya = dosya
	return nil
}

func (y *ShardYerlesim) katalogYukle(dosya *os.File) error {
	icerik, err := io.ReadAll(dosya)
	if err != nil {
		return err
	}

	saglam := 0
	for {
		uzunluk := bytes.IndexByte(icerik[saglam:], '\n')
		if uzunluk < 0 {
			break
		}
		tur, no, dugumIDleri, ok := satirCoz(string(icerik[saglam : saglam+uzunluk]))
		if !ok {
			break
		}
		switch {
		case tur == kayitSatiri:
			y.katalog[no] = dugumIDleri
		case tur == shardSatiri && no < toplamShard:
			y.shardSahipleri[no] = dugumIDleri
			y.kayitDefteri.dosyadakiSahipler[no] = slices.Clone(dugumIDleri)
		default:
			return fmt.Errorf("katalog.log: bilinmeyen satır: %s %d", tur, no)
		}
		saglam += uzunluk + 1
	}

	if saglam < len(icerik) {
		log.Printf("katalog.log: sondaki %d bayt yarım, kesiliyor", len(icerik)-saglam)
		if err := dosya.Truncate(int64(saglam)); err != nil {
			return err
		}
	}
	if err := dosya.Sync(); err != nil {
		return err
	}
	log.Printf("katalog.log: %d kayıt yüklendi", len(y.katalog))

	klasor, err := os.Open(y.veri)
	if err != nil {
		return err
	}
	defer klasor.Close()
	return klasor.Sync()
}

func (y *ShardYerlesim) katalogaYaz(kayitID uint64, onaylayanDugumIDleri []uint32) error {
	defter := &y.kayitDefteri
	defter.mu.Lock()
	defer defter.mu.Unlock()
	if defter.bozuk != nil {
		return defter.bozuk
	}

	var satirlar strings.Builder
	y.mu.RLock()
	for shard, sahipDugumIDleri := range y.shardSahipleri {
		if !slices.Equal(sahipDugumIDleri, defter.dosyadakiSahipler[shard]) {
			satirlar.WriteString(satirYap(shardSatiri, uint64(shard), sahipDugumIDleri))
			defter.dosyadakiSahipler[shard] = slices.Clone(sahipDugumIDleri)
		}
	}
	y.mu.RUnlock()
	satirlar.WriteString(satirYap(kayitSatiri, kayitID, onaylayanDugumIDleri))

	_, err := defter.dosya.WriteString(satirlar.String())
	if err == nil {
		err = defter.dosya.Sync()
	}
	if err != nil {
		defter.bozuk = fmt.Errorf("katalog.log yazılamadı: %w", err)
	}
	return defter.bozuk
}
