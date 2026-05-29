package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	Database  DatabaseConfig  `mapstructure:"database"`
	Embedding EmbeddingConfig `mapstructure:"embedding"`
	LLM       LLMConfig       `mapstructure:"llm"`
	Chunk     ChunkConfig     `mapstructure:"chunk"`
	Tenant    TenantConfig    `mapstructure:"tenant"`
	Storage   StorageConfig   `mapstructure:"storage"`
	Bot       BotConfig       `mapstructure:"bot"`
}

type DatabaseConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	DBName   string `mapstructure:"dbname"`
	SSLMode  string `mapstructure:"sslmode"`
}

func (d DatabaseConfig) DSN() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=%s",
		d.User, d.Password, d.Host, d.Port, d.DBName, d.SSLMode,
	)
}

type EmbeddingConfig struct {
	Provider     string `mapstructure:"provider"` // openai / ollama / volcark
	Model        string `mapstructure:"model"`
	BaseURL      string `mapstructure:"base_url"`
	EndpointURL  string `mapstructure:"endpoint_url"`
	APIKey       string `mapstructure:"api_key"`
	Dimension    int    `mapstructure:"dimension"`
	Instructions string `mapstructure:"instructions"`
}

type LLMConfig struct {
	Provider    string  `mapstructure:"provider"` // openai / ollama
	Model       string  `mapstructure:"model"`
	BaseURL     string  `mapstructure:"base_url"`
	APIKey      string  `mapstructure:"api_key"`
	Temperature float64 `mapstructure:"temperature"`
	MaxTokens   int     `mapstructure:"max_tokens"`
}

type ChunkConfig struct {
	Size    int `mapstructure:"size"`    // 字符数
	Overlap int `mapstructure:"overlap"` // 重叠字符数
}

type TenantConfig struct {
	ID int64 `mapstructure:"id"` // 默认租户 ID
}

type StorageConfig struct {
	Enabled   bool            `mapstructure:"enabled"`
	Provider  string          `mapstructure:"provider"`
	SeaweedFS SeaweedFSConfig `mapstructure:"seaweedfs"`
}

type SeaweedFSConfig struct {
	FilerURL            string `mapstructure:"filer_url"`
	PublicURL           string `mapstructure:"public_url"`
	Root                string `mapstructure:"root"`
	Collection          string `mapstructure:"collection"`
	PerTenantCollection bool   `mapstructure:"per_tenant_collection"`
	Replication         string `mapstructure:"replication"`
	AuthToken           string `mapstructure:"auth_token"`
	Username            string `mapstructure:"username"`
	Password            string `mapstructure:"password"`
}

type BotConfig struct {
	Enabled    bool             `mapstructure:"enabled"`
	APIBaseURL string           `mapstructure:"api_base_url"`
	Token      string           `mapstructure:"token"`
	Webhook    BotWebhookConfig `mapstructure:"webhook"`
	RAG        BotRAGConfig     `mapstructure:"rag"`
	Upload     BotUploadConfig  `mapstructure:"upload"`
}

type BotWebhookConfig struct {
	ListenAddr string `mapstructure:"listen_addr"`
	Path       string `mapstructure:"path"`
	Secret     string `mapstructure:"secret"`
	URL        string `mapstructure:"url"` // AIM 回调的公网 URL，例如 https://example.com/aim/webhook
}

type BotRAGConfig struct {
	TopK int `mapstructure:"top_k"`
}

type BotUploadConfig struct {
	SessionTTLMinutes int `mapstructure:"session_ttl_minutes"`
}

func Load(configPath string) (*Config, error) {
	// 先从 .env 文件加载环境变量（已有的系统环境变量不覆盖）
	_ = loadEnvFile(".env")

	v := viper.New()

	// 所有配置来自环境变量（ECHO_ 前缀）
	v.SetEnvPrefix("ECHO")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	// 默认值
	setDefaults(v)

	// 绑定所有键到环境变量（确保 Unmarshal 正确读取）
	bindAllEnv(v)

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("解析配置失败: %w", err)
	}

	return &cfg, nil
}

