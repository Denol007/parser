package main

import (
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

// Product определяет расширенную структуру для хранения информации о товаре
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
	
	// Настройка коллектора
	parser.setupCollector()
	return parser
}

// setupCollector настраивает colly коллектор
func (p *CarPartsParser) setupCollector() {
	c := colly.NewCollector(
		colly.Debugger(&debug.LogDebugger{}),
		colly.UserAgent(p.config.UserAgent),
	)
	
	// Настройки лимитов
	c.Limit(&colly.LimitRule{
		DomainGlob:  "*",
		Parallelism: p.config.MaxConcurrent,
		Delay:       p.config.DelayBetween,
	})
	
	// Настройки таймаутов
	c.SetRequestTimeout(time.Duration(p.config.TimeoutSeconds) * time.Second)
	
	p.collector = c
}

// parsePrice извлекает и конвертирует цену
func parsePrice(priceStr string) float64 {
	if priceStr == "" {
		return 0.0
	}
	
	// Удаляем все символы кроме цифр, точек и запятых
	re := regexp.MustCompile(`[^\d.,]`)
	cleanPrice := re.ReplaceAllString(priceStr, "")
	
	// Заменяем запятую на точку
	cleanPrice = strings.ReplaceAll(cleanPrice, ",", ".")
	
	price, err := strconv.ParseFloat(cleanPrice, 64)
	if err != nil {
		return 0.0
	}
	
	return price
}

// extractProductInfo извлекает подробную информацию о товаре
func (p *CarPartsParser) extractProductInfo(e *colly.HTMLElement) Product {
	product := Product{
		ID:        len(p.products) + 1,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Currency:  "EUR", // По умолчанию для этого сайта
	}
	
	// Извлекаем данные из data-атрибутов
	product.SKU = e.Attr("data-item_id")
	product.Brand = e.Attr("data-item_brand")
	product.Model = e.Attr("data-item_model")
	product.Name = e.Attr("data-item_name")
	product.Category = e.Attr("data-item_category")
	
	// Очищаем название от HTML-экранирования
	product.Name = strings.ReplaceAll(product.Name, "&gt;", ">")
	product.Name = strings.ReplaceAll(product.Name, "&lt;", "<")
	product.Name = strings.ReplaceAll(product.Name, "&amp;", "&")
	
	// Цены из элементов внутри товара
	priceText := strings.TrimSpace(e.ChildText(".price, .product-price, .item-price"))
	product.Price = priceText
	product.PriceFloat = parsePrice(priceText)
	
	// Альтернативный поиск цен в тексте
	if product.PriceFloat == 0 {
		// Ищем паттерны цен в тексте
		re := regexp.MustCompile(`(\d+[,\.]\d+)\s*EUR?`)
		matches := re.FindStringSubmatch(e.Text)
		if len(matches) > 1 {
			product.Price = matches[1] + " EUR"
			product.PriceFloat = parsePrice(matches[1])
		}
	}
	
	// URL товара из ссылки
	productURL := e.ChildAttr("a, .product-link", "href")
	if productURL != "" {
		product.ProductURL = e.Request.AbsoluteURL(productURL)
	}
	
	// Изображение товара
	imgSrc := e.ChildAttr("img, .product-image img, .img-holder img", "src")
	if imgSrc == "" {
		imgSrc = e.ChildAttr("img, .product-image img, .img-holder img", "data-src")
	}
	if imgSrc != "" {
		product.ImageURL = e.Request.AbsoluteURL(imgSrc)
		product.ImageUrls = append(product.ImageUrls, product.ImageURL)
	}
	
	// Наличие - по умолчанию считаем в наличии если есть цена
	if product.PriceFloat > 0 {
		product.InStock = true
		product.Availability = "В наличии"
	} else {
		product.InStock = false
		product.Availability = "Нет в наличии"
	}
	
	// Дополнительная информация из текста
	fullText := strings.ToLower(e.Text)
	
	// Попытка определить год из названия
	yearRe := regexp.MustCompile(`(\d{4})-?(\d{4})?`)
	if matches := yearRe.FindStringSubmatch(product.Name); len(matches) > 1 {
		if len(matches) > 2 && matches[2] != "" {
			product.Year = matches[1] + "-" + matches[2]
		} else {
			product.Year = matches[1]
		}
	}
	
	// Ищем дополнительные характеристики в тексте
	if strings.Contains(fullText, "новый") || strings.Contains(fullText, "new") {
		product.Tags = append(product.Tags, "новый")
	}
	if strings.Contains(fullText, "оригинал") || strings.Contains(fullText, "original") {
		product.Tags = append(product.Tags, "оригинал")
	}
	
	return product
}

