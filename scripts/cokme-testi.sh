#!/usr/bin/env bash
set -euo pipefail

# Ayarlar
KOORD="localhost"
PORT="7000"
HEdef_DUGUM="vektor-deposu-dugum-3"
KAYIT_SAYISI=10000
T3_YUK_SAYISI=1500
TMP_DIR=$(mktemp -d)

trap 'rm -rf "$TMP_DIR"' EXIT

# Koordinatöre tek komut gönderen yardımcı fonksiyon
komut_gonder() {
    printf "%s\nQUIT\n" "$1" | docker compose exec -T koordinator nc "$KOORD" "$PORT" | head -n -1
}

# ASK sonucundan sadece ID listesini çıkar (sıralı kıyaslama için)
ask_idleri() {
    printf "ASK 10 %s\nQUIT\n" "$1" | docker compose exec -T koordinator nc "$KOORD" "$PORT" \
        | grep -v '^RESULTS' | grep -v '^BYE' | awk '{print $1}' | tr '\n' ' '
}

# Kümenin temiz ve canlı olmasını bekle
kume_hazir_mi() {
    for _ in $(seq 1 15); do
        if komut_gonder "STATS" >/dev/null 2>&1; then
            return 0
        fi
        sleep 1
    done
    return 1
}

echo "=== Çökme Testi Başlıyor (T2 ve T3) ==="

# ---------------------------------------------------------
# T2: 10.000 kayıt, 1 düğüm kill -9, GET + 20 ASK doğrulama
# ---------------------------------------------------------
echo "[T2] 10.000 kayıt yükleniyor..."
{
    for i in $(seq 1 "$KAYIT_SAYISI"); do
        echo "ADD $i test_cumlesi_numara_${i}_sistem_programlama"
    done
    echo "QUIT"
} | docker compose exec -T koordinator nc "$KOORD" "$PORT" > "$TMP_DIR/t2_add.out"

T2_OK=$(grep -c '^OK$' "$TMP_DIR/t2_add.out" || true)

# 20 sabit sorgunun çökme öncesi ID sonuçlarını kaydet
> "$TMP_DIR/ask_once.txt"
for q in $(seq 1 20); do
    echo "$(ask_idleri "test_cumlesi_numara_${q}")" >> "$TMP_DIR/ask_once.txt"
done

# 3. düğümü kill -9 ile öldür
docker kill -s KILL "$HEdef_DUGUM" >/dev/null
sleep 8 # Koordinatörün düğümü OLU olarak işaretlemesi için bekle (6 sn eşiği)

# 10.000 GET kontrolü
{
    for i in $(seq 1 "$KAYIT_SAYISI"); do
        echo "GET $i"
    done
    echo "QUIT"
} | docker compose exec -T koordinator nc "$KOORD" "$PORT" > "$TMP_DIR/t2_get.out"

# Her satırın TEXT ile başlayıp başlamadığını say
T2_BULUNAN=$(grep -c '^TEXT ' "$TMP_DIR/t2_get.out" || true)
T2_EKSIK=$((KAYIT_SAYISI - T2_BULUNAN))

# 20 sabit sorgunun çökme sonrası ID sonuçlarını kaydet
> "$TMP_DIR/ask_sonra.txt"
for q in $(seq 1 20); do
    echo "$(ask_idleri "test_cumlesi_numara_${q}")" >> "$TMP_DIR/ask_sonra.txt"
done

ASK_FARK=0
if ! diff -q "$TMP_DIR/ask_once.txt" "$TMP_DIR/ask_sonra.txt" >/dev/null; then
    ASK_FARK=1
fi

if [[ "$T2_OK" -eq "$KAYIT_SAYISI" && "$T2_EKSIK" -eq 0 && "$ASK_FARK" -eq 0 ]]; then
    echo "T2 (1 düğüm kill -9, 10.000 GET + 20 ASK): GECTI"
else
    echo "T2 (1 düğüm kill -9, 10.000 GET + 20 ASK): KALDI  (OK: $T2_OK/$KAYIT_SAYISI, eksik GET: $T2_EKSIK, ASK farkı: $ASK_FARK)"
fi

# Düğümü tekrar ayağa kaldır
docker start "$HEdef_DUGUM" >/dev/null
sleep 4

# ---------------------------------------------------------
# T3: Yük altında kill -9 ve yeniden başlatma
# ---------------------------------------------------------
echo "[T3] Yük altında düğüm öldürme testi başlıyor..."
BASLANGIC_ID=20001
BITIS_ID=$((BASLANGIC_ID + T3_YUK_SAYISI - 1))
OK_DOSYA="$TMP_DIR/t3_ok_ids.txt"
> "$OK_DOSYA"

# Arka planda yük gönder ve OK alan ID'leri kaydet
(
    for i in $(seq "$BASLANGIC_ID" "$BITIS_ID"); do
        cevap=$(printf "ADD %s t3_dayaniklilik_kaydi_%s\nQUIT\n" "$i" "$i" \
            | docker compose exec -T koordinator nc "$KOORD" "$PORT" | head -n 1 || true)
        if [[ "$cevap" == "OK" ]]; then
            echo "$i" >> "$OK_DOSYA"
        fi
    done
) &
YUK_PID=$!

# Yük devam ederken rastgele bir an (2 sn sonra) düğümü öldür ve 3 sn sonra başlat
sleep 2
docker kill -s KILL "$HEdef_DUGUM" >/dev/null || true
sleep 3
docker start "$HEdef_DUGUM" >/dev/null || true

# Yükün bitmesini bekle
wait "$YUK_PID" || true
sleep 4 # Kurtarılan düğümün kümeye katılmasını bekle

# OK almış tüm ID'leri GET ile doğrula
EKSIK_IDLER=()
OK_TOPLAM=$(wc -l < "$OK_DOSYA")

while read -r id; do
    cevap=$(komut_gonder "GET $id" | head -n 1 || true)
    if [[ "$cevap" != TEXT* ]]; then
        EKSIK_IDLER+=("$id")
    fi
done < "$OK_DOSYA"

if [[ "$OK_TOPLAM" -gt 0 && "${#EKSIK_IDLER[@]}" -eq 0 ]]; then
    echo "T3 (yük altında kill -9 ve yeniden başlatma): GECTI  (doğrulanan OK: $OK_TOPLAM)"
else
    echo "T3 (yük altında kill -9 ve yeniden başlatma): KALDI  (OK almış ${#EKSIK_IDLER[@]} id okunamadı: ${EKSIK_IDLER[*]:0:10})"
fi