// bindAllEnv 对所有已注册的配置键调用 BindEnv，解决 AutomaticEnv 与 Unmarshal 不兼容的问题。
func bindAllEnv(v *viper.Viper) {
	for _, key := range v.AllKeys() {
		_ = v.BindEnv(key)
	}
}

func setDefaults(v *viper.Viper) {
	// 数据库
	v.SetDefault("database.host", "localhost")
	v.SetDefault("database.port", 5432)
	v.SetDefault("database.user", "user")
	v.SetDefault("database.password", "password")
	v.SetDefault("database.dbname", "echo")
	v.SetDefault("database.sslmode", "disable")

	// 向量化
	v.SetDefault("embedding.provider", "openai")
	v.SetDefault("embedding.model", "text-embedding-3-small")
	v.SetDefault("embedding.base_url", "")
	v.SetDefault("embedding.endpoint_url", "")
	v.SetDefault("embedding.api_key", "")
	v.SetDefault("embedding.dimension", 1536)
	v.SetDefault("embedding.instructions", "")

	// LLM
	v.SetDefault("llm.provider", "openai")
	v.SetDefault("llm.model", "gpt-4o-mini")
	v.SetDefault("llm.base_url", "")
	v.SetDefault("llm.api_key", "")
	v.SetDefault("llm.temperature", 0.7)
	v.SetDefault("llm.max_tokens", 2048)

	// 切片
	v.SetDefault("chunk.size", 2000)
	v.SetDefault("chunk.overlap", 200)

	// 租户
	v.SetDefault("tenant.id", 1)

	// 附件存储
	v.SetDefault("storage.enabled", false)
	v.SetDefault("storage.provider", "seaweedfs")
	v.SetDefault("storage.seaweedfs.filer_url", "http://localhost:8888")
	v.SetDefault("storage.seaweedfs.public_url", "")
	v.SetDefault("storage.seaweedfs.root", "/echo")
	v.SetDefault("storage.seaweedfs.collection", "echo")
	v.SetDefault("storage.seaweedfs.per_tenant_collection", true)
	v.SetDefault("storage.seaweedfs.replication", "")
	v.SetDefault("storage.seaweedfs.auth_token", "")
	v.SetDefault("storage.seaweedfs.username", "")
	v.SetDefault("storage.seaweedfs.password", "")

	// AIM Bot
	v.SetDefault("bot.enabled", false)
	v.SetDefault("bot.api_base_url", "http://127.0.0.1:8888")
	v.SetDefault("bot.token", "")
	v.SetDefault("bot.webhook.listen_addr", ":9000")
	v.SetDefault("bot.webhook.path", "/aim/webhook")
	v.SetDefault("bot.webhook.secret", "")
	v.SetDefault("bot.webhook.url", "")
	v.SetDefault("bot.rag.top_k", 5)
	v.SetDefault("bot.upload.session_ttl_minutes", 30)
}

// loadEnvFile 解析 .env 格式文件，将键值对写入 os.Environ。
// 已有的系统环境变量不会被覆盖。
func loadEnvFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		// 跳过空行和注释
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		// 环境变量已有值时，优先保留系统环境变量（不覆盖）
		if _, exists := os.LookupEnv(key); !exists && key != "" && value != "" {
			os.Setenv(key, value)
		}
	}
	return scanner.Err()
}

// UpdateEnvValue 更新 .env 文件中指定 key 的值，不存在则追加。
func UpdateEnvValue(path, key, value string) error {
	content, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	lines := strings.Split(string(content), "\n")
	prefix := key + "="
	found := false

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, prefix) {
			lines[i] = key + "=" + value
			found = true
			break
		}
	}

	if !found {
		// 去掉末尾空白行后追加
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		lines = append(lines, key+"="+value, "")
	}

	output := strings.Join(lines, "\n")
	return os.WriteFile(path, []byte(output), 0600)
}
