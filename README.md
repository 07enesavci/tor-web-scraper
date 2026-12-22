# Thor Web Scraper

[![CI](https://github.com/07enesavci/tor-web-scraper/actions/workflows/ci.yml/badge.svg)](https://github.com/07enesavci/tor-web-scraper/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/github/license/07enesavci/tor-web-scraper)](LICENSE)
[![Release](https://img.shields.io/github/v/release/07enesavci/tor-web-scraper?sort=semver)](https://github.com/07enesavci/tor-web-scraper/releases)

Tor ağı üzerinden web sitelerini otomatik olarak tarayan, ekran görüntüsü alan ve içeriklerini kaydeden Go tabanlı web scraper uygulaması.

## GitHub'tan İndirme

### Yöntem 1: Git ile İndirme (Önerilen)

1. **Git'in yüklü olduğundan emin olun:**
   ```bash
   git --version
   ```
   Eğer yüklü değilse: [Git İndir](https://git-scm.com/downloads)

2. **Projeyi klonlayın:**
   ```bash
   git clone https://github.com/07enesavci/Tor-Web-Scraper.git
   cd Tor-Web-Scraper
   ```

### Yöntem 2: ZIP Olarak İndirme

1. GitHub repository sayfasına gidin
2. Sağ üstteki yeşil **"Code"** butonuna tıklayın
3. **"Download ZIP"** seçeneğini seçin
4. ZIP dosyasını indirin ve klasöre çıkarın
5. Terminal/CMD ile klasöre gidin:
   ```bash
   cd Thor-Web-Scraper
   ```

## Kurulum

### 1. Go Kurulumu
- [Go İndirme Sayfası](https://go.dev/dl/) - Go 1.25.5 veya üzeri
- Kurulum sonrası kontrol: `go version`

### 2. Bağımlılıkları Yükleme
```bash
go mod download
```

### 3. Tor Browser Kurulumu
- [Tor Browser İndir](https://www.torproject.org/download/)
- Tor Browser'ı kurun ve başlatın
- Program çalışırken Tor Browser açık olmalı

## Kullanım

### Hazırlık
1. `targets.yaml` dosyasını düzenleyin:
   ```yaml
   http://sibervatan.onion/
   http://yildizcti.onion/
   ```
2. Tor Browser'ı başlatın

### Temel Kullanım
```bash
go run main.go
```

### Parametreler
```bash
go run main.go -input=targets.yaml -output=output -worker=3
```
- `-input`: Hedef URL dosyası (varsayılan: `targets.yaml`)
- `-output`: Çıktı klasörü (varsayılan: `output`)
- `-worker`: Eşzamanlı worker sayısı (varsayılan: 1)

### Binary Oluşturma
**Windows:**
```bash
go build -o thor-scraper.exe main.go
thor-scraper.exe -worker=3
```

**Linux/Mac:**
```bash
go build -o thor-scraper main.go
./thor-scraper -worker=3
```

## Çıktılar

Program her site için şu dosyaları oluşturur:
- `{hash}.html` - HTML kaynak kodu
- `{hash}.png` - Ekran görüntüsü
- `{hash}_links.txt` - Sayfadaki linkler
- `scan_report.json` - Tüm sonuçların raporu
- `scan_report.log` - Program logları

## Nasıl Çalışır?

1. Tor Browser bağlantısını kontrol eder
2. `targets.yaml` dosyasından URL'leri okur
3. Her URL için Chrome headless modda başlatılır
4. Tor proxy üzerinden sayfaya bağlanılır
5. Ekran görüntüsü, HTML ve linkler çıkarılır
6. Tüm veriler dosyalara kaydedilir
7. Sonuçlar JSON formatında raporlanır

## Sorun Giderme

**Tor bağlantı hatası:** Tor Browser'ın çalıştığından emin olun (port 9150)

**Zaman aşımı:** Tor ağı yavaş olabilir, bekleyin veya `PageLoadWait` değerini artırın

**Port hatası:** Tor Browser'ı yeniden başlatın

## Yapılandırma

`main.go` dosyasındaki sabitler:
```go
TorProxyAddr = "127.0.0.1:9150"  // Tor proxy adresi
PageLoadWait = 60                 // Bekleme süresi (saniye)
MaxRetries   = 2                  // Yeniden deneme sayısı
```

## Güvenlik Uyarısı

⚠️ Bu araç yalnızca yasal amaçlarla kullanılmalıdır. Kullanıcı sorumludur.
