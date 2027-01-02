<p align="center">
  <img src="assets/logo.png" alt="Limoni Logo" width="160" />
</p>

<h1 align="center">🍋 Limoni</h1>

<p align="center">
  <strong>Go için bir terminal arayüz motoru: testler tıklayabilir, AI agent'lar kullanabilir,<br>garbage collector ise hiç görmez.</strong>
</p>

<p align="center">
  <a href="https://github.com/thebanri/limoni/actions"><img src="https://img.shields.io/github/actions/workflow/status/thebanri/limoni/ci.yml?branch=main&style=flat-square&logo=github" alt="Derleme Durumu"></a>
  <a href="https://pkg.go.dev/github.com/thebanri/limoni"><img src="https://img.shields.io/badge/go.dev-referans-007d9c?style=flat-square&logo=go&logoColor=white" alt="Go Referansı"></a>
  <a href="https://app.codecov.io/gh/thebanri/limoni"><img src="https://img.shields.io/codecov/c/github/thebanri/limoni?style=flat-square&logo=codecov" alt="Kapsam"></a>
  <a href="https://golang.org"><img src="https://img.shields.io/badge/go-%3E%3D%201.25-blue?style=flat-square&logo=go" alt="Go Sürümü"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/lisans-Apache_2.0-blue?style=flat-square" alt="Lisans"></a>
  <a href="docs/tr/benchmarks.md"><img src="https://img.shields.io/badge/%C3%A7izim%20yolu-0_B%2Fop-brightgreen?style=flat-square" alt="Sıfır Bellek Tahsisatı"></a>
</p>

<p align="center">
  <a href="README.md">English</a> • <a href="README_TR.md">Türkçe</a>
</p>

<p align="center">
  <strong><a href="https://thebanri.github.io/limoni/">▶ Tarayıcıda dene</a></strong> — aynı motor WebAssembly'ye derlenmiş hâlde çalışıyor, kurulum gerekmiyor.
</p>

<p align="center">
  <a href="https://buymeacoffee.com/thebanri"><img src="https://cdn.buymeacoffee.com/buttons/v2/default-yellow.png" alt="Buy Me A Coffee" height="50"></a>
</p>

<p align="center">
  <img src="assets/xray.gif" alt="Ay ışığında piksel bir gece şehri ve geçen bir tren; röntgen geçişi yalnızca Limoni'nin farkının her karede gönderdiği hücreleri yakıyor, yanında tam yeniden çizime karşı gönderilen bayt sayacı" width="100%" />
  <br><sub>Yalnızca değişen gönderilir: <code>go run ./examples/xray</code> farkın yazdığı her hücreyi yakar.</sub>
</p>

---

## Hızlı başlangıç

```bash
go get github.com/thebanri/limoni
```

```go
package main

import "github.com/thebanri/limoni"

func main() {
	limoni.Run(func(f *limoni.Frame, ev *limoni.Event) bool {
		if ev != nil && ev.Type == limoni.EventKey && ev.Key.Type == limoni.KeyEsc {
			return false // çıkış
		}
		f.RenderWidget(limoni.Border(
			limoni.Center(limoni.Label("Limoni'den merhaba 🍋  (Esc ile çık)", limoni.Bold())),
			limoni.SymbolsRounded,
			limoni.Fg(limoni.Hex("#FFCC00")),
		), f.Area())
		return true
	})
}
```

Hemen çalışan ve testi hazır yazılmış bir proje de oluşturabilirsin:

```bash
go run github.com/thebanri/limoni/cmd/limoni@latest new uygulamam    # -template counter|dashboard|form|chat|agent|ssh
cd uygulamam && go mod tidy && go run .
go test ./...                                                         # her şablon bir uitest testiyle gelir
```

