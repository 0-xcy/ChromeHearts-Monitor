# Chrome Hearts Product Monitor

A Go-based monitoring tool that tracks new products and categories on the Chrome Hearts website using their sitemap. The tool sends Discord notifications when new products or categories are detected.

## Features

- **Real-time Monitoring**: Continuously monitors the Chrome Hearts sitemap for updates
- **Product Tracking**: Detects new products across all categories
- **Category Tracking**: Monitors for new product categories
- **Discord Integration**: Sends notifications via Discord webhooks
- **State Persistence**: Maintains state between runs to avoid duplicate notifications
- **Configurable**: Easy configuration via environment variables

## Prerequisites

- Go 1.21.3 or higher
- Discord server with webhook permissions
- Internet connection to access Chrome Hearts website

## Installation

1. Clone the repository:
```bash
git clone <repository-url>
cd ChromeMonitor
```

2. Install dependencies:
```bash
go mod download
```

3. Set up environment variables:
```bash
cp .env.example .env
```

4. Edit the `.env` file with your Discord webhook information (see Configuration section below)

## Configuration

Copy `.env.example` to `.env` and configure the following variables:

### Required Configuration

- `DISCORD_WEBHOOK_URL`: Your Discord webhook URL
  - Go to Discord Server Settings > Integrations > Webhooks
  - Create a new webhook and copy the URL
  - Format: `https://discord.com/api/webhooks/WEBHOOK_ID/WEBHOOK_TOKEN`

- `DISCORD_NOTIFICATION_ROLE`: Discord role to mention in notifications
  - Format: `<@&ROLE_ID>` (replace ROLE_ID with your actual role ID)
  - Optional: Can be left empty if you don't want role mentions

### Optional Configuration

- `SITEMAP_URL`: Chrome Hearts sitemap URL (default: https://www.chromehearts.com/sitemap_0.xml)
- `MONITOR_INTERVAL`: Check interval in minutes (default: 1)
- `STATE_FILE`: File to store product state (default: chrome_hearts_state.json)
- `CATEGORIES_FILE`: File to store category state (default: chrome_hearts_categories.json)

## Usage

### Development

Run the monitor directly:
```bash
go run main.go
```

### Production

Build the executable:
```bash
go build -o chromemonitor main.go
```

Run the built executable:
```bash
./chromemonitor
```

### Using PM2 (Node.js process manager)

The project includes a `package.json` file for PM2 configuration:

```bash
npm install -g pm2
pm2 start package.json
```

## How It Works

1. **Sitemap Monitoring**: The tool fetches the Chrome Hearts sitemap every minute
2. **Category Detection**: Identifies new product categories
3. **Product Detection**: For each category, fetches the product list and identifies new products
4. **State Management**: Maintains persistent state files to track known products/categories
5. **Discord Notifications**: Sends formatted notifications when new items are detected

## File Structure

```
ChromeMonitor/
├── main.go              # Main application code
├── go.mod               # Go module dependencies
├── go.sum               # Go module checksums
├── package.json         # PM2 configuration
├── .env                 # Environment variables (create from .env.example)
├── .env.example         # Environment variables template
├── README.md            # This file
└── chrome_hearts_*.json # State files (created automatically)
```

## Discord Notifications

The tool sends two types of notifications:

1. **New Categories**: When new product categories are detected
2. **New Products**: When new products are found within existing categories

Notifications include:
- Product/category names
- Direct links to the items
- Role mentions (if configured)
- Timestamp information

## State Files

The application creates two JSON files to maintain state:

- `chrome_hearts_state.json`: Tracks known products by category
- `chrome_hearts_categories.json`: Tracks known categories

These files prevent duplicate notifications and allow the tool to resume monitoring after restarts.

## Security Notes

- **Never commit your `.env` file** - it contains sensitive Discord webhook information
- The `.env.example` file is safe to commit as it contains only placeholder values
- Consider using environment variables in production deployments

## Troubleshooting

### Common Issues

1. **Discord webhook not working**:
   - Verify the webhook URL is correct
   - Check that the webhook has proper permissions
   - Ensure the webhook channel is accessible

2. **No notifications received**:
   - Check the Discord role ID is correct
   - Verify the webhook is active
   - Check application logs for errors

3. **State files corrupted**:
   - Delete the `chrome_hearts_*.json` files to reset state
   - Restart the application

### Logs

The application logs to stdout. Monitor the output for:
- Connection errors
- Discord API errors
- State file read/write errors

## Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Test thoroughly
5. Submit a pull request

## License

[Add your license information here]

## Support

For issues and questions, please create an issue in the repository.
