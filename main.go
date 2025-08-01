package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/joho/godotenv"
)

var (
	SitemapURL        string
	MonitorInterval   time.Duration
	DiscordWebhookURL string
	StateFile         string
	CategoriesFile    string
	NotificationRole  string
)

type URLSet struct {
	XMLName xml.Name `xml:"urlset"`
	URLs    []URL    `xml:"url"`
}

type URL struct {
	Loc        string `xml:"loc"`
	LastMod    string `xml:"lastmod"`
	ChangeFreq string `xml:"changefreq"`
	Priority   string `xml:"priority"`
}

type ProductList struct {
	Context          string     `json:"@context"`
	Type             string     `json:"@type"`
	ItemListElements []ListItem `json:"itemListElement"`
}

type ListItem struct {
	Type     string `json:"@type"`
	Position int    `json:"position"`
	URL      string `json:"url"`
}

type CategoryProducts struct {
	sync.RWMutex
	Products map[string]map[string]bool
}

type AppState struct {
	sync.RWMutex
	KnownCategories map[string]bool
}

func main() {
	log.Println("Starting Chrome Hearts product monitor...")

	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: Could not load environment variables from .env file: %v", err)
	}

	SitemapURL = os.Getenv("SITEMAP_URL")
	if SitemapURL == "" {
		SitemapURL = "https://www.chromehearts.com/sitemap_0.xml"
		log.Printf("Sitemap URL not set, using default: %s", SitemapURL)
	}

	MonitorIntervalStr := os.Getenv("MONITOR_INTERVAL")
	if MonitorIntervalStr != "" {
		interval, err := strconv.Atoi(MonitorIntervalStr)
		if err == nil {
			MonitorInterval = time.Duration(interval) * time.Minute
		} else {
			log.Printf("Invalid MONITOR_INTERVAL value '%s', using default 1 minute", MonitorIntervalStr)
			MonitorInterval = 1 * time.Minute
		}
	} else {
		MonitorInterval = 1 * time.Minute
	}

	DiscordWebhookURL = os.Getenv("DISCORD_WEBHOOK_URL")
	if DiscordWebhookURL == "" {
		DiscordWebhookURL = "YOUR_DISCORD_WEBHOOK_URL"
		log.Printf("Discord webhook URL not set, using default: %s", DiscordWebhookURL)
	}

	StateFile = os.Getenv("STATE_FILE")
	if StateFile == "" {
		StateFile = "chrome_hearts_state.json"
		log.Printf("State file not set, using default: %s", StateFile)
	}

	CategoriesFile = os.Getenv("CATEGORIES_FILE")
	if CategoriesFile == "" {
		CategoriesFile = "chrome_hearts_categories.json"
		log.Printf("Categories file not set, using default: %s", CategoriesFile)
	}

	NotificationRole = os.Getenv("NOTIFICATION_ROLE")
	if NotificationRole == "" {
		NotificationRole = "<@&1344516414672863312>\n"
		log.Printf("Notification role not set, using default: %s", NotificationRole)
	}

	categoryProducts := &CategoryProducts{
		Products: make(map[string]map[string]bool),
	}

	appState := &AppState{
		KnownCategories: make(map[string]bool),
	}

	if err := loadState(categoryProducts, StateFile); err != nil {
		log.Printf("Warning: Could not load previous product state: %v", err)
	}

	if err := loadCategoryState(appState, CategoriesFile); err != nil {
		log.Printf("Warning: Could not load previous category state: %v", err)
	}

	for {
		log.Println("Checking for updates...")
		err := checkForUpdates(categoryProducts, appState)
		if err != nil {
			log.Printf("Error checking for updates: %v", err)
		}

		if err := saveState(categoryProducts, StateFile); err != nil {
			log.Printf("Warning: Failed to save product state: %v", err)
		}

		if err := saveCategoryState(appState, CategoriesFile); err != nil {
			log.Printf("Warning: Failed to save category state: %v", err)
		}

		log.Printf("Next check in %v", MonitorInterval)
		time.Sleep(MonitorInterval)
	}
}

