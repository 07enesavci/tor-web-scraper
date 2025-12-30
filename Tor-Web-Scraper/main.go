package main

import (
	"bufio"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"golang.org/x/net/proxy"
)

const (
	TorProxyAddr = "127.0.0.1:9150"
	PageLoadWait = 60
	MaxRetries   = 2
)

type TorCheckResponse struct {
	IsTor bool   `json:"IsTor"`
	IP    string `json:"IP"`
}

type ScanResult struct {
	URL        string `json:"url"`
	Status     string `json:"status"`
	Title      string `json:"title"`
	Screenshot string `json:"screenshot_path"`
	HTMLPath   string `json:"html_path"`
	LinksPath  string `json:"links_path,omitempty"`
	ErrorMsg   string `json:"error_msg,omitempty"`
	Timestamp  string `json:"timestamp"`
}

var userAgents = []string{
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/119.0.0.0 Safari/537.36",
	"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/118.0.0.0 Safari/537.36",
}

func getRandomUserAgent() string {
	return userAgents[rand.Intn(len(userAgents))]
}

func getSafeFilename(url string) string {
	hash := md5.Sum([]byte(url))
	return hex.EncodeToString(hash[:])
}

func checkTorAndGetIP(logFileOnly func(string)) (bool, string) {
	logFileOnly(fmt.Sprintf("[INIT] Tor portu kontrol ediliyor: %s", TorProxyAddr))

	conn, err := net.DialTimeout("tcp", TorProxyAddr, 5*time.Second)
	if err != nil {
		logFileOnly(fmt.Sprintf("[FATAL] Port hatası: %v", err))
		return false, "Port Kapalı"
	}
	conn.Close()

	logFileOnly("[INIT] Tor üzerinden IP adresi sorgulanıyor...")
	dialer, err := proxy.SOCKS5("tcp", TorProxyAddr, nil, proxy.Direct)
	if err != nil {
		return false, "Proxy Hatası"
	}

	client := &http.Client{
		Transport: &http.Transport{Dial: dialer.Dial},
		Timeout:   45 * time.Second,
	}

	resp, err := client.Get("https://check.torproject.org/api/ip")
	if err != nil {
		logFileOnly(fmt.Sprintf("[WARNING] IP sorgulama başarısız: %v", err))
		return true, "Bilinmiyor (Timeout)"
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	logFileOnly(fmt.Sprintf("[IP CHECK RAW] %s", string(body)))

	var torResp TorCheckResponse
	if err := json.Unmarshal(body, &torResp); err == nil {
		return true, torResp.IP
	}

	return true, "IP Parse Hatası"
}
func readTargets(file string) []string {
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	var targets []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			targets = append(targets, line)
		}
	}
	return targets
}

func fullPageScreenshot(ctx context.Context, res *[]byte) error {
	var width, height int64
	if err := chromedp.Evaluate(`document.body.scrollWidth`, &width).Do(ctx); err != nil {
		return err
	}
	if err := chromedp.Evaluate(`document.body.scrollHeight`, &height).Do(ctx); err != nil {
		return err
	}
	if err := emulation.SetDeviceMetricsOverride(width, height, 1, false).Do(ctx); err != nil {
		return err
	}
	*res, _ = page.CaptureScreenshot().WithQuality(90).WithClip(&page.Viewport{
		X: 0, Y: 0, Width: float64(width), Height: float64(height), Scale: 1,
	}).Do(ctx)
	return nil
}
func processTarget(allocCtx context.Context, url string, outputDir string) ScanResult {
	result := ScanResult{URL: url, Timestamp: time.Now().Format(time.RFC3339)}
	fileBase := getSafeFilename(url)

	var err error
	for attempt := 0; attempt <= MaxRetries; attempt++ {
		ctx, cancel := chromedp.NewContext(allocCtx)
		tCtx, tCancel := context.WithTimeout(ctx, 180*time.Second)
		err = runChromeTask(tCtx, url, fileBase, outputDir, &result)
		if tCtx.Err() == context.DeadlineExceeded {
			err = fmt.Errorf("TIMEOUT")
		}
		tCancel()
		cancel()
		if err == nil {
			break
		}
		if attempt < MaxRetries {
			time.Sleep(5 * time.Second)
		}
	}

	if err != nil {
		result.Status = "FAIL"
		if result.ErrorMsg == "" {
			if strings.Contains(err.Error(), "TIMEOUT") {
				result.ErrorMsg = "TIMEOUT"
			} else {
				result.ErrorMsg = "BAĞLANTI HATASI"
			}
		}
	} else {
		result.Status = "SUCCESS"
	}
	return result
}