// saveToXLSX сохраняет продукты в Excel файл с улучшенным форматированием
func (p *CarPartsParser) saveToXLSX() error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	
	file := xlsx.NewFile()
	sheet, err := file.AddSheet("Автозапчасти")
	if err != nil {
		return fmt.Errorf("ошибка создания листа: %v", err)
	}
	
	// Заголовки
	headers := []string{
		"ID", "Артикул", "Название", "Бренд", "Категория", "Модель",
		"Описание", "Цена", "Цена (EUR)", "Валюта", "URL изображения", 
		"URL товара", "Наличие", "В наличии", "Производитель",
		"Год", "Номер детали", "Вес", "Гарантия", "Теги",
		"Дата добавления",
	}
	
	headerRow := sheet.AddRow()
	for _, header := range headers {
		cell := headerRow.AddCell()
		cell.Value = header
		cell.GetStyle().Font.Bold = true
		cell.GetStyle().Fill.FgColor = "4CAF50"
		cell.GetStyle().Font.Color = "FFFFFF"
	}
	
	// Данные товаров
	for _, product := range p.products {
		row := sheet.AddRow()
		
		// ID
		cell := row.AddCell()
		cell.SetInt(product.ID)
		
		// Артикул
		cell = row.AddCell()
		cell.Value = product.SKU
		
		// Название
		cell = row.AddCell()
		cell.Value = product.Name
		
		// Бренд
		cell = row.AddCell()
		cell.Value = product.Brand
		
		// Категория
		cell = row.AddCell()
		cell.Value = product.Category
		
		// Модель
		cell = row.AddCell()
		cell.Value = product.Model
		
		// Описание
		cell = row.AddCell()
		cell.Value = product.Description
		
		// Цена (текст)
		cell = row.AddCell()
		cell.Value = product.Price
		
		// Цена (число)
		cell = row.AddCell()
		cell.SetFloat(product.PriceFloat)
		
		// Валюта
		cell = row.AddCell()
		cell.Value = product.Currency
		
		// URL изображения
		cell = row.AddCell()
		cell.Value = product.ImageURL
		
		// URL товара
		cell = row.AddCell()
		cell.Value = product.ProductURL
		
		// Наличие
		cell = row.AddCell()
		cell.Value = product.Availability
		
		// В наличии
		cell = row.AddCell()
		cell.SetBool(product.InStock)
		
		// Производитель
		cell = row.AddCell()
		cell.Value = product.Manufacturer
		
		// Год
		cell = row.AddCell()
		cell.Value = product.Year
		
		// Номер детали
		cell = row.AddCell()
		cell.Value = product.PartNumber
		
		// Вес
		cell = row.AddCell()
		cell.Value = product.Weight
		
		// Гарантия
		cell = row.AddCell()
		cell.Value = product.Warranty
		
		// Теги
		cell = row.AddCell()
		cell.Value = strings.Join(product.Tags, "; ")
		
		// Дата добавления
		cell = row.AddCell()
		cell.Value = product.CreatedAt.Format("2006-01-02 15:04:05")
	}
	
	// Автоширина колонок
	columnWidths := []float64{5, 15, 40, 15, 20, 15, 30, 12, 12, 8, 25, 35, 15, 10, 15, 10, 15, 10, 15, 20, 20}
	for i, width := range columnWidths {
		if i < len(headers) {
			sheet.SetColWidth(i+1, i+1, width)
		}
	}
	
	return file.Save(p.config.OutputFile)
}