func checkForUpdates(categoryProducts *CategoryProducts, appState *AppState) error {
	urls, err := getSitemapURLs()
	if err != nil {
		return fmt.Errorf("error getting sitemap URLs: %w", err)
	}

	newCategories := findNewCategories(appState, urls)

	for _, url := range urls {
		categoryURL := url.Loc

		if strings.Contains(categoryURL, "demandware") || categoryURL == "https://www.chromehearts.com/" {
			continue
		}

		productList, err := getProductList(categoryURL)
		if err != nil {
			log.Printf("Error fetching products for %s: %v", categoryURL, err)
			continue
		}

		if productList == nil || len(productList.ItemListElements) == 0 {
			continue
		}

		isNewCategory := false
		for _, newCategory := range newCategories {
			if newCategory.Loc == categoryURL {
				isNewCategory = true
				break
			}
		}

		newProducts := findNewProducts(categoryProducts, categoryURL, productList)

		if len(newProducts) > 0 {
			if isNewCategory {
				log.Printf("Found %d products in NEW category %s", len(newProducts), categoryURL)
				sendCategoryNotification([]URL{
					{
						Loc: categoryURL,
					},
				})
			}

			log.Printf("Found %d new products in %s", len(newProducts), categoryURL)
			sendDiscordNotification(categoryURL, newProducts)
		}
	}

	if len(newCategories) > 0 && allCategoriesEmpty(newCategories, urls) {
		sendCategoryNotification(newCategories)
	}

	return nil
}

func allCategoriesEmpty(newCategories []URL, allUrls []URL) bool {
	for _, newCategory := range newCategories {
		for _, url := range allUrls {
			if url.Loc == newCategory.Loc {
				productList, err := getProductList(url.Loc)
				if err != nil {
					log.Printf("Error checking products for %s: %v", url.Loc, err)
					continue
				}

				if productList != nil && len(productList.ItemListElements) > 0 {
					return false
				}
			}
		}
	}
	return true
}

func findNewCategories(appState *AppState, urls []URL) []URL {
	appState.Lock()
	defer appState.Unlock()

	var newCategories []URL
	for _, url := range urls {
		if strings.Contains(url.Loc, "demandware") || url.Loc == "https://www.chromehearts.com/" {
			continue
		}

		if !appState.KnownCategories[url.Loc] {
			newCategories = append(newCategories, url)
			appState.KnownCategories[url.Loc] = true
		}
	}

	return newCategories
}

func getSitemapURLs() ([]URL, error) {
	resp, err := http.Get(SitemapURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch sitemap: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read sitemap: %w", err)
	}

	var urlset URLSet
	if err := xml.Unmarshal(body, &urlset); err != nil {
		return nil, fmt.Errorf("failed to parse sitemap: %w", err)
	}

	return urlset.URLs, nil
}

func getProductList(url string) (*ProductList, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	bodyStr := string(body)
	jsonLDStart := `<script type="application/ld+json">`
	jsonLDEnd := `</script>`

	startIdx := -1
	endIdx := -1

	if startPos := strings.Index(bodyStr, jsonLDStart); startPos != -1 {
		startIdx = startPos + len(jsonLDStart)
		if endPos := strings.Index(bodyStr[startIdx:], jsonLDEnd); endPos != -1 {
			endIdx = startIdx + endPos
		}
	}

	if startIdx == -1 || endIdx == -1 {
		return nil, nil
	}

	jsonData := bodyStr[startIdx:endIdx]
	var productList ProductList
	if err := json.Unmarshal([]byte(jsonData), &productList); err != nil {
		return nil, fmt.Errorf("failed to parse product list: %w", err)
	}

	return &productList, nil
}

func findNewProducts(categoryProducts *CategoryProducts, categoryURL string, productList *ProductList) []string {
	categoryProducts.Lock()
	defer categoryProducts.Unlock()

	if _, exists := categoryProducts.Products[categoryURL]; !exists {
		categoryProducts.Products[categoryURL] = make(map[string]bool)
	}

	var newProducts []string
	for _, item := range productList.ItemListElements {
		if !categoryProducts.Products[categoryURL][item.URL] {
			newProducts = append(newProducts, item.URL)
			categoryProducts.Products[categoryURL][item.URL] = true
		}
	}

	return newProducts
}

func extractProductName(productURL string) string {
	parts := strings.Split(productURL, "/")
	return parts[4]
}