func runChromeTask(ctx context.Context, url, fileBase, outputDir string, result *ScanResult) error {
	var img []byte
	var html, title string
	var links []string

	err := chromedp.Run(ctx,
		emulation.SetUserAgentOverride(getRandomUserAgent()),
		chromedp.Navigate(url),
		chromedp.Sleep(PageLoadWait*time.Second),
		chromedp.Title(&title),
		chromedp.OuterHTML("html", &html),
		chromedp.Evaluate(`Array.from(document.querySelectorAll('a')).map(a => a.href)`, &links),
		chromedp.ActionFunc(func(ctx context.Context) error {
			return fullPageScreenshot(ctx, &img)
		}),
	)

	if err != nil {
		return err
	}

	htmlName := fileBase + ".html"
	imgName := fileBase + ".png"
	linksName := fileBase + "_links.txt"

	os.WriteFile(filepath.Join(outputDir, htmlName), []byte(html), 0644)
	os.WriteFile(filepath.Join(outputDir, imgName), img, 0644)

	if len(links) > 0 {
		f, _ := os.Create(filepath.Join(outputDir, linksName))
		for _, l := range links {
			if l != "" {
				f.WriteString(l + "\n")
			}
		}
		f.Close()
		result.LinksPath = filepath.Join(outputDir, linksName)
	}

	result.Title = title
	result.HTMLPath = filepath.Join(outputDir, htmlName)
	result.Screenshot = filepath.Join(outputDir, imgName)

	return nil
}

func worker(id int, jobs <-chan string, results chan<- ScanResult, wg *sync.WaitGroup, allocCtx context.Context, outDir string) {
	defer wg.Done()
	for url := range jobs {
		res := processTarget(allocCtx, url, outDir)
		results <- res
	}
}

func main() {

	inputFile := flag.String("input", "targets.yaml", "Hedeflerin olduğu dosya")
	outputDir := flag.String("output", "output", "HTML/PNG/TXT Çıktı klasörü")
	concurrency := flag.Int("worker", 1, "Aynı anda kaç site taranacak")
	flag.Parse()

	logFile, err := os.OpenFile("scan_report.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("[FATAL] Log dosyası oluşturulamadı: %v\n", err)
		os.Exit(1)
	}
	defer logFile.Close()

	logFileOnly := func(msg string) {
		timestamp := time.Now().Format("15:04:05")
		logLine := fmt.Sprintf("%s %s\n", timestamp, msg)

		if _, err := logFile.WriteString(logLine); err != nil {
			fmt.Printf("[SYSTEM ERR] Log yazılamadı: %v\n", err)
		}
		logFile.Sync()
	}

	logBoth := func(msg string) {
		fmt.Println(msg)

		timestamp := time.Now().Format("15:04:05")
		logLine := fmt.Sprintf("%s %s\n", timestamp, msg)

		logFile.WriteString(logLine)
		logFile.Sync()
	}

	success, ipInfo := checkTorAndGetIP(logFileOnly)

	if success {
		fmt.Printf("[OK] Tor Ağına Bağlanıldı. IP: %s\n", ipInfo)
		logFileOnly(fmt.Sprintf("[OK] Tor Ağına Bağlanıldı. IP: %s", ipInfo))
	} else {
		fmt.Println("[FATAL] Tor ağına bağlanılamadı! Lütfen Tor Browser'ı açın.")
		logFileOnly("[FATAL] Tor ağına bağlanılamadı! Program durduruldu.")
		logFile.Close()
		os.Exit(1)
	}

	os.MkdirAll(*outputDir, 0755)
	targets := readTargets(*inputFile)

	if len(targets) == 0 {
		logBoth("[ERROR] targets.yml dosyası boş")
		return
	}

	mode := "Tek Tek"
	if *concurrency > 1 {
		mode = fmt.Sprintf("Eşzamanlı (%d Worker)", *concurrency)
	}
	logFileOnly(fmt.Sprintf("[INFO] %d adet hedef yüklendi. Mod: %s", len(targets), mode))

	fmt.Printf("[INFO] %d adet site taranacak.\n\n", len(targets))

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("proxy-server", "socks5://"+TorProxyAddr),
		chromedp.Flag("headless", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("ignore-certificate-errors", true),
	)
	allocCtx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancel()

	jobs := make(chan string, len(targets))
	results := make(chan ScanResult, len(targets))
	var wg sync.WaitGroup

	for w := 1; w <= *concurrency; w++ {
		wg.Add(1)
		go worker(w, jobs, results, &wg, allocCtx, *outputDir)
	}

	for _, url := range targets {
		jobs <- url
	}
	close(jobs)

	go func() {
		wg.Wait()
		close(results)
	}()

	var reportData []ScanResult
	successCount := 0

	for res := range results {
		reportData = append(reportData, res)

		var logMsg string
		if res.Status == "SUCCESS" {
			logMsg = fmt.Sprintf("[INFO] Scanning: %s -> SUCCESS", res.URL)
			successCount++
		} else {
			reason := res.ErrorMsg
			logMsg = fmt.Sprintf("[ERR] Scanning: %s -> %s", res.URL, reason)
		}

		logBoth(logMsg)
	}

	jsonBytes, _ := json.MarshalIndent(reportData, "", "  ")
	os.WriteFile("scan_report.json", jsonBytes, 0644)

	fmt.Println("------------------------------------------------")
	fmt.Printf("[FINISH] Tamamlandı. Başarılı: %d / %d\n", successCount, len(targets))

	absPath, _ := filepath.Abs("scan_report.log")
	fmt.Printf("[REPORT] Detaylar şuraya kaydedildi: %s\n", absPath)

	fmt.Printf("[INFO] Görseller, linkler ve HTML dosyaları '%s' klasörüne kaydedildi.\n", *outputDir)
}