// saveProgress сохраняет прогресс в JSON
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
		
		// Статистика по брендам
		brandCount := make(map[string]int)
		for _, p := range p.products {
			if p.Brand != "" {
				brandCount[p.Brand]++
			}
		}
		
		fmt.Printf("🏷️  Уникальных брендов: %d\n", len(brandCount))
		if len(brandCount) > 0 {
			fmt.Printf("   Топ-3 бренда: ")
			count := 0
			for brand, cnt := range brandCount {
				if count >= 3 {
					break
				}
				fmt.Printf("%s (%d), ", brand, cnt)
				count++
			}
			fmt.Println()
		}
		
		// Статистика по ценам
		var totalPrice, minPrice, maxPrice float64
		minPrice = math.Inf(1)
		maxPrice = 0
		priceCount := 0
		
		for _, p := range p.products {
			if p.PriceFloat > 0 {
				totalPrice += p.PriceFloat
				priceCount++
				if p.PriceFloat < minPrice {
					minPrice = p.PriceFloat
				}
				if p.PriceFloat > maxPrice {
					maxPrice = p.PriceFloat
				}
			}
		}
		
		if priceCount > 0 {
			fmt.Printf("💰 Средняя цена: %.2f EUR\n", totalPrice/float64(priceCount))
			fmt.Printf("💰 Мин. цена: %.2f EUR\n", minPrice)
			fmt.Printf("💰 Макс. цена: %.2f EUR\n", maxPrice)
		}
		
		// Статистика по наличию
		inStockCount := 0
		for _, p := range p.products {
			if p.InStock {
				inStockCount++
			}
		}
		fmt.Printf("✅ В наличии: %d (%.1f%%)\n", inStockCount, float64(inStockCount)/float64(len(p.products))*100)
	}
	
	fmt.Printf(strings.Repeat("=", 60) + "\n")
	
	if len(p.errors) > 0 {
		fmt.Printf("\n⚠️  Последние ошибки:\n")
		for i, err := range p.errors {
			if i >= 5 { // Показываем только последние 5 ошибок
				break
			}
			fmt.Printf("   - %s\n", err)
		}
	}
}

// parseMultipleCategories парсит товары из нескольких категорий
func (p *CarPartsParser) parseMultipleCategories(categories []string) {
	for i, categoryURL := range categories {
		fmt.Printf("\n🔄 Обрабатываем категорию %d/%d: %s\n", i+1, len(categories), categoryURL)
		p.parseCategory(categoryURL)
		
		// Пауза между категориями
		if i < len(categories)-1 {
			fmt.Printf("⏳ Пауза %v между категориями...\n", p.config.DelayBetween*2)
			time.Sleep(p.config.DelayBetween * 2)
		}
	}
}