**Sonraki adımlar:** [Başlangıç rehberi](docs/tr/getting-started.md) · [Widget galerisi](docs/widget-gallery.md) · [Örnekler](#örnekler)

---

## Neden Limoni

### 1. Arayüzün bir semantik ağacı var: testler ve agent'lar widget'lara adıyla ulaşır

[termwright](https://github.com/fcoury/termwright) ve
[mcp-tui-test](https://github.com/GeorgePearse/mcp-tui-test) gibi terminal otomasyon
araçlarının çoğu ekrandaki karakter ızgarasını okur. Bu yüzden düzen bir sütun
kaydığında test bozulur. Limoni uygulaması ise her karede bir semantik ağaç kurar
(ekran okuyucunun kullandığı ağacın aynısı). Aşağıdaki araçlar ızgara yerine bu
ağaç üzerinde çalışır.

**`uitest`: Playwright tarzı testler.** Kontroller `sleep` yerine bekler. Bir test
başarısız olursa son karenin ağacının tamamını yazdırır.

```go
page := uitest.Run(t, 80, 24, app.draw)            // süreç içinde: terminal gerekmez

page.GetByRole("input", "New task").Type("Tag v1.0")
page.GetByRole("button", "Add task").Click()
page.Expect(page.GetByRole("list-item", "").Within(page.GetByRole("list", "Tasks"))).ToHaveCount(3)
page.Expect(page.GetByID("status")).ToContainLabel("Added")
```

**`limoni-mcp`: uygulamayı bir AI agent'a kullandır.** Claude Code, Cursor veya
herhangi bir MCP istemcisine aynı ağaç üzerinde çalışan sekiz araç verir (`tree`,
`click`, `type_text`, `wait_for`…). Kayda alınmış bir denemede Claude Code, bir sürüm
kontrol listesini 17 araç çağrısında tamamladı. Buna, agent'ın geri okuyamadığı bir
deploy token'ını yazmak da dahildi.

```bash
go run -tags limoni_debug ./examples/agent_checklist
claude mcp add limoni -- limoni-mcp -socket "$XDG_RUNTIME_DIR/limoni-checklist.sock"
```

Otomasyon soketi yalnızca `-tags limoni_debug` ile yapılan derlemelerde var.
Varsayılan olarak kapalıdır, yalnızca aynı kullanıcı bağlanabilir ve gizli alanlar
hiçbir zaman dışarı verilmez.
→ [Semantik otomasyon, MCP ve uitest](docs/tr/automation.md)

### 2. Hissedilen yerde hızlı

- **Kare başına sıfır heap tahsisatı.** Render motoru, tüm widget'ların çizimi ve yaygın girdi widget'larının tıklama işlemesi bunun kapsamında ve CI'da zorunlu tutuluyor, böylece animasyonlar GC duraklamalarıyla takılmaz. Sürükleyen ya da kodunuzu çağıran widget'lar da (Table, Slider, Dialog, TreeView, CommandPalette) durumları bağlıyken buna dahil. [Ayrıntılar](docs/architecture.md#5-allocation-free-interactive-frames).
- **Kare başına az bayt.** Boş diziler `ECH`/`EL`, tekrarlar `REP` olarak gönderilir. 120×40 ekranı yeni bir harf ve yeni renklerle doldurmak **1.036 bayt** tutar, boşta bekleyen bir uygulama ise **hiç bayt göndermez**. SSH üzerinde hissettiğin şey CPU değil, gönderilen bayttır.
- **Sanal tablo ve listeler.** Yalnızca görünen satırlar işlendiği için bir milyon satır kare başına ~7 µs'de kayar.

| Ryzen 5 5600, Go 1.27.5 üzerinde ölçüldü | Gecikme | Tahsisat |
| :--- | ---: | ---: |
| Tam ekran diff, 120×40, her hücre değişmiş | ~64 µs | 0 |
| Ekranın %10'u değişmiş | ~11 µs | 0 |
| Hiçbir şey değişmemiş | ~3 ns | 0 |
| Üst üste 100 blok, çizim ve diff | ~72 µs | 0 |

Mutlak değerler makineye bağlıdır. Ratatui 0.30.2, Ultraviolet ve Bubble Tea v2.0.9
ile karşılaştırmalar, hangi oranların *anlamlı olmadığı* da dahil olmak üzere,
[docs/tr/benchmarks.md](docs/tr/benchmarks.md) ve
[metodoloji](docs/benchmark-methodology.md) belgelerinde. Önceki bir ölçüm 4.700 kat
üstünlük göstermişti. Bu, benchmark düzeneğindeki bir hatadan kaynaklanıyordu;
[metodoloji](docs/benchmark-methodology.md#the-4700-that-was-a-harness-bug) belgesi
hatanın nasıl yakalandığını anlatıyor.

### 3. Diğer TUI kütüphanelerinin sana bıraktığı parçalar hazır

| | |
| :--- | :--- |
| 🕶️ **3D** | OBJ/STL/PLY/GLB için Lambert ve Gouraud gölgelendirmeli, terminal hücrelerine çizen yazılımsal rasterleştirici |
| 🖼️ **Görseller** | Kitty, Sixel, iTerm2 ve yarım blok (half-block) yedeği |
| 📊 **Grafikler** | Braille çizgi grafik, çubuk grafik, pasta grafik, sparkline |
| 📝 **Markdown** | Başlıklar, listeler (iç içe, numaralı, görev), alıntılar, tablolar, bağlantılar ve dile göre renklendirilen kod blokları — hâlâ akmakta olan bir blok dahil |
| ♿ **Erişilebilirlik** | Semantik ağaç, ekran okuyucu satır modu, `NO_COLOR`, yüksek kontrast, azaltılmış hareket |
| 🧬 **Unicode** | UAX #29 grapheme cluster'ları (Unicode 17.0, 766 uygunluk testinin tamamı geçiyor), böylece bayraklar ve aile emojileri tek hücre kaplar |
| 🔗 **Köprüler** | OSC 8 bağlantıları, markdown içinde ya da herhangi bir stilde — terminal gösteremiyorsa adres metin olarak yazılır |
| 📃 **Inline mod** | `gum` gibi normal ekranın bir bandında çizer, terminal geçmişi (scrollback) korunur |
| ⏺️ **Oturum tekrarı** | Bir oturumu kaydet, regresyon testi olarak tekrar oynat ([doküman](docs/tr/session-recording.md)) |
| 🌐 **Her yerde** | Linux, macOS, BSD, Windows, tarayıcıda WebAssembly, SSH oturumları |

Yalnızca iki bağımlılık var: `golang.org/x/sys` ve `golang.org/x/crypto`.

<table>
  <tr>
    <td><img src="assets/treeview.gif" alt="Görsel önizlemeli TreeView" /></td>
    <td><img src="assets/chart.gif" alt="Grafikler" /></td>
  </tr>
  <tr>
    <td align="center"><code>go run ./examples/treeview</code></td>
    <td align="center"><code>go run ./examples/charts</code></td>
  </tr>
</table>

### Limoni sana uygun mu?

**Limoni'yi seç**, eğer Go ile bir terminal uygulaması yazıyorsan ve bunlardan biri önemliyse:

- **Arayüzü test etmek ya da bir yapay zeka agent'ına kullandırmak istiyorsan**,
  ekran koordinatlarıyla değil widget rolü ve etiketiyle (`uitest`, `limoni-mcp`).
- **Sık yeniden çiziyorsa**: dashboard'lar, log görüntüleyiciler, izleme araçları,
  oyunlar, animasyon, SSH üzerinden çalışan her şey. Çizim yolu çöp üretmez ve az bayt gönderir.
- **Diğer kütüphanelerin sana bıraktığı şeylere ihtiyacı varsa**: 3D modeller, görseller,
  grafikler, markdown, bir milyon satırlık tablo, ekran okuyucu desteği, tarayıcıda WebAssembly.
- **İki stili tek kütüphanede istiyorsan**: dashboard'lar için immediate mode
  (`limoni.Run`), formlar ve sihirbazlar için Elm mimarisi (`limoni.RunProgram`).
- **Küçük bir bağımlılık ağacı istiyorsan**: `golang.org/x/sys` ve `golang.org/x/crypto`.

**Başka bir şey seç**, eğer:

- Bugün **kararlı bir 1.0 API**'ye ihtiyacın varsa. Limoni henüz 1.0 öncesinde ([Durum](#durum)).
- **Charm ekosistemine** (Bubbles, Huh, Glamour, Wish) ve topluluğuna dayanıyorsan.
  Bubble Tea daha büyük ve daha eski bir proje. Elinde bir Bubble Tea uygulaması varsa
  `compat/bubbletea` modellerini Limoni üzerinde çalıştırır
  ([geçiş rehberi](docs/bubbletea-migration.md), İngilizce); yeniden yazmadan deneyebilirsin.
- **Rust** yazıyorsan: Ratatui kullan.
- Uygulama **tek seferlik bir soruysa** (tek bir soru, bir spinner): küçük bir prompt
  kütüphanesini öğrenmek daha az iş.

Bubble Tea v1/v2 ve Ratatui 0.30 ile özellik özellik karşılaştırma:
[docs/tr/comparison.md](docs/tr/comparison.md).

---

## Limoni ile yapıldı: zest

<p align="center"><img src="assets/zest.gif" alt="zest bir milyon satırlık logu billing hatalarına süzüyor, bir satırın ayrıntılarını açıyor, ardından filtreyi kaldırıp satırı bağlamıyla gösteriyor" width="100%" /></p>

[**zest**](cmd/zest) bir log görüntüleyici ve Limoni'nin amiral gemisi uygulaması. Dosyaları ve pipe'ları
takip eder, satırları seviyeye göre renklendirir ve bir milyon satırı donmadan filtreler. 67 MiB'lık,
1.000.000 satırlık bir log yaklaşık yarım saniyede ekrana gelir.

```bash
go install github.com/thebanri/limoni/cmd/zest@latest
zest -demo 1000000        # ya da: zest app.log, kubectl logs -f pod | zest
```

Ya da [tarayıcıda dene](https://thebanri.github.io/limoni/): "Logs · zest" sekmesi.

### Kabuğun için: backdrop-shell

<p align="center"><img src="assets/backdrop-shell.gif" alt="backdrop-shell: hareketli bir auroranın önünde fish istemi; ls dosyaları önünde listeliyor, backdrop-shell opacity 0.9 sahneyi anında belirginleştiriyor, backdrop-shell enable -scene synthwave açık terminali neon bir ızgaranın üstünde çizgili bir gün batımına geçiriyor" width="100%" /></p>

[**backdrop-shell**](apps/backdrop-shell) kabuğunun arkasına, hangi terminal olursa olsun, hareketli bir
sahne koyar: kuzey ışıkları, gece şehri, yıldız alanı, synthwave gün batımı, bir resim ya da göz kırpan,
kayan kendi ASCII art'ın. Öndeki yazı net kalır, seçip kopyaladığında yalnızca kabuğun yazdığı gelir,
pencere daralınca hiçbir satır kaybolmaz; opaklığı ya da sahneyi değiştirdiğinde açık olan her terminal
anında değişir. Bir çekirdeğin yaklaşık binde beşini harcar, pencere arka plandayken hiç harcamaz.

```bash
curl -fsSL https://raw.githubusercontent.com/thebanri/limoni/main/apps/backdrop-shell/install.sh | sh
backdrop-shell opacity 0.3                # daha sönük, açık her terminalde
backdrop-shell enable -scene synthwave    # ya da -image duvar.jpg, ya da -art benim.txt
```

Kendi art'ını çizmek ve canlandırmak: [docs/tr/backdrop-art.md](docs/tr/backdrop-art.md). Aynı sahneler
`limoni.WithBackdrop(backdrop.Aurora())` ile her Limoni uygulamasının arkasına da konabilir.

### Bir de oyunlar

[**Lemon Drop**](apps/lemondrop) düşen bloklar oyunu; yere değen parça kendi renginde kuma dönüşüp dağılır.
Duvardan duvara uzanan tek renkli bir kum yolu satırın yerini tutar: yanıp söner, üstündekiler düşer ve
bazen bir sonrakini kurar.

```bash
go install github.com/thebanri/limoni/apps/lemondrop@latest
lemondrop
```

Ya da [tarayıcıda oyna](https://thebanri.github.io/limoni/?app=lemondrop); sesi ve dünya skor
tablosu da var.

[**Lemon Snake**](apps/lemonsnake) limon yiyen bir yılan. Her beş limonda uzak köşeden bir canavar çıkar ve
başın peşine düşer; yediğin her limon iki çekirdek getirir, onları canavara tükür. Gövdeye basarsa oradan
koparır. Her seviye daha hızlıdır, canavarı da; tahtayı doldurursan kazanırsın. `t` beş renk teması arasında istediğin an geçer. Yarım blok piksellerle akıcı çizilir, yumuşak
sentezlenmiş sesleri vardır ve biten oyunlar Lemon Drop'unkiyle aynı ortak skor tablosuna gider.

```bash
go install github.com/thebanri/limoni/apps/lemonsnake@latest
lemonsnake
```

Ya da [tarayıcıda oyna](https://thebanri.github.io/limoni/?app=lemonsnake); sesi ve dünya skor
tablosu da var.

<p align="center"><img src="assets/lemonsweep.png" alt="Lemon Sweep: üstte can barıyla dev bir yengeç mini boss, terminal penceresi duvarlar arasında bir tview modalı, bir Bubble Tea bardağı ve bir ncurses kutusu, havada yeşil baytlar, bir bumerang ve bir şimşek, sol üstte mini harita, sol altta kalp ve dash işareti" width="100%" /></p>

[**Lemon Sweep**](apps/lemonsweep) terminallerden yapılmış bir terminalde geçen birinci şahıs bir roguelite:
duvarlar bir kabuk, bir log görüntüleyici, biraz Go ve htop. Sen çöp toplayıcısın; Bubble Tea, Ratatui,
tview, Ink ve ncurses heap'e saldırıyor, her biri kendi uygulamalarının göründüğü gibi çizilmiş: pembe
yuvarlak kutular ve spinner'lar, Ferris, ölünce düğmelerine bölünen çift çizgili modallar, ikiye ayrılan
`</>`. Mouse ile nişan alırsın (boşalan şarjör kendiliğinden dolar) ve her seviyede bir augment kartı
seçersin; elindeki her kart son seviyesindeyse seviye rastgele bir stat verir. Bölünen, seken, patlayan ve
sıçrayan mermiler birbirini katlayıp bozuk bir şeye dönüşür; hangi kartların birlikte iyi gittiğini
RECIPES (tarif kitabı) söyler. Başlıkta dört haritadan birini seçersin: her iki dakikada bir mini boss,
her iki buçuk dakikada bir boss, onuncu dakikada haritanın bekçisi gelir; o ayakta kalırsa baskı başlar
(zırh, yalıtım, hız) ve hiçbir build ona uzun dayanmaz. Deneyim sen üstünden geçene kadar havada asılı
kalır, köşe de saklanacak yer değildir. Skor tablosu yok: rekorlar makinede ya da tarayıcıda kalır.

```bash
go install github.com/thebanri/limoni/apps/lemonsweep@latest
lemonsweep
```

`command not found` mı? `go install` programları `$(go env GOPATH)/bin` klasörüne koyar, genelde
`~/go/bin`; macOS bu klasörü `PATH`'e eklemez. `~/go/bin/lemonsweep` ile çalıştır ya da `~/.zshrc`
dosyasına `export PATH="$PATH:$(go env GOPATH)/bin"` ekleyip yeni bir terminal aç.

Ya da [tarayıcıda oyna](https://thebanri.github.io/limoni/?app=lemonsweep); orada mouse ile bakmak için imleç
kilitlenir. Bir kare, en bozuk build'in dolu havuzları dahil, hiç bellek ayırmaz.

<p align="center"><img src="assets/pikap.gif" alt="pikap demo plağını çalıyor: iğne plağın ortasına konuyor, plak ileri geri sürüklenip scratch yapılıyor, sonra ASCII ile çiziliyor" /></p>

[**pikap**](apps/pikap) yarım bloklarla (istersen ASCII ile) çizilmiş bir pikap. Bilgisayarda o an ne çalıyorsa onu izler
(Spotify, bir tarayıcı sekmesi, mpv, MPRIS konuşan her şey): kapak plağın üstünde döner, kol şarkı
ilerledikçe plağın üstünde ilerler. Plağı ya da kolu sürükleyerek şarkıyı ileri geri alabilirsin.
Dosya verilirse onları kendisi çalar; o zaman durdurunca müzik plakla birlikte yavaşlar, plağı
sürüklemek scratch yapar.

```bash
go install github.com/thebanri/limoni/apps/pikap@latest
pikap            # çalanı izle
pikap ~/Music    # ya da dosyaları çal
```

### Kullananlar

- [**residual**](https://git.merith.xyz/residual/) — Go ile sıfırdan yazılmış kullanıcı alanına sahip,
  Alpine tabanlı, geliştirilmekte olan bir işletim sistemi.
- [**TuiSense**](https://github.com/Phobby/TuiSense) — terminalde oyun kolu yönetimi ve tanılama
  (önce DualSense), dönen bir 3D kol ile.
- [**RogerAI**](https://rogerai.fm) — roger CLI'daki Edge filo ve sağlık ekranları.

---

## Uygulama yazmanın iki yolu

| | Immediate mode | Bildirimsel (Elm mimarisi) |
| :--- | :--- | :--- |
| **Giriş noktası** | `limoni.Run(func(f, ev) bool)` | `limoni.RunProgram(ctx, model)` |
| **Durum nerede** | senin closure'ında | `Init` / `Update` / `View` içeren bir `limoni.Model`'de |
| **Uygun olduğu işler** | dashboard, 3D, oyun, animasyon | form, sihirbaz, CRUD aracı, asenkron işler |
| **Çalışma zamanı ne sağlar** | her olayda yeniden çizim | komutlar, iptal, panic kurtarma, oturum kaydı |

İkisi de aynı render motorunu ve widget'ları kullanır ve kök paketten erişilebilir.
[`examples/counter`](examples/counter), 80 satırın altında eksiksiz bir bildirimsel
uygulama. Bubble Tea'den mi geliyorsun? [Geçiş rehberine](docs/bubbletea-migration.md)
bak.

---

## Widget'lar

| Kategori | Widget'lar |
| :--- | :--- |
| **Düzen** | `VStack` / `HStack` / `ZStack`, `Flex`, `Border`, ızgara düzeni (`layout.GridLayout`), `Block` (kenarlık birleştirmeli), `SplitPane` (sürüklenebilir), `Viewport`, `Dialog`, `Popup`, `StatusBar` |
| **Veri** | `Table` (sanal), `List` (sanal), `TreeView`, `FilePicker`, `Calendar`, `Sparkline`, `ProgressBar`, `Gauge`, `LineGauge`, `RichText` |
| **Grafikler** | `LineChart`, `BarChart`, `PieChart` — Braille, sekstant ya da kadran marker'ları |
| **Girdi** | `TextInput`, `Autocomplete`, `TextArea`, `Checkbox`, `RadioGroup`, `Select`, `Slider`, `ColorPicker` |
| **Gezinme** | `Tabs`, `Scrollbar`, `CommandPalette`, bulanık arama (fuzzy search), tuş bağlama yöneticisi |
| **Geri bildirim** | `Spinner`, `Toast`, masaüstü bildirimleri (OSC 9 / OSC 99) |
| **Grafik** | `Canvas` (Braille, sekstant, kadran, blok), noktalarla ya da kitty/iTerm2/Sixel üzerinden resim olarak 3D modeller, `Image` |
| **Metin** | `Markdown`, `CodeView` (sözdizimi renklendirme), `BigText`, `Label`, `Paragraph` |
| **Araçlar** | `DevTools` paneli (`F12`), temalar, doğrulama |

→ [Widget galerisi](docs/widget-gallery.md) · [Widget referansı](docs/tr/widgets-reference.md)

---

## Örnekler

| Örnek | Ne gösteriyor |
| :--- | :--- |
| [`demo`](examples/demo) | Tanıtım demosu: ASCII, Braille ve yarım blokla çizilmiş 3D bir limon |
| [`xray`](examples/xray) | Röntgen altında bir gece şehri: diff'in gönderdiği her hücre parlar, ölçülen baytlar tam yeniden çizimle karşılaştırılır (kayıt için `-film`) |
| [`showcase`](examples/showcase) | Sekmeler, formlar, matrix yağmuru, 3D, komut paleti, DevTools (`F12`) |
| [`3d_viewer`](examples/3d_viewer) | Gölgelendirme ve yörünge kontrollü OBJ/STL/PLY görüntüleyici (`-fps 240`) |
| [`dashboard`](examples/dashboard) | Canlı CPU ve bellek sparkline'ları, süreç tablosu, akan loglar |
| [`table_virtual`](examples/table_virtual) | Bir milyon satırlık tablo |
| [`agent_checklist`](examples/agent_checklist) | Bir AI agent'ın kullanması için yazılmış ve `uitest` ile test edilen uygulama |
| [`todo`](examples/todo) | Etiketli, filtreli ve bulanık aramalı bildirimsel todo uygulaması |
| [`counter`](examples/counter) | En küçük bildirimsel uygulama |
| [`composable`](examples/composable) | `VStack`, `HStack`, `Border`, `Flex` ile düzen kurma |
| [`forms`](examples/forms) · [`layer_demo`](examples/layer_demo) · [`treeview`](examples/treeview) · [`charts`](examples/charts) | Girdiler, modallar, dosya ağacı, grafikler |
| [`ssh_server`](examples/ssh_server) · [`wasm`](examples/wasm) | SSH üzerinden sunma, tarayıcıda çalıştırma |

Herhangi birini `go run ./examples/<ad>` ile çalıştırabilirsin. Repoyu klonlamadan:
`go run github.com/thebanri/limoni/examples/3d_viewer@latest`.
Tüm örnekler: [docs/tr/examples.md](docs/tr/examples.md).
[Oyunlar](#bir-de-oyunlar) ve tam uygulamalar [`apps/`](apps) altında, her biri ayrı bir modül.

---

## Dokümantasyon

| | |
| :--- | :--- |
| [Başlangıç](docs/tr/getting-started.md) | Kurulum, ilk uygulama, iki uygulama modeli |
| [Mimari](docs/tr/architecture.md) | Düz hücre ızgarası, diff ve çizim yolunun neden bellek tahsis etmediği |
| [Düzen](docs/tr/layout-guide.md) · [Widget'lar](docs/tr/widgets-reference.md) · [Çekirdek API](docs/tr/core-api.md) | Referans |
| [Semantik otomasyon](docs/tr/automation.md) | Otomasyon soketi, `limoni-mcp`, `uitest` ve güvenlik modeli |
| [Oturum kaydı](docs/tr/session-recording.md) | Oturumları kaydedip regresyon testi olarak oynatma |
| [Grafik](docs/tr/graphics-and-canvas.md) · [Animasyon](docs/animation-and-physics.md) · [Erişilebilirlik](docs/accessibility-and-theming.md) | Özellik rehberleri |
| [Sürücüler ve platformlar](docs/drivers-and-platforms.md) | Unix, Windows, WebAssembly, SSH |
| [Karşılaştırma](docs/tr/comparison.md) | Bubble Tea v1/v2, Lip Gloss ve Ratatui ile, çekinceleriyle birlikte |
| [Benchmark'lar](docs/tr/benchmarks.md) | Ölçülen tüm sayılar ve nasıl yeniden üretileceği |
| [Görsel SSS](docs/tr/faq.md) | İnce boşluklar, önerilen terminaller, emoji |
| [Kararlılık](docs/tr/stability.md) · [Değişiklik günlüğü](CHANGELOG.md) | 1.0'dan önce neler değişebilir |

Türkçe dokümanların tamamı: [docs/tr](docs/tr/README.md).

---

## Durum

Limoni henüz **1.0 öncesi**. Yama sürümleri API'yi bozmaz. Minor sürümler bozabilir;
her kırılma [değişiklik günlüğünde](CHANGELOG.md) listelenir. Çekirdek render motoru,
düzen sistemi ve widget'lar oturmak üzere. Otomasyon, `uitest` ve oturum paketleri
ise yeni ve deneysel. v1.0'dan önce nelerin tamamlanması gerektiği
[docs/tr/stability.md](docs/tr/stability.md) sayfasında.

## Topluluk ve katkı

- **Sorular ve fikirler:** [GitHub Discussions](https://github.com/thebanri/limoni/discussions)
- **Hatalar:** [issue aç](https://github.com/thebanri/limoni/issues/new/choose). Şablon terminal emülatörünü soruyor, çünkü görsel hataların çoğu ona bağlı.
- **İlk katkı:** [`good first issue`](https://github.com/thebanri/limoni/labels/good%20first%20issue) etiketli issue'lar tek bir dosyayla sınırlı ve değişikliğin nasıl doğrulanacağını anlatıyor. [CONTRIBUTING.md](CONTRIBUTING.md) ile başla.
- **Bir şey mi yaptın?** [AWESOME.md](AWESOME.md) listesine ekle.
- **Beğendin mi?** Bir ⭐ başkalarının bulmasına yardım eder; istersen [bir kahve ısmarlayabilirsin](https://buymeacoffee.com/thebanri).

Geliştirme sırasında iskelet kod, testler ve doküman taslakları için AI asistanları
(Claude, Gemini) kullanıldı. Mimariyi yazar tasarladı, profilledi ve ölçtü.
Benchmark düzeneği de iddiaları, ister insandan ister araçtan gelsin, doğrulamak
için var.

[Güvenlik politikası](SECURITY.md) · [Davranış Kuralları](CODE_OF_CONDUCT.md) · Apache Lisansı 2.0
