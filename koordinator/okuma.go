package koordinator

import (
	"context"
	"slices"
	"sync"
	"time"

	"vektordeposu/kumepb"
	"vektordeposu/vektor"
)

const (
	getirSuresi = 1 * time.Second
	sorSuresi   = 2 * time.Second

	fazladanSonuc = 10
	enFazlaK      = 100
)

func (y *ShardYerlesim) kopyalar(id uint64) ([]uint32, bool) {
	y.mu.RLock()
	defer y.mu.RUnlock()
	k, ok := y.katalog[id]
	return k, ok
}

// Önce CANLI, sonra OLU görünen kopyalar denenir.
func (y *ShardYerlesim) Getir(ctx context.Context, id uint64) (string, error) {
	kopyalar, var_ := y.kopyalar(id)
	if !var_ {
		return "", ErrBulunamadi
	}
	var canlilar, oluler []uint32
	for _, d := range kopyalar {
		if u, ok := y.kume.Uye(d); ok && u.Canli {
			canlilar = append(canlilar, d)
		} else {
			oluler = append(oluler, d)
		}
	}
	for _, d := range append(canlilar, oluler...) {
		if metin, ok := y.dugumdenGetir(ctx, d, id); ok {
			return metin, nil
		}
	}
	return "", ErrErisilemez
}

func (y *ShardYerlesim) dugumdenGetir(ctx context.Context, dugum uint32, id uint64) (string, bool) {
	c, err := y.kume.Istemci(dugum)
	if err != nil {
		return "", false
	}
	ctx, iptal := context.WithTimeout(ctx, getirSuresi)
	defer iptal()
	g, err := c.Getir(ctx, &kumepb.GetirIstek{Id: id})
	if err != nil || !g.Bulundu {
		return "", false
	}
	return g.Metin, true
}

func (y *ShardYerlesim) Sor(ctx context.Context, v []byte, k int) (sonuclar []vektor.Sonuc, cevapVeren, sorgulanan int, err error) {
	canlilar := y.kume.CanliUyeler()
	istek := &kumepb.AraIstek{Vektor: v, K: uint32(min(k+fazladanSonuc, enFazlaK))}

	ctx, iptal := context.WithTimeout(ctx, sorSuresi)
	defer iptal()

	cevaplar := make([]*kumepb.AraCevap, len(canlilar))
	var bekle sync.WaitGroup
	for i, u := range canlilar {
		bekle.Add(1)
		go func() {
			defer bekle.Done()
			c, err := y.kume.Istemci(u.ID)
			if err != nil {
				return
			}
			if a, err := c.Ara(ctx, istek); err == nil {
				cevaplar[i] = a
			}
		}()
	}
	bekle.Wait()

	goruldu := map[uint64]bool{}
	for i, a := range cevaplar {
		if a == nil {
			continue
		}
		cevapVeren++
		for _, s := range a.Sonuclar {
			// Tekrarlar ve yarım kalmış ADD kayıtları atılır.
			kopyalar, var_ := y.kopyalar(s.Id)
			if goruldu[s.Id] || !var_ || !slices.Contains(kopyalar, canlilar[i].ID) {
				continue
			}
			goruldu[s.Id] = true
			sonuclar = append(sonuclar, vektor.Sonuc{ID: s.Id, Skor: s.Skor, Metin: s.Metin})
		}
	}
	return vektor.EnIyiK(sonuclar, k), cevapVeren, len(canlilar), nil
}
