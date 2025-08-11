#!/bin/bash

# � FastDelivery Car Parts Parser - Запуск скрипт
# Автор: Denol007
# Репозиторий: https://github.com/Denol007/parser.git

echo "� FastDelivery Car Parts Parser"
echo "================================="

# Проверка Go
if ! command -v go &> /dev/null; then
    echo "❌ Go не установлен. Установите Go 1.19+ и повторите попытку."
    exit 1
fi

echo "✅ Go найден: $(go version)"

# Проверка зависимостей
echo "📦 Проверка зависимостей..."
echo "1. 🎯 Быстрый парсинг (~20 товаров, 15 сек)"
echo "2. 🔥 Мощный парсинг (~100 товаров, 1 мин)" 
echo "3. 💪 Максимальный парсинг (много товаров, 1-2 часа)"
echo "4. 🛠️ Кастомный парсинг (свои URL)"
echo "5. 🔍 Отладка HTML структуры"
echo ""

# Проверяем наличие Go
if ! command -v go &> /dev/null; then
    echo "❌ Go не установлен. Установите Go с https://golang.org/dl/"
    exit 1
fi

echo "✅ Go найден: $(go version)"
echo ""

# Проверяем зависимости
echo "🔧 Проверка зависимостей..."
if [ ! -f "go.mod" ]; then
    echo "📦 Инициализация Go модуля..."
    go mod init car-parts-parser
fi

echo "📥 Загрузка зависимостей..."
go mod tidy

echo ""
echo "🚀 Запуск интерактивного парсера..."
echo "   (Выберите нужный режим в меню)"
echo ""

# Запуск интерактивного парсера
go run interactive_parser.go

echo ""
echo "🎉 Парсинг завершен!"
echo ""
echo "📁 Созданные файлы:"
ls -la *.xlsx 2>/dev/null | tail -3 || echo "   Нет XLSX файлов"
echo ""
echo "💡 Для просмотра результатов откройте .xlsx файл в Excel"
