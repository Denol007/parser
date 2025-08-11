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

// saveToXLSX сохраняет продукты в Excel файл
func (p *CarPartsParser) saveToXLSX() error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	
	file := xlsx.NewFile()
	sheet, err := file.AddSheet("Car Parts")
	if err != nil {
		return fmt.Errorf("ошибка создания листа: %v", err)
	}
	
	// Заголовки
	headers := []string{
		"ID", "SKU", "Название", "Бренд", "Категория", "Подкатегория",
		"Описание", "Цена", "Цена (число)", "Старая цена", "Старая цена (число)",
		"Валюта", "Скидка", "URL изображения", "URL товара", "Наличие",
		"В наличии", "Рейтинг", "Количество отзывов", "Производитель",
		"Модель", "Год", "Артикул", "Вес", "Размеры", "Материал",
		"Цвет", "Гарантия", "Доставка", "Особенности", "Теги",
		"Дата создания", "Дата обновления",
	}
	
	headerRow := sheet.AddRow()
	for _, header := range headers {
		cell := headerRow.AddCell()
		cell.Value = header
		cell.GetStyle().Font.Bold = true
		cell.GetStyle().Fill.FgColor = "CCCCCC"
	}
	
	// Данные товаров
	for _, product := range p.products {
		row := sheet.AddRow()
		cells := []*xlsx.Cell{
			row.AddCell(), // ID
			row.AddCell(), // SKU
			row.AddCell(), // Name
			row.AddCell(), // Brand
			row.AddCell(), // Category
			row.AddCell(), // SubCategory
			row.AddCell(), // Description
			row.AddCell(), // Price
			row.AddCell(), // PriceFloat
			row.AddCell(), // OldPrice
			row.AddCell(), // OldPriceFloat
			row.AddCell(), // Currency
			row.AddCell(), // Discount
			row.AddCell(), // ImageURL
			row.AddCell(), // ProductURL
			row.AddCell(), // Availability
			row.AddCell(), // InStock
			row.AddCell(), // Rating
			row.AddCell(), // ReviewCount
			row.AddCell(), // Manufacturer
			row.AddCell(), // Model
			row.AddCell(), // Year
			row.AddCell(), // PartNumber
			row.AddCell(), // Weight
			row.AddCell(), // Dimensions
			row.AddCell(), // Material
			row.AddCell(), // Color
			row.AddCell(), // Warranty
			row.AddCell(), // ShippingInfo
			row.AddCell(), // Features
			row.AddCell(), // Tags
			row.AddCell(), // CreatedAt
			row.AddCell(), // UpdatedAt
		}
		
		// Заполняем ячейки
		cells[0].SetInt(product.ID)
		cells[1].Value = product.SKU
		cells[2].Value = product.Name
		cells[3].Value = product.Brand
		cells[4].Value = product.Category
		cells[5].Value = product.SubCategory
		cells[6].Value = product.Description
		cells[7].Value = product.Price
		cells[8].SetFloat(product.PriceFloat)
		cells[9].Value = product.OldPrice
		cells[10].SetFloat(product.OldPriceFloat)
		cells[11].Value = product.Currency
		cells[12].Value = product.Discount
		cells[13].Value = product.ImageURL
		cells[14].Value = product.ProductURL
		cells[15].Value = product.Availability
		cells[16].SetBool(product.InStock)
		cells[17].Value = product.Rating
		cells[18].Value = product.ReviewCount
		cells[19].Value = product.Manufacturer
		cells[20].Value = product.Model
		cells[21].Value = product.Year
		cells[22].Value = product.PartNumber
		cells[23].Value = product.Weight
		cells[24].Value = product.Dimensions
		cells[25].Value = product.Material
		cells[26].Value = product.Color
		cells[27].Value = product.Warranty
		cells[28].Value = product.ShippingInfo
		cells[29].Value = strings.Join(product.Features, "; ")
		cells[30].Value = strings.Join(product.Tags, "; ")
		cells[31].Value = product.CreatedAt.Format("2006-01-02 15:04:05")
		cells[32].Value = product.UpdatedAt.Format("2006-01-02 15:04:05")
	}
	
	// Автоширина колонок
	for i := 0; i < len(headers); i++ {
		sheet.SetColWidth(i+1, i+1, 15) // Индексация с 1, не с 0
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
	
	fmt.Printf("\n" + strings.Repeat("=", 50) + "\n")
	fmt.Printf("СТАТИСТИКА ПАРСИНГА\n")
	fmt.Printf(strings.Repeat("=", 50) + "\n")
	fmt.Printf("Время работы: %v\n", duration)
	fmt.Printf("Найдено товаров: %d\n", len(p.products))
	fmt.Printf("Обработано страниц: %d\n", p.currentPage)
	fmt.Printf("Ошибок: %d\n", len(p.errors))
	
	if len(p.products) > 0 {
		fmt.Printf("Скорость: %.2f товаров/мин\n", float64(len(p.products))/duration.Minutes())
		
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
			fmt.Printf("Средняя цена: %.2f EUR\n", totalPrice/float64(priceCount))
			fmt.Printf("Мин. цена: %.2f EUR\n", minPrice)
			fmt.Printf("Макс. цена: %.2f EUR\n", maxPrice)
		}
	}
	
	fmt.Printf(strings.Repeat("=", 50) + "\n")
	
	if len(p.errors) > 0 {
		fmt.Printf("\nПоследние ошибки:\n")
		for i, err := range p.errors {
			if i >= 5 { // Показываем только последние 5 ошибок
				break
			}
			fmt.Printf("  - %s\n", err)
		}
	}
}

