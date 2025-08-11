package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

func main() {
	// URL для отладки
	url := "https://www.fastdeliverycarparts.com/katalogs/?cat=9000000423"
	
	fmt.Printf("🔍 Получаем HTML структуру сайта: %s\n", url)
	
	// Создаем контекст для chromedp
	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()
	
	ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	
	var renderedHTML string
	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.Sleep(5*time.Second), // Ждем загрузки JS
		chromedp.OuterHTML("html", &renderedHTML),
	)
	
	if err != nil {
		log.Fatalf("Ошибка получения HTML: %v", err)
	}
	
	fmt.Println("✅ HTML получен успешно")
	
	// Сохраняем HTML в файл для анализа
	err = os.WriteFile("debug_page.html", []byte(renderedHTML), 0644)
	if err != nil {
		log.Fatalf("Ошибка сохранения HTML: %v", err)
	}
	
	fmt.Println("💾 HTML сохранен в debug_page.html")
	
	// Ищем возможные селекторы товаров
	fmt.Println("\n🔍 Анализ возможных селекторов товаров:")
	
	patterns := []string{
		`class="[^"]*product[^"]*"`,
		`class="[^"]*item[^"]*"`,
		`class="[^"]*card[^"]*"`,
		`<div[^>]*product[^>]*>`,
		`<article[^>]*>`,
		`data-product`,
		`product-`,
		`item-`,
		`card-`,
	}
	
	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		matches := re.FindAllString(renderedHTML, 10) // Первые 10 совпадений
		
		if len(matches) > 0 {
			fmt.Printf("\n📋 Найдены элементы по шаблону '%s':\n", pattern)
			for i, match := range matches {
				if i >= 5 { // Показываем только первые 5
					break
				}
				fmt.Printf("  %d. %s\n", i+1, match)
			}
		}
	}
	
	// Ищем ценовые элементы
	fmt.Println("\n💰 Поиск ценовых элементов:")
	pricePatterns := []string{
		`class="[^"]*price[^"]*"`,
		`€`,
		`EUR`,
		`\$`,
		`\d+[,\.]\d+`,
	}
	
	for _, pattern := range pricePatterns {
		re := regexp.MustCompile(pattern)
		matches := re.FindAllString(renderedHTML, 5)
		
		if len(matches) > 0 {
			fmt.Printf("\n💲 Найдены элементы по шаблону '%s':\n", pattern)
			for i, match := range matches {
				fmt.Printf("  %d. %s\n", i+1, match)
			}
		}
	}
	
	// Проверяем наличие JavaScript-генерируемого контента
	if strings.Contains(renderedHTML, "React") {
		fmt.Println("\n⚛️  Обнаружен React - сайт использует SPA")
	}
	if strings.Contains(renderedHTML, "Vue") {
		fmt.Println("\n🖖 Обнаружен Vue.js - сайт использует SPA")
	}
	if strings.Contains(renderedHTML, "Angular") {
		fmt.Println("\n🅰️  Обнаружен Angular - сайт использует SPA")
	}
	
	// Ищем AJAX/API вызовы
	if strings.Contains(renderedHTML, "api/") || strings.Contains(renderedHTML, "/api") {
		fmt.Println("\n🌐 Возможно используются API вызовы для загрузки данных")
	}
	
	fmt.Printf("\n📊 Размер HTML: %d символов\n", len(renderedHTML))
	fmt.Println("✅ Анализ завершен. Проверьте файл debug_page.html для детального изучения")
}
