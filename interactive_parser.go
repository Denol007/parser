package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/gocolly/colly/v2"
	"github.com/gocolly/colly/v2/debug"
	"github.com/tealeg/xlsx/v3"
)

// Product определяет структуру для хранения информации о товаре
type Product struct {
	ID           int     `json:"id"`
	SKU          string  `json:"sku"`
	Name         string  `json:"name"`
	Brand        string  `json:"brand"`
	Category     string  `json:"category"`
	SubCategory  string  `json:"sub_category"`
	Description  string  `json:"description"`
	Price        string  `json:"price"`
	PriceFloat   float64 `json:"price_float"`
	OldPrice     string  `json:"old_price"`
	OldPriceFloat float64 `json:"old_price_float"`
	Currency     string  `json:"currency"`
	Discount     string  `json:"discount"`
	ImageURL     string  `json:"image_url"`
	ImageUrls    []string `json:"image_urls"`
	ProductURL   string  `json:"product_url"`
	Availability string  `json:"availability"`
	InStock      bool    `json:"in_stock"`
	Rating       string  `json:"rating"`
	ReviewCount  string  `json:"review_count"`
	Manufacturer string  `json:"manufacturer"`
	Model        string  `json:"model"`
	Year         string  `json:"year"`
	PartNumber   string  `json:"part_number"`
	Weight       string  `json:"weight"`
	Dimensions   string  `json:"dimensions"`
	Material     string  `json:"material"`
	Color        string  `json:"color"`
	Warranty     string  `json:"warranty"`
	ShippingInfo string  `json:"shipping_info"`
	Features     []string `json:"features"`
	Specifications map[string]string `json:"specifications"`
	Tags         []string `json:"tags"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ParserConfig содержит настройки парсера
type ParserConfig struct {
	MaxPages         int
	DelayBetween     time.Duration
	MaxConcurrent    int
	UseHeadless      bool
	SaveInterval     int
	TimeoutSeconds   int
	RetryAttempts    int
	RetryDelay       time.Duration
	UserAgent        string
	EnableDeepScrape bool
	SaveProgress     bool
	OutputFile       string
	Categories       []string
}

// CarPartsParser - основной класс парсера
type CarPartsParser struct {
	config      ParserConfig
	products    []Product
	mutex       sync.Mutex
	collector   *colly.Collector
	categories  map[string]string
	processed   map[string]bool
	totalFound  int
	currentPage int
	errors      []string
	startTime   time.Time
}

// NewCarPartsParser создает новый экземпляр парсера
func NewCarPartsParser(config ParserConfig) *CarPartsParser {
	parser := &CarPartsParser{
		config:     config,
		products:   make([]Product, 0),
		categories: make(map[string]string),
		processed:  make(map[string]bool),
		errors:     make([]string, 0),
		startTime:  time.Now(),
	}
	
	parser.setupCollector()
	return parser
}

// setupCollector настраивает colly коллектор
func (p *CarPartsParser) setupCollector() {
	c := colly.NewCollector(
		colly.Debugger(&debug.LogDebugger{}),
		colly.UserAgent(p.config.UserAgent),
	)
	
	c.Limit(&colly.LimitRule{
		DomainGlob:  "*",
		Parallelism: p.config.MaxConcurrent,
		Delay:       p.config.DelayBetween,
	})
	
	c.SetRequestTimeout(time.Duration(p.config.TimeoutSeconds) * time.Second)
	p.collector = c
}

// parsePrice извлекает и конвертирует цену
func parsePrice(priceStr string) float64 {
	if priceStr == "" {
		return 0.0
	}
	
	re := regexp.MustCompile(`[^\d.,]`)
	cleanPrice := re.ReplaceAllString(priceStr, "")
	cleanPrice = strings.ReplaceAll(cleanPrice, ",", ".")
	
	price, err := strconv.ParseFloat(cleanPrice, 64)
	if err != nil {
		return 0.0
	}
	
	return price
}

// extractProductInfo извлекает информацию о товаре
func (p *CarPartsParser) extractProductInfo(e *colly.HTMLElement) Product {
	product := Product{
		ID:        len(p.products) + 1,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Currency:  "EUR",
	}
	
	product.SKU = e.Attr("data-item_id")
	product.Brand = e.Attr("data-item_brand")
	product.Model = e.Attr("data-item_model")
	product.Name = e.Attr("data-item_name")
	product.Category = e.Attr("data-item_category")
	
	product.Name = strings.ReplaceAll(product.Name, "&gt;", ">")
	product.Name = strings.ReplaceAll(product.Name, "&lt;", "<")
	product.Name = strings.ReplaceAll(product.Name, "&amp;", "&")
	
	priceText := strings.TrimSpace(e.ChildText(".price, .product-price, .item-price"))
	product.Price = priceText
	product.PriceFloat = parsePrice(priceText)
	
	if product.PriceFloat == 0 {
		re := regexp.MustCompile(`(\d+[,\.]\d+)\s*EUR?`)
		matches := re.FindStringSubmatch(e.Text)
		if len(matches) > 1 {
			product.Price = matches[1] + " EUR"
			product.PriceFloat = parsePrice(matches[1])
		}
	}
	
	productURL := e.ChildAttr("a, .product-link", "href")
	if productURL != "" {
		product.ProductURL = e.Request.AbsoluteURL(productURL)
	}
	
	imgSrc := e.ChildAttr("img, .product-image img, .img-holder img", "src")
	if imgSrc == "" {
		imgSrc = e.ChildAttr("img, .product-image img, .img-holder img", "data-src")
	}
	if imgSrc != "" {
		product.ImageURL = e.Request.AbsoluteURL(imgSrc)
		product.ImageUrls = append(product.ImageUrls, product.ImageURL)
	}
	
	if product.PriceFloat > 0 {
		product.InStock = true
		product.Availability = "В наличии"
	} else {
		product.InStock = false
		product.Availability = "Нет в наличии"
	}
	
	yearRe := regexp.MustCompile(`(\d{4})-?(\d{4})?`)
	if matches := yearRe.FindStringSubmatch(product.Name); len(matches) > 1 {
		if len(matches) > 2 && matches[2] != "" {
			product.Year = matches[1] + "-" + matches[2]
		} else {
			product.Year = matches[1]
		}
	}
	
	return product
}

// saveToXLSX сохраняет продукты в Excel файл
func (p *CarPartsParser) saveToXLSX() error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	
	if len(p.products) == 0 {
		fmt.Println("⚠️  Нет товаров для сохранения")
		return nil
	}
	
	fmt.Printf("💾 Сохранение %d товаров в XLSX...\n", len(p.products))
	
	file := xlsx.NewFile()
	sheet, err := file.AddSheet("Автозапчасти")
	if err != nil {
		return fmt.Errorf("ошибка создания листа: %v", err)
	}
	
	headers := []string{
		"ID", "Артикул", "Название", "Бренд", "Категория", "Модель",
		"Цена", "Цена (EUR)", "Валюта", "URL изображения", 
		"URL товара", "Наличие", "В наличии", "Год", "Дата добавления",
	}
	
	fmt.Printf("📝 Создание заголовков: %v\n", headers)
	
	headerRow := sheet.AddRow()
	for i, header := range headers {
		cell := headerRow.AddCell()
		cell.Value = header
		
		// Применяем стили к заголовкам
		style := cell.GetStyle()
		style.Font.Bold = true
		style.Fill.PatternType = "solid"
		style.Fill.FgColor = "4CAF50"
		style.Font.Color = "FFFFFF"
		style.Border.Left = "thin"
		style.Border.Right = "thin"
		style.Border.Top = "thin"
		style.Border.Bottom = "thin"
		style.Alignment.Horizontal = "center"
		style.Alignment.Vertical = "center"
		cell.SetStyle(style)
		
		fmt.Printf("  ✅ Заголовок %d: %s\n", i+1, header)
	}
	
	fmt.Println("📊 Добавление данных товаров...")
	
	for rowIndex, product := range p.products {
		row := sheet.AddRow()
		
		cells := []*xlsx.Cell{
			row.AddCell(), row.AddCell(), row.AddCell(), row.AddCell(), row.AddCell(),
			row.AddCell(), row.AddCell(), row.AddCell(), row.AddCell(), row.AddCell(),
			row.AddCell(), row.AddCell(), row.AddCell(), row.AddCell(), row.AddCell(),
		}
		
		cells[0].SetInt(product.ID)
		cells[1].Value = product.SKU
		cells[2].Value = product.Name
		cells[3].Value = product.Brand
		cells[4].Value = product.Category
		cells[5].Value = product.Model
		cells[6].Value = product.Price
		cells[7].SetFloat(product.PriceFloat)
		cells[8].Value = product.Currency
		cells[9].Value = product.ImageURL
		cells[10].Value = product.ProductURL
		cells[11].Value = product.Availability
		cells[12].SetBool(product.InStock)
		cells[13].Value = product.Year
		cells[14].Value = product.CreatedAt.Format("2006-01-02 15:04:05")
		
		// Применяем стили к данным
		for _, cell := range cells {
			style := cell.GetStyle()
			style.Border.Left = "thin"
			style.Border.Right = "thin"
			style.Border.Top = "thin"
			style.Border.Bottom = "thin"
			style.Alignment.Vertical = "center"
			cell.SetStyle(style)
		}
		
		if (rowIndex+1)%10 == 0 {
			fmt.Printf("  📝 Обработано строк: %d/%d\n", rowIndex+1, len(p.products))
		}
	}
	
	fmt.Println("📐 Настройка ширины колонок...")
	columnWidths := []float64{5, 15, 40, 15, 20, 15, 12, 12, 8, 25, 35, 15, 10, 10, 20}
	for i, width := range columnWidths {
		if i < len(headers) {
			sheet.SetColWidth(i+1, i+1, width)
			fmt.Printf("  📏 Колонка %d (%s): ширина %.0f\n", i+1, headers[i], width)
		}
	}
	
	fmt.Printf("💾 Сохранение файла: %s\n", p.config.OutputFile)
	err = file.Save(p.config.OutputFile)
	if err != nil {
		return fmt.Errorf("ошибка сохранения файла: %v", err)
	}
	
	fmt.Printf("✅ Файл успешно сохранен: %s\n", p.config.OutputFile)
	return nil
}

// saveProgress сохраняет прогресс
func (p *CarPartsParser) saveProgress() error {
	if !p.config.SaveProgress {
		return nil
	}
	
	progressData := map[string]interface{}{
		"total_found":   p.totalFound,
		"current_page":  p.currentPage,
		"products_count": len(p.products),
		"errors":        p.errors,
		"start_time":    p.startTime,
		"last_update":   time.Now(),
		"categories":    p.config.Categories,
	}
	
	data, err := json.MarshalIndent(progressData, "", "  ")
	if err != nil {
		return err
	}
	
	return os.WriteFile("parser_progress.json", data, 0644)
}

// logError добавляет ошибку в лог
func (p *CarPartsParser) logError(err string) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	
	p.errors = append(p.errors, fmt.Sprintf("%s: %s", time.Now().Format("15:04:05"), err))
	log.Printf("ОШИБКА: %s", err)
}

// printStatistics выводит статистику парсинга
func (p *CarPartsParser) printStatistics() {
	duration := time.Since(p.startTime)
	
	fmt.Printf("\n" + strings.Repeat("=", 60) + "\n")
	fmt.Printf("📊 СТАТИСТИКА ПАРСИНГА АВТОЗАПЧАСТЕЙ\n")
	fmt.Printf(strings.Repeat("=", 60) + "\n")
	fmt.Printf("⏱️  Время работы: %v\n", duration)
	fmt.Printf("🔍 Найдено товаров: %d\n", len(p.products))
	fmt.Printf("📄 Обработано категорий: %d\n", len(p.config.Categories))
	fmt.Printf("❌ Ошибок: %d\n", len(p.errors))
	
	if len(p.products) > 0 {
		fmt.Printf("⚡ Скорость: %.2f товаров/мин\n", float64(len(p.products))/duration.Minutes())
		
		brandCount := make(map[string]int)
		for _, prod := range p.products {
			if prod.Brand != "" {
				brandCount[prod.Brand]++
			}
		}
		
		fmt.Printf("🏷️  Уникальных брендов: %d\n", len(brandCount))
		
		var totalPrice, minPrice, maxPrice float64
		minPrice = math.Inf(1)
		maxPrice = 0
		priceCount := 0
		
		for _, prod := range p.products {
			if prod.PriceFloat > 0 {
				totalPrice += prod.PriceFloat
				priceCount++
				if prod.PriceFloat < minPrice {
					minPrice = prod.PriceFloat
				}
				if prod.PriceFloat > maxPrice {
					maxPrice = prod.PriceFloat
				}
			}
		}
		
		if priceCount > 0 {
			fmt.Printf("💰 Средняя цена: %.2f EUR\n", totalPrice/float64(priceCount))
			fmt.Printf("💰 Мин. цена: %.2f EUR\n", minPrice)
			fmt.Printf("💰 Макс. цена: %.2f EUR\n", maxPrice)
		}
		
		inStockCount := 0
		for _, prod := range p.products {
			if prod.InStock {
				inStockCount++
			}
		}
		fmt.Printf("✅ В наличии: %d (%.1f%%)\n", inStockCount, float64(inStockCount)/float64(len(p.products))*100)
	}
	
	fmt.Printf(strings.Repeat("=", 60) + "\n")
}

// parseMultipleCategories парсит несколько категорий
func (p *CarPartsParser) parseMultipleCategories(categories []string) {
	for i, categoryURL := range categories {
		fmt.Printf("\n🔄 Обрабатываем категорию %d/%d: %s\n", i+1, len(categories), categoryURL)
		p.parseCategory(categoryURL)
		
		if i < len(categories)-1 {
			fmt.Printf("⏳ Пауза %v между категориями...\n", p.config.DelayBetween*2)
			time.Sleep(p.config.DelayBetween * 2)
		}
	}
}

// parseCategory парсит одну категорию
func (p *CarPartsParser) parseCategory(categoryURL string) {
	for attempt := 1; attempt <= p.config.RetryAttempts; attempt++ {
		fmt.Printf("🔄 Попытка #%d из %d\n", attempt, p.config.RetryAttempts)
		
		if p.parseWithHeadlessBrowser(categoryURL) {
			break
		}
		
		if attempt < p.config.RetryAttempts {
			fmt.Printf("⏳ Ожидание %v перед повторной попыткой...\n", p.config.RetryDelay)
			time.Sleep(p.config.RetryDelay)
		}
	}
}

// parseWithHeadlessBrowser парсит с помощью headless браузера
func (p *CarPartsParser) parseWithHeadlessBrowser(url string) bool {
	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()
	
	ctx, cancel = context.WithTimeout(ctx, time.Duration(p.config.TimeoutSeconds)*time.Second)
	defer cancel()
	
	var renderedHTML string
	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.Sleep(5*time.Second),
		chromedp.WaitVisible(`.item[data-item_id], .product.grid-view`, chromedp.ByQuery),
		chromedp.OuterHTML("html", &renderedHTML),
	)
	
	if err != nil {
		p.logError(fmt.Sprintf("Ошибка chromedp для %s: %v", url, err))
		return false
	}
	
	fmt.Println("✅ HTML успешно получен через headless браузер")
	
	err = p.collector.Request("GET", url, strings.NewReader(renderedHTML), nil, nil)
	if err != nil {
		p.logError(fmt.Sprintf("Ошибка парсинга HTML: %v", err))
		return false
	}
	
	return true
}

// setupHandlers настраивает обработчики событий
func setupHandlers(parser *CarPartsParser, config ParserConfig) {
	parser.collector.OnHTML(".span.item, .item[data-item_id]", func(e *colly.HTMLElement) {
		product := parser.extractProductInfo(e)
		
		if parser.processed[product.ProductURL] {
			return
		}
		parser.processed[product.ProductURL] = true
		
		parser.mutex.Lock()
		parser.products = append(parser.products, product)
		count := len(parser.products)
		parser.mutex.Unlock()
		
		statusEmoji := "✅"
		if !product.InStock {
			statusEmoji = "⚠️"
		}
		
		fmt.Printf("%s Товар #%d: %s (%.2f EUR)\n", statusEmoji, count, 
			product.Name[:min(50, len(product.Name))], product.PriceFloat)
		
		if count%config.SaveInterval == 0 {
			fmt.Printf("💾 Сохранение прогресса... (%d товаров)\n", count)
			if err := parser.saveToXLSX(); err != nil {
				parser.logError(fmt.Sprintf("Ошибка сохранения XLSX: %v", err))
			}
			parser.saveProgress()
		}
	})
	
	parser.collector.OnError(func(r *colly.Response, err error) {
		parser.logError(fmt.Sprintf("Ошибка запроса %s: %v", r.Request.URL, err))
	})
	
	parser.collector.OnRequest(func(r *colly.Request) {
		fmt.Printf("🌐 Запрос: %s\n", r.URL.String())
	})
}

// min возвращает минимальное из двух чисел
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Список популярных категорий автозапчастей
var popularCategories = []string{
	"https://www.fastdeliverycarparts.com/katalogs/?cat=9000000423", // Кузовные детали
	"https://www.fastdeliverycarparts.com/katalogs/?cat=9000000424", // Другая категория
	"https://www.fastdeliverycarparts.com/katalogs/?cat=9000000425", // Потенциальная категория
	// Добавьте больше категорий по мере необходимости
}

func main() {
	fmt.Println("🚀 СУПЕР МОЩНЫЙ ПАРСЕР АВТОЗАПЧАСТЕЙ FASTDELIVERYCARPARTS.COM")
	fmt.Println(strings.Repeat("=", 70))
	
	// Интерактивное меню
	fmt.Println("\n📋 Выберите режим работы:")
	fmt.Println("1. 🎯 Быстрый парсинг (1 категория)")
	fmt.Println("2. 🔥 Мощный парсинг (несколько категорий)")
	fmt.Println("3. 💪 Максимальный парсинг (все доступные категории)")
	fmt.Println("4. 🛠️  Кастомный парсинг (ввести свои URL)")
	
	fmt.Print("\n👉 Введите номер (1-4): ")
	
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Scan()
	choice := strings.TrimSpace(scanner.Text())
	
	switch choice {
	case "1":
		quickParsing()
	case "2":
		powerfulParsing()
	case "3":
		maximumParsing()
	case "4":
		customParsing()
	default:
		fmt.Println("❌ Неверный выбор, запускаем быстрый парсинг...")
		quickParsing()
	}
}

// quickParsing - быстрый парсинг одной категории
func quickParsing() {
	fmt.Println("\n🎯 БЫСТРЫЙ ПАРСИНГ")
	fmt.Println("Парсим основную категорию кузовных деталей...")
	
	config := ParserConfig{
		MaxPages:         10,
		DelayBetween:     2 * time.Second,
		MaxConcurrent:    2,
		UseHeadless:      true,
		SaveInterval:     15,
		TimeoutSeconds:   60,
		RetryAttempts:    2,
		RetryDelay:       5 * time.Second,
		UserAgent:        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		EnableDeepScrape: false,
		SaveProgress:     true,
		OutputFile:       fmt.Sprintf("quick_parsing_%s.xlsx", time.Now().Format("2006-01-02_15-04")),
		Categories:       []string{popularCategories[0]},
	}
	
	runParsing(config)
}

// powerfulParsing - мощный парсинг нескольких категорий
func powerfulParsing() {
	fmt.Println("\n🔥 МОЩНЫЙ ПАРСИНГ")
	fmt.Println("Парсим несколько основных категорий...")
	
	config := ParserConfig{
		MaxPages:         50,
		DelayBetween:     3 * time.Second,
		MaxConcurrent:    3,
		UseHeadless:      true,
		SaveInterval:     25,
		TimeoutSeconds:   90,
		RetryAttempts:    3,
		RetryDelay:       10 * time.Second,
		UserAgent:        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		EnableDeepScrape: true,
		SaveProgress:     true,
		OutputFile:       fmt.Sprintf("powerful_parsing_%s.xlsx", time.Now().Format("2006-01-02_15-04")),
		Categories:       popularCategories[:2], // Первые 2 категории
	}
	
	runParsing(config)
}

// maximumParsing - максимальный парсинг всех категорий
func maximumParsing() {
	fmt.Println("\n💪 МАКСИМАЛЬНЫЙ ПАРСИНГ")
	fmt.Println("Парсим ВСЕ доступные категории (может занять много времени)...")
	
	fmt.Print("⚠️  Это может занять 1-2 часа. Продолжить? (y/n): ")
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Scan()
	if strings.ToLower(strings.TrimSpace(scanner.Text())) != "y" {
		fmt.Println("❌ Парсинг отменен")
		return
	}
	
	config := ParserConfig{
		MaxPages:         200,
		DelayBetween:     4 * time.Second,
		MaxConcurrent:    2, // Консервативно для большого объема
		UseHeadless:      true,
		SaveInterval:     50,
		TimeoutSeconds:   120,
		RetryAttempts:    5,
		RetryDelay:       15 * time.Second,
		UserAgent:        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		EnableDeepScrape: true,
		SaveProgress:     true,
		OutputFile:       fmt.Sprintf("maximum_parsing_%s.xlsx", time.Now().Format("2006-01-02_15-04")),
		Categories:       popularCategories, // Все категории
	}
	
	runParsing(config)
}

// customParsing - кастомный парсинг с пользовательскими URL
func customParsing() {
	fmt.Println("\n🛠️  КАСТОМНЫЙ ПАРСИНГ")
	fmt.Println("Введите URL категорий для парсинга (по одному в строке)")
	fmt.Println("Введите пустую строку для завершения ввода")
	
	var categories []string
	scanner := bufio.NewScanner(os.Stdin)
	
	for {
		fmt.Print("URL: ")
		scanner.Scan()
		url := strings.TrimSpace(scanner.Text())
		
		if url == "" {
			break
		}
		
		if strings.Contains(url, "fastdeliverycarparts.com") {
			categories = append(categories, url)
			fmt.Printf("✅ Добавлен: %s\n", url)
		} else {
			fmt.Printf("❌ Неверный URL (должен содержать fastdeliverycarparts.com)\n")
		}
	}
	
	if len(categories) == 0 {
		fmt.Println("❌ Категории не добавлены, используем стандартную...")
		categories = []string{popularCategories[0]}
	}
	
	config := ParserConfig{
		MaxPages:         30,
		DelayBetween:     3 * time.Second,
		MaxConcurrent:    2,
		UseHeadless:      true,
		SaveInterval:     20,
		TimeoutSeconds:   90,
		RetryAttempts:    3,
		RetryDelay:       8 * time.Second,
		UserAgent:        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		EnableDeepScrape: true,
		SaveProgress:     true,
		OutputFile:       fmt.Sprintf("custom_parsing_%s.xlsx", time.Now().Format("2006-01-02_15-04")),
		Categories:       categories,
	}
	
	runParsing(config)
}

// runParsing запускает парсинг с заданной конфигурацией
func runParsing(config ParserConfig) {
	fmt.Printf("\n⚙️  Конфигурация парсинга:\n")
	fmt.Printf("   📄 Категорий: %d\n", len(config.Categories))
	fmt.Printf("   🎯 Макс. страниц: %d\n", config.MaxPages)
	fmt.Printf("   ⚡ Потоков: %d\n", config.MaxConcurrent)
	fmt.Printf("   ⏱️  Таймаут: %ds\n", config.TimeoutSeconds)
	fmt.Printf("   💾 Файл результата: %s\n", config.OutputFile)
	fmt.Printf("   🔄 Попыток: %d\n", config.RetryAttempts)
	
	parser := NewCarPartsParser(config)
	
	// Настройка обработчиков
	setupHandlers(parser, config)
	
	// Запуск парсинга
	fmt.Printf("\n🚀 Начинаем парсинг...\n")
	parser.parseMultipleCategories(config.Categories)
	
	// Финальное сохранение
	fmt.Println("\n💾 Финальное сохранение...")
	if err := parser.saveToXLSX(); err != nil {
		log.Printf("❌ Ошибка сохранения: %v", err)
	}
	
	parser.saveProgress()
	parser.printStatistics()
	
	fmt.Printf("\n🎉 ПАРСИНГ ЗАВЕРШЕН УСПЕШНО!\n")
	fmt.Printf("📊 Результаты сохранены в: %s\n", config.OutputFile)
	
	// Предложение дополнительных действий
	fmt.Println("\n💡 Рекомендации:")
	fmt.Println("   📋 Откройте Excel файл для просмотра данных")
	fmt.Println("   🔄 Для парсинга других категорий запустите программу заново")
	fmt.Println("   💾 Файл прогресса: parser_progress.json")
	
	if len(parser.products) > 100 {
		fmt.Println("   🎯 Большой объем данных! Рассмотрите фильтрацию по брендам/ценам")
	}
}