func getCategoryName(categoryURL string) string {
	parts := strings.Split(categoryURL, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if parts[i] != "" {
			categoryName := strings.ReplaceAll(parts[i], "-", " ")
			return strings.ToUpper(categoryName[:1]) + categoryName[1:]
		}
	}
	return "Unknown Category"
}

func sendCategoryNotification(newCategories []URL) {
	if DiscordWebhookURL == "YOUR_DISCORD_WEBHOOK_URL" {
		log.Println("Discord webhook URL not configured. Skipping notification.")
		return
	}

	roleMention := NotificationRole

	embed := &discordgo.MessageEmbed{
		Title:       "🔥 New Chrome Hearts Categories Detected 🔥",
		Description: fmt.Sprintf("Found %d new categories on Chrome Hearts website", len(newCategories)),
		Color:       0xFF0000,
		Fields:      []*discordgo.MessageEmbedField{},
		Timestamp:   time.Now().Format(time.RFC3339),
	}

	for i, category := range newCategories {
		categoryName := getCategoryName(category.Loc)
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:   fmt.Sprintf("New Category %d: %s", i+1, categoryName),
			Value:  category.Loc,
			Inline: false,
		})
	}

	webhookMessage := &discordgo.WebhookParams{
		Content: roleMention,
		Embeds:  []*discordgo.MessageEmbed{embed},
	}

	sendWebhook(webhookMessage)
}

func sendWebhook(webhookMessage *discordgo.WebhookParams) {
	webhookJSON, err := json.Marshal(webhookMessage)
	if err != nil {
		log.Printf("Error marshaling webhook message: %v", err)
		return
	}

	req, err := http.NewRequest("POST", DiscordWebhookURL, bytes.NewBuffer(webhookJSON))
	if err != nil {
		log.Printf("Error creating webhook request: %v", err)
		return
	}

	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("Error sending webhook: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		log.Printf("Discord webhook returned non-2xx status: %d", resp.StatusCode)
	} else {
		log.Println("Successfully sent Discord notification")
	}
}

func sendDiscordNotification(categoryURL string, newProducts []string) {
	if DiscordWebhookURL == "YOUR_DISCORD_WEBHOOK_URL" {
		log.Println("Discord webhook URL not configured. Skipping notification.")
		return
	}

	categoryName := getCategoryName(categoryURL)
	roleMention := NotificationRole

	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("New Chrome Hearts Products - %s", categoryName),
		Description: fmt.Sprintf("Found %d new products in %s category", len(newProducts), categoryName),
		Color:       0xffffff,
		Fields:      []*discordgo.MessageEmbedField{},
		Timestamp:   time.Now().Format(time.RFC3339),
	}

	for i, productURL := range newProducts {
		if i >= 10 {
			embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
				Name:  "More Products",
				Value: fmt.Sprintf("And %d more...", len(newProducts)-10),
			})
			break
		}

		productName := extractProductName(productURL)
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:   productName,
			Value:  productURL,
			Inline: false,
		})
	}

	webhookMessage := &discordgo.WebhookParams{
		Content: roleMention,
		Embeds:  []*discordgo.MessageEmbed{embed},
	}

	sendWebhook(webhookMessage)
}

func saveState(categoryProducts *CategoryProducts, filename string) error {
	categoryProducts.RLock()
	defer categoryProducts.RUnlock()

	data, err := json.Marshal(categoryProducts.Products)
	if err != nil {
		return fmt.Errorf("failed to marshal state: %w", err)
	}

	return os.WriteFile(filename, data, 0644)
}

func loadState(categoryProducts *CategoryProducts, filename string) error {
	categoryProducts.Lock()
	defer categoryProducts.Unlock()

	data, err := os.ReadFile(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to read state file: %w", err)
	}

	return json.Unmarshal(data, &categoryProducts.Products)
}

func saveCategoryState(appState *AppState, filename string) error {
	appState.RLock()
	defer appState.RUnlock()

	data, err := json.Marshal(appState.KnownCategories)
	if err != nil {
		return fmt.Errorf("failed to marshal category state: %w", err)
	}

	return os.WriteFile(filename, data, 0644)
}

func loadCategoryState(appState *AppState, filename string) error {
	appState.Lock()
	defer appState.Unlock()

	data, err := os.ReadFile(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to read category state file: %w", err)
	}

	return json.Unmarshal(data, &appState.KnownCategories)
}
