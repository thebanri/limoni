# Performans ve Kıyaslamalar (Benchmarks)

> 📐 **Önce [`docs/benchmark-methodology.md`](../benchmark-methodology.md) dosyasını okuyun.** Hangi sürümlerin ölçüldüğünü, harness'ın neyi yakalayıp neyi yakalamadığını ve hangi iddiaların henüz kanıtlanmadığını açıklar. Çapraz-framework koşucuları **Ratatui 0.30.2**, **Ultraviolet** (Bubble Tea v2 ve Lip Gloss v2'nin altındaki hücre render motoru) ve **Bubble Tea v1.3.10**'u hedefliyor. **Bubble Tea v2 koşucusu yoktur**: burada hiçbir şey onu link etmiyor, dolayısıyla bu depodaki hiçbir iddia v2'nin kendisi hakkında değildir.

Limoni, standart sanal terminal ortamında (120×40 hücre = 4.800 hücre) gerçek dirty diffing, kısmi güncellemeler, sanal kaydırma ve bellek tahsisatlarını ölçen kapsamlı bir kıyaslama paketine sahiptir.

Testleri yerel ortamınızda çalıştırmak için:
```bash
# Buffer Diff kıyaslamaları (kirli ve temiz kare testleri)
go test ./core/buffer -run '^$' -bench . -benchmem

# Widget ve Düzen kıyaslamaları
go test ./benchmarks -run '^$' -bench . -benchmem

# Çapraz-framework karşılaştırması: her koşucuyu derler, üçünü de üçer kez
# çalıştırır, medyan gecikmeyi koşular arası yayılımla raporlar ve koşucuların
# karşılaştırılamaz işaretlediği her oranı gizler. Ratatui için Rust gerekir.
./benchmarks/compare.sh
```

## Ölçülen sonuçlar

**AMD Ryzen 5 5600 (6Ç/12İ), Linux 7.4.0, Go 1.27.5, `-count=3`, medyan.** Mutlak
değerler donanıma bağlıdır; anlamlı olan, tek bir makinede commit'ler arasındaki
orandır. Yukarıdaki komutla yeniden üretilebilir.

| Kıyaslama İşlemi | Ölçülen Gecikme | Kare / İşlem Hızı | Bellek Tahsisatı | Açıklama |
| :--- | :--- | :--- | :--- | :--- |
| **`BenchmarkDiff_FullChanges`** | **`~64.3 µs`** | **~15.600 FPS** | **`0 B/op (0 allocs)`** | %100 tam ekran hücre değişimi (4.800 hücre) çift tampon diff işlemi ve ANSI akışı üretimi |
| **`BenchmarkDiff_PartialChanges`** | **`~11.2 µs`** | **~89.000 FPS** | **`0 B/op (0 allocs)`** | %10 ekran alanı değişimi (480 hücre) çift tampon diff işlemi |
| **`BenchmarkDiff_NoChanges`** | **`~2.98 ns`** | **~335.000.000 FPS** | **`0 B/op (0 allocs)`** | Tamponda hiçbir değişiklik olmadığında fast-path ile anında dönüş |
| **`BenchmarkTextHeavyFrame`** | **`~9.7 µs`** | **~103.000 FPS** | **`0 B/op (0 allocs)`** | 120 sütuna yayılan 40 satırlık unicode sembollü ve kelime kaydırmalı metin çizimi |
| **`BenchmarkHundredLayers`** | **`~71.8 µs`** | **~13.900 FPS** | **`1 B/op (0 allocs)`** | 100 katmanlı Block widget çizimi ve değerlendirmesi (Ratatui hundred-layers denklik testi) |
| **`BenchmarkTenThousandRowTable`** | **`~71.0 µs`** | **~14.100 FPS** | **`5 B/op (0 allocs)`** | 10.000 satırlık tabloda aktif imleç kaydırma (scrolling) ve görünür satır çizimi |
| **`BenchmarkOneMillionRowVirtualScroll`**| **`~6.8 µs`** | **~147.000 FPS** | **`384 B/op (4 allocs)`** | 1.000.000 satırlık sanal veri kaynağında aktif kaydırma ve görünür alan yönetimi |
| **`BenchmarkMouseHitTest`** | **`~122 ns`** | **~8.200.000 op/s** | **`0 B/op (0 allocs)`** | 100 tıklama bölgesi üzerinde hiyerarşik uzamsal fare tıklama tespiti |
| **`BenchmarkAsyncUpdateBurst`** | **`~247 ns`** | **~4.050.000 msg/s** | **`7 B/op (0 allocs)`** | Elm çalışma mimarisinde yüksek verimli asenkron mesaj kuyruğu iletimi |

> [!NOTE]
> **2027-01-02'de yeniden ölçüldü.** `BenchmarkTextHeavyFrame` her karede aynı metni
> çizer; tampon onu artık yeniden bölmek yerine kopyalıyor (önce 34 µs). Değişen
> metin için [metodolojideki](../benchmark-methodology.md#comparable-workloads)
> `text-heavy-120x40`'a bakın. `BenchmarkOneMillionRowVirtualScroll`
> 2,7 ms olarak yayımlanmıştı: benchmark, veri kaynağından o ana kadar geçtiği
> satır sayısı kadar satır istiyordu ve maliyeti her adımda büyüyordu.
> Düzeltilince 18 µs tuttu; temiz hücrelere yazma hızlanınca 7 µs oldu. Diğer satırların çoğu önceki tablodan biraz daha
> yavaş; o tablo grapheme cluster'lardan, bağlantılardan ve kaydırma aramasından
> önceye aitti. `BenchmarkDiff_PartialChanges` daha hızlı, çünkü diff değişmeyen
> satırları atlıyor (#55). Ayrıntılar
> [metodolojide](../benchmark-methodology.md#26-scroll-regions-and-ichdch-55).

> [!NOTE]
> **Şeffaflık ve Mühendislik Dürüstlüğü Garantisi**:
> Sentetik kısayollar, yapay tampon temizlemeleri veya statik sıfır-offset döngüleri kullanılmaz.
> - **Diff Kıyaslamaları**: Hücrelerin her karede bizzat değiştiği kalıcı çift tampon üzerinde çalışır; diff motorunu ve ANSI kodlayıcısını uçtan uca çalıştırır.
> - **Kaydırma Kıyaslamaları**: `Select((i * 7) % N)` ile satırlar arasında aktif olarak kaydırma yapar ve sürekli kaydırma altında bellek tüketimini test eder.
> - **100 Katman Testi**: Tıklama kestirmesi yerine 100 adet `Block` widget'ını ekrana bizzat çizer.