func main() {
	fmt.Println("🚀 Запуск мощного парсера автозапчастей...")
	
	// Конфигурация парсера
	config := ParserConfig{
		MaxPages:         50,  // Максимум страниц для парсинга
		DelayBetween:     2 * time.Second,
		MaxConcurrent:    3,   // Умеренная нагрузка
		UseHeadless:      true,
		SaveInterval:     10,  // Сохранять каждые 10 товаров
		TimeoutSeconds:   60,  // Увеличенный таймаут
		RetryAttempts:    3,
		RetryDelay:       5 * time.Second,
		UserAgent:        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		EnableDeepScrape: true,
		SaveProgress:     true,
		OutputFile:       "car_parts_catalog.xlsx",
	}
	
	parser := NewCarPartsParser(config)
	
	// URL для парсинга
	baseURL := "https://www.fastdeliverycarparts.com/katalogs/?cat=9000000423"
	
	fmt.Printf("🎯 Начинаем парсинг: %s\n", baseURL)
	fmt.Printf("⚙️  Настройки: макс. %d страниц, %d потоков, таймаут %ds\n", 
		config.MaxPages, config.MaxConcurrent, config.TimeoutSeconds)
	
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
		
		fmt.Printf("✅ Товар #%d: %s (%.2f EUR)\n", count, 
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
	
	// Попытка парсинга с обработкой ошибок
	for attempt := 1; attempt <= config.RetryAttempts; attempt++ {
		fmt.Printf("\n🔄 Попытка #%d из %d\n", attempt, config.RetryAttempts)
		
		// Используем headless браузер для получения отрендеренного HTML
		if config.UseHeadless {
			ctx, cancel := chromedp.NewContext(context.Background(),
				chromedp.WithLogf(log.Printf),
			)
			defer cancel()
			
			ctx, cancel = context.WithTimeout(ctx, time.Duration(config.TimeoutSeconds)*time.Second)
			defer cancel()
			
			var renderedHTML string
			err := chromedp.Run(ctx,
				chromedp.Navigate(baseURL),
				chromedp.Sleep(5*time.Second), // Ждем загрузки JS
				chromedp.WaitVisible(`.item[data-item_id], .product.grid-view`, chromedp.ByQuery),
				chromedp.OuterHTML("html", &renderedHTML),
			)
			
			if err != nil {
				parser.logError(fmt.Sprintf("Ошибка chromedp (попытка %d): %v", attempt, err))
				if attempt < config.RetryAttempts {
					fmt.Printf("⏳ Ожидание %v перед повторной попыткой...\n", config.RetryDelay)
					time.Sleep(config.RetryDelay)
					continue
				}
			} else {
				fmt.Println("✅ HTML успешно получен через headless браузер")
				
				// Парсим полученный HTML
				err = parser.collector.Request("GET", baseURL, strings.NewReader(renderedHTML), nil, nil)
				if err != nil {
					parser.logError(fmt.Sprintf("Ошибка парсинга HTML: %v", err))
				}
				break
			}
		} else {
			// Прямой запрос без headless браузера
			err := parser.collector.Visit(baseURL)
			if err != nil {
				parser.logError(fmt.Sprintf("Ошибка посещения (попытка %d): %v", attempt, err))
				if attempt < config.RetryAttempts {
					time.Sleep(config.RetryDelay)
					continue
				}
			} else {
				break
			}
		}
	}
	
	// Финальное сохранение
	fmt.Println("\n💾 Финальное сохранение данных...")
	if err := parser.saveToXLSX(); err != nil {
		log.Fatalf("❌ Ошибка сохранения XLSX: %v", err)
	}
	
	parser.saveProgress()
	parser.printStatistics()
	
	fmt.Printf("\n🎉 Парсинг завершен! Результаты сохранены в файл: %s\n", config.OutputFile)
	
	if len(parser.products) > 0 {
		fmt.Println("\n📋 Примеры найденных товаров:")
		for i, p := range parser.products[:min(3, len(parser.products))] {
			fmt.Printf("\n  %d. %s\n", i+1, p.Name)
			fmt.Printf("     Цена: %s (%.2f EUR)\n", p.Price, p.PriceFloat)
			fmt.Printf("     URL: %s\n", p.ProductURL)
			if p.Discount != "" {
				fmt.Printf("     Скидка: %s\n", p.Discount)
			}
		}
	}
}

// min возвращает минимальное из двух чисел
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