// parseCategory парсит товары из одной категории
func (p *CarPartsParser) parseCategory(categoryURL string) {
	for attempt := 1; attempt <= p.config.RetryAttempts; attempt++ {
		fmt.Printf("🔄 Попытка #%d из %d для %s\n", attempt, p.config.RetryAttempts, categoryURL)
		
		if p.config.UseHeadless {
			if p.parseWithHeadlessBrowser(categoryURL) {
				break
			}
		} else {
			if p.parseWithDirectRequest(categoryURL) {
				break
			}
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
	
	// Парсим полученный HTML
	err = p.collector.Request("GET", url, strings.NewReader(renderedHTML), nil, nil)
	if err != nil {
		p.logError(fmt.Sprintf("Ошибка парсинга HTML: %v", err))
		return false
	}
	
	return true
}

// parseWithDirectRequest парсит прямым запросом
func (p *CarPartsParser) parseWithDirectRequest(url string) bool {
	err := p.collector.Visit(url)
	if err != nil {
		p.logError(fmt.Sprintf("Ошибка прямого запроса к %s: %v", url, err))
		return false
	}
	return true
}

func main() {
	fmt.Println("🚀 Запуск супер мощного парсера автозапчастей FastDeliveryCarParts!")
	
	// Список категорий для парсинга
	categories := []string{
		"https://www.fastdeliverycarparts.com/katalogs/?cat=9000000423", // Основная категория
		"https://www.fastdeliverycarparts.com/katalogs/?cat=9000000424", // Другие категории (если есть)
		// Можно добавить больше категорий
	}
	
	// Конфигурация парсера
	config := ParserConfig{
		MaxPages:         100, // Максимум страниц для парсинга
		DelayBetween:     3 * time.Second, // Увеличенная задержка для стабильности
		MaxConcurrent:    2,   // Консервативная нагрузка
		UseHeadless:      true,
		SaveInterval:     25,  // Сохранять каждые 25 товаров
		TimeoutSeconds:   90,  // Увеличенный таймаут
		RetryAttempts:    3,
		RetryDelay:       10 * time.Second,
		UserAgent:        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		EnableDeepScrape: true,
		SaveProgress:     true,
		OutputFile:       fmt.Sprintf("fastdelivery_catalog_%s.xlsx", time.Now().Format("2006-01-02_15-04")),
		Categories:       categories,
	}
	
	fmt.Printf("⚙️  Настройки парсера:\n")
	fmt.Printf("   📄 Категорий для обработки: %d\n", len(categories))
	fmt.Printf("   🎯 Макс. страниц: %d\n", config.MaxPages)
	fmt.Printf("   ⚡ Потоков: %d\n", config.MaxConcurrent)
	fmt.Printf("   ⏱️  Таймаут: %ds\n", config.TimeoutSeconds)
	fmt.Printf("   💾 Файл результата: %s\n", config.OutputFile)
	
	parser := NewCarPartsParser(config)
	
	// Настройка обработчиков colly
	parser.collector.OnHTML(".span.item, .item[data-item_id]", func(e *colly.HTMLElement) {
		product := parser.extractProductInfo(e)
		
		// Пропускаем дубликаты
		if parser.processed[product.ProductURL] {
			return
		}
		parser.processed[product.ProductURL] = true
		
		parser.mutex.Lock()
		parser.products = append(parser.products, product)
		count := len(parser.products)
		parser.mutex.Unlock()
		
		// Показываем прогресс с эмодзи
		statusEmoji := "✅"
		if !product.InStock {
			statusEmoji = "⚠️"
		}
		
		fmt.Printf("%s Товар #%d: %s (%.2f EUR)\n", statusEmoji, count, 
			product.Name[:min(50, len(product.Name))], product.PriceFloat)
		
		// Периодическое сохранение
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
	
	// Запуск парсинга множественных категорий
	fmt.Printf("\n🎯 Начинаем парсинг %d категорий...\n", len(categories))
	parser.parseMultipleCategories(categories)
	
	// Финальное сохранение
	fmt.Println("\n💾 Финальное сохранение данных...")
	if err := parser.saveToXLSX(); err != nil {
		log.Fatalf("❌ Ошибка сохранения XLSX: %v", err)
	}
	
	parser.saveProgress()
	parser.printStatistics()
	
	fmt.Printf("\n🎉 Парсинг завершен! Результаты сохранены в файл: %s\n", config.OutputFile)
	
	if len(parser.products) > 0 {
		fmt.Println("\n📋 Топ-5 найденных товаров:")
		for i, p := range parser.products[:min(5, len(parser.products))] {
			statusIcon := "✅"
			if !p.InStock {
				statusIcon = "❌"
			}
			
			fmt.Printf("\n  %d. %s %s\n", i+1, statusIcon, p.Name)
			fmt.Printf("     🏷️  Бренд: %s | Модель: %s\n", p.Brand, p.Model)
			fmt.Printf("     💰 Цена: %s (%.2f EUR)\n", p.Price, p.PriceFloat)
			fmt.Printf("     🔗 URL: %s\n", p.ProductURL)
			if len(p.Tags) > 0 {
				fmt.Printf("     🏷️  Теги: %s\n", strings.Join(p.Tags, ", "))
			}
		}
		
		fmt.Printf("\n💡 Совет: Откройте файл %s в Excel для детального просмотра всех товаров!\n", config.OutputFile)
	}
}

// min возвращает минимальное из двух чисел
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
