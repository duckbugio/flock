//nolint:testpackage // intentionally whitebox to test unexported config parsing internals
package config

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name       string
		env        map[string]string
		wantErr    bool
		wantUsers  []int64
		wantLevel  slog.Level
		checkLevel bool
	}{
		{
			name: "happy path",
			env: map[string]string{
				"TELEGRAM_BOT_TOKEN":    "token",
				"TELEGRAM_BOT_USERNAME": "duckbot",
				"ALLOWED_USERS":         "1,2",
			},
			wantUsers: []int64{1, 2},
		},
		{
			name: "empty allowed users",
			env: map[string]string{
				"TELEGRAM_BOT_TOKEN":    "token",
				"TELEGRAM_BOT_USERNAME": "duckbot",
				"ALLOWED_USERS":         "",
			},
			wantUsers: nil,
		},
		{
			name: "missing telegram token still loads (validated per-binary)",
			env: map[string]string{
				"TELEGRAM_BOT_USERNAME": "duckbot",
			},
			wantUsers: nil,
		},
		{
			name: "log level mapping",
			env: map[string]string{
				"TELEGRAM_BOT_TOKEN": "token",
				"LOG_LEVEL":          "debug",
			},
			wantLevel:  slog.LevelDebug,
			checkLevel: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			cfg, err := Load()
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Load() expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() unexpected error: %v", err)
			}

			if len(tt.wantUsers) != len(cfg.AllowedUsers) {
				t.Fatalf("AllowedUsers = %v, want %v", cfg.AllowedUsers, tt.wantUsers)
			}
			for i := range tt.wantUsers {
				if cfg.AllowedUsers[i] != tt.wantUsers[i] {
					t.Fatalf("AllowedUsers = %v, want %v", cfg.AllowedUsers, tt.wantUsers)
				}
			}

			if tt.checkLevel && cfg.SlogLevel() != tt.wantLevel {
				t.Fatalf("SlogLevel() = %v, want %v", cfg.SlogLevel(), tt.wantLevel)
			}
		})
	}
}

// TestClaudeMaxTurnsEnvMatchesStructTag pins the exported knob name to the struct
// tag that actually parses it, so renaming one without the other cannot silently
// make the terminal turn-limit message point at a variable nobody reads.
func TestClaudeMaxTurnsEnvMatchesStructTag(t *testing.T) {
	field, ok := reflect.TypeOf(Config{}).FieldByName("ClaudeMaxTurns")
	if !ok {
		t.Fatal("Config has no ClaudeMaxTurns field")
	}
	if got := field.Tag.Get("env"); got != ClaudeMaxTurnsEnv {
		t.Fatalf("ClaudeMaxTurns env tag = %q, want ClaudeMaxTurnsEnv %q", got, ClaudeMaxTurnsEnv)
	}
}

func TestTeamConfigDefaults(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "token")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.PrePRCycles != "5" || cfg.PrReviewCycles != "10" || cfg.EnablePRReview != "false" {
		t.Fatalf("team-loop defaults = %q/%q/%q, want 5/10/false",
			cfg.PrePRCycles, cfg.PrReviewCycles, cfg.EnablePRReview)
	}
	if cfg.TeamTemplatePath != "/opt/duck/CLAUDE.workspace.md.tmpl" || cfg.TeamAgentsDir != "/opt/duck/agents" {
		t.Fatalf("team source defaults = %q/%q", cfg.TeamTemplatePath, cfg.TeamAgentsDir)
	}
	// The scheduler is ON by default (durable per-chat cron jobs work out of the
	// box); ENABLE_SCHEDULER=false is the explicit off switch.
	if !cfg.SchedulerEnabled() {
		t.Fatal("SchedulerEnabled default = false, want true (scheduler on by default)")
	}
	// REQUIRE_GROUP_MENTION defaults to false to match the Python adapter's
	// .env.example / mention_gate.py (answer every group message by default).
	if cfg.RequireGroupMention {
		t.Fatalf("RequireGroupMention default = true, want false (match Python)")
	}
}

func TestRequireGroupMention(t *testing.T) {
	for _, tt := range []struct {
		val  string
		want bool
	}{
		{"true", true},
		{"1", true},
		{"false", false},
		{"", false},
	} {
		t.Run(tt.val, func(t *testing.T) {
			t.Setenv("TELEGRAM_BOT_TOKEN", "token")
			t.Setenv("REQUIRE_GROUP_MENTION", tt.val)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.RequireGroupMention != tt.want {
				t.Fatalf("RequireGroupMention(%q) = %v, want %v", tt.val, cfg.RequireGroupMention, tt.want)
			}
		})
	}
}

func TestSlogLevel(t *testing.T) {
	tests := []struct {
		in   string
		want slog.Level
	}{
		{"DEBUG", slog.LevelDebug},
		{"debug", slog.LevelDebug},
		{"INFO", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"WARNING", slog.LevelWarn},
		{"ERROR", slog.LevelError},
		{"", slog.LevelInfo},
		{"nonsense", slog.LevelInfo},
	}
	for _, tt := range tests {
		c := Config{LogLevel: tt.in}
		if got := c.SlogLevel(); got != tt.want {
			t.Errorf("SlogLevel(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestClaudeTimeout(t *testing.T) {
	for _, tt := range []struct {
		secs int
		want time.Duration
	}{
		{0, 0},
		{-5, 0},
		{30, 30 * time.Second},
	} {
		c := Config{ClaudeTimeoutSeconds: tt.secs}
		if got := c.ClaudeTimeout(); got != tt.want {
			t.Errorf("ClaudeTimeout(%d) = %v, want %v", tt.secs, got, tt.want)
		}
	}
}

func TestClaudeTimeoutDefault(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "token")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if got := cfg.ClaudeTimeout(); got != 9*time.Hour {
		t.Fatalf("default ClaudeTimeout() = %v, want %v", got, 9*time.Hour)
	}
}

func TestShutdownDrain(t *testing.T) {
	for _, tt := range []struct {
		secs int
		want time.Duration
	}{
		{0, 45 * time.Second},   // non-positive falls back to the 45s default
		{-5, 45 * time.Second},  // negative also falls back
		{30, 30 * time.Second},  // in-range override honored
		{60, 60 * time.Second},  // exactly the cap passes through
		{61, 60 * time.Second},  // just over the cap clamps to 60s
		{120, 60 * time.Second}, // well over the cap clamps to 60s
	} {
		c := Config{ShutdownDrainSeconds: tt.secs}
		if got := c.ShutdownDrain(); got != tt.want {
			t.Errorf("ShutdownDrain(%d) = %v, want %v", tt.secs, got, tt.want)
		}
	}
}

func TestShutdownDrainClamped(t *testing.T) {
	for _, tt := range []struct {
		secs int
		want bool
	}{
		{0, false},  // fallback, not a clamp
		{-5, false}, // fallback, not a clamp
		{45, false}, // in range
		{60, false}, // exactly the cap is not over it
		{61, true},  // just over the cap is clamped
		{120, true}, // well over the cap is clamped
	} {
		c := Config{ShutdownDrainSeconds: tt.secs}
		if got := c.ShutdownDrainClamped(); got != tt.want {
			t.Errorf("ShutdownDrainClamped(%d) = %v, want %v", tt.secs, got, tt.want)
		}
	}
}

func TestShutdownDrainDefault(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "token")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.ShutdownDrainSeconds != 45 {
		t.Fatalf("default ShutdownDrainSeconds = %d, want 45", cfg.ShutdownDrainSeconds)
	}
	if got := cfg.ShutdownDrain(); got != 45*time.Second {
		t.Fatalf("default ShutdownDrain() = %v, want %v", got, 45*time.Second)
	}
}

func TestShutdownDrainOverride(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "token")
	t.Setenv("SHUTDOWN_DRAIN_SECONDS", "60")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if got := cfg.ShutdownDrain(); got != 60*time.Second {
		t.Fatalf("override ShutdownDrain() = %v, want %v", got, 60*time.Second)
	}
}

func TestPendingStoreFile(t *testing.T) {
	// Explicit path wins.
	c := Config{PendingStorePath: "/var/lib/duck/p.json", ApprovedDirectory: "/workspace"}
	if got := c.PendingStoreFile(); got != "/var/lib/duck/p.json" {
		t.Errorf("PendingStoreFile() = %q, want explicit path", got)
	}
	// Otherwise derive from APPROVED_DIRECTORY.
	c = Config{ApprovedDirectory: "/workspace"}
	if got := c.PendingStoreFile(); got != "/workspace/pending.json" {
		t.Errorf("PendingStoreFile() = %q, want /workspace/pending.json", got)
	}
}

func TestSessionStoreFile(t *testing.T) {
	// Explicit path wins.
	c := Config{SessionStorePath: "/var/lib/duck/s.json", ApprovedDirectory: "/workspace"}
	if got := c.SessionStoreFile(); got != "/var/lib/duck/s.json" {
		t.Errorf("SessionStoreFile() = %q, want explicit path", got)
	}
	// Otherwise derive from APPROVED_DIRECTORY.
	c = Config{ApprovedDirectory: "/workspace"}
	if got := c.SessionStoreFile(); got != "/workspace/sessions.json" {
		t.Errorf("SessionStoreFile() = %q, want /workspace/sessions.json", got)
	}
}

func TestPRReviewEnabled(t *testing.T) {
	for _, tt := range []struct {
		val  string
		want bool
	}{
		{"true", true},
		{"TRUE", true},
		{"1", true},
		{"yes", true},
		{"on", true},
		{"false", false},
		{"0", false},
		{"", false},
		{"nonsense", false},
	} {
		c := Config{EnablePRReview: tt.val}
		if got := c.PRReviewEnabled(); got != tt.want {
			t.Errorf("PRReviewEnabled(%q) = %v, want %v", tt.val, got, tt.want)
		}
	}
}

func TestGiteaPollDuration(t *testing.T) {
	for _, tt := range []struct {
		secs int
		want time.Duration
	}{
		{0, 0},
		{-1, 0},
		{10, 30 * time.Second}, // floored
		{30, 30 * time.Second},
		{90, 90 * time.Second},
	} {
		c := Config{GiteaPollInterval: tt.secs}
		if got := c.GiteaPollDuration(); got != tt.want {
			t.Errorf("GiteaPollDuration(%d) = %v, want %v", tt.secs, got, tt.want)
		}
	}
}

func TestPollerEnabled(t *testing.T) {
	base := Config{
		EnablePRReview:    "true",
		GiteaAPIURL:       "https://git.example.com/api/v1",
		GitToken:          "tok",
		GiteaPollInterval: 90,
	}
	if !base.PollerEnabled() {
		t.Errorf("PollerEnabled() = false, want true when fully configured")
	}
	for _, tt := range []struct {
		name   string
		mutate func(*Config)
	}{
		{"review off", func(c *Config) { c.EnablePRReview = "false" }},
		{"no api url", func(c *Config) { c.GiteaAPIURL = "" }},
		{"no token", func(c *Config) { c.GitToken = "" }},
		{"zero interval", func(c *Config) { c.GiteaPollInterval = 0 }},
	} {
		c := base
		tt.mutate(&c)
		if c.PollerEnabled() {
			t.Errorf("PollerEnabled() = true for %q, want false", tt.name)
		}
	}
}

func TestGitDefaults(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "token")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.GitScheme != "https" {
		t.Errorf("GitScheme default = %q, want https", cfg.GitScheme)
	}
	if cfg.GitAuthorName != "AI Team" || cfg.GitAuthorEmail != "ai@example.com" {
		t.Errorf("git author defaults = %q/%q", cfg.GitAuthorName, cfg.GitAuthorEmail)
	}
	if cfg.GiteaPollInterval != 90 {
		t.Errorf("GiteaPollInterval default = %d, want 90", cfg.GiteaPollInterval)
	}
}

func TestVoiceDefaults(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "token")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.EnableVoiceMessages {
		t.Errorf("EnableVoiceMessages default = true, want false")
	}
	if cfg.VoiceProvider != "mistral" {
		t.Errorf("VoiceProvider default = %q, want mistral", cfg.VoiceProvider)
	}
	if cfg.VoiceMistralModel != "voxtral-mini-latest" {
		t.Errorf("VoiceMistralModel default = %q, want voxtral-mini-latest", cfg.VoiceMistralModel)
	}
	if cfg.VoiceOpenAIModel != "whisper-1" {
		t.Errorf("VoiceOpenAIModel default = %q, want whisper-1", cfg.VoiceOpenAIModel)
	}
}

func TestMaxUploadBytesDefault(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "token")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.MaxUploadBytes != 20971520 {
		t.Errorf("MaxUploadBytes default = %d, want 20971520 (20 MiB)", cfg.MaxUploadBytes)
	}
}

func TestMaxOutboxDefaults(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "token")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.MaxOutboxBytes != 20971520 {
		t.Errorf("MaxOutboxBytes default = %d, want 20971520 (20 MiB)", cfg.MaxOutboxBytes)
	}
	if cfg.MaxOutboxFiles != 10 {
		t.Errorf("MaxOutboxFiles default = %d, want 10", cfg.MaxOutboxFiles)
	}
}

func TestEnableVoiceMessagesParses(t *testing.T) {
	for _, tt := range []struct {
		val  string
		want bool
	}{
		{"true", true},
		{"false", false},
	} {
		t.Run(tt.val, func(t *testing.T) {
			t.Setenv("TELEGRAM_BOT_TOKEN", "token")
			t.Setenv("ENABLE_VOICE_MESSAGES", tt.val)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.EnableVoiceMessages != tt.want {
				t.Errorf("EnableVoiceMessages(%q) = %v, want %v", tt.val, cfg.EnableVoiceMessages, tt.want)
			}
		})
	}
}

func TestIsAllowed(t *testing.T) {
	c := Config{AllowedUsers: []int64{10, 20}}
	if !c.IsAllowed(10) {
		t.Errorf("IsAllowed(10) = false, want true")
	}
	if c.IsAllowed(99) {
		t.Errorf("IsAllowed(99) = true, want false")
	}
}

func TestValidateTelegram(t *testing.T) {
	if err := (Config{TelegramBotToken: "token"}).ValidateTelegram(); err != nil {
		t.Errorf("ValidateTelegram() with token = %v, want nil", err)
	}
	if err := (Config{TelegramBotToken: "  "}).ValidateTelegram(); err == nil {
		t.Error("ValidateTelegram() with blank token = nil, want error")
	}
	if err := (Config{}).ValidateTelegram(); err == nil {
		t.Error("ValidateTelegram() with no token = nil, want error")
	}
}

func TestVKConfigParses(t *testing.T) {
	t.Setenv("VK_BOT_TOKEN", "vk-community-token")
	t.Setenv("VK_GROUP_ID", "123456")
	t.Setenv("VK_ALLOWED_USERS", "10,20,30")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.VKBotToken != "vk-community-token" {
		t.Errorf("VKBotToken = %q, want vk-community-token", cfg.VKBotToken)
	}
	if cfg.VKGroupID != 123456 {
		t.Errorf("VKGroupID = %d, want 123456", cfg.VKGroupID)
	}
	want := []int64{10, 20, 30}
	if len(cfg.VKAllowedUsers) != len(want) {
		t.Fatalf("VKAllowedUsers = %v, want %v", cfg.VKAllowedUsers, want)
	}
	for i := range want {
		if cfg.VKAllowedUsers[i] != want[i] {
			t.Fatalf("VKAllowedUsers = %v, want %v", cfg.VKAllowedUsers, want)
		}
	}
}

func TestValidateVK(t *testing.T) {
	for _, tt := range []struct {
		name    string
		cfg     Config
		wantErr error
	}{
		{"ok", Config{VKBotToken: "t", VKGroupID: 1}, nil},
		{"missing token", Config{VKGroupID: 1}, ErrMissingVKToken},
		{"blank token", Config{VKBotToken: "  ", VKGroupID: 1}, ErrMissingVKToken},
		{"missing group", Config{VKBotToken: "t"}, ErrMissingVKGroupID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.ValidateVK()
			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("ValidateVK() = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ValidateVK() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestIsVKAllowed(t *testing.T) {
	c := Config{VKAllowedUsers: []int64{10, 20}}
	if !c.IsVKAllowed(10) {
		t.Errorf("IsVKAllowed(10) = false, want true")
	}
	if c.IsVKAllowed(99) {
		t.Errorf("IsVKAllowed(99) = true, want false")
	}
	// The VK list is independent of the Telegram one.
	c = Config{AllowedUsers: []int64{5}}
	if c.IsVKAllowed(5) {
		t.Errorf("IsVKAllowed(5) = true on a Telegram-only allow-list, want false")
	}
}

func TestGuardrailDefaults(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "token")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.RateLimitRequests != 30 {
		t.Errorf("RateLimitRequests default = %d, want 30", cfg.RateLimitRequests)
	}
	if cfg.RateLimitWindowSecs != 60 {
		t.Errorf("RateLimitWindowSecs default = %d, want 60", cfg.RateLimitWindowSecs)
	}
	if cfg.ClaudeMaxCostPerUser != 1000.0 {
		t.Errorf("ClaudeMaxCostPerUser default = %v, want 1000.0", cfg.ClaudeMaxCostPerUser)
	}
}

func TestRateLimitWindow(t *testing.T) {
	for _, tt := range []struct {
		secs int
		want time.Duration
	}{
		{0, 0},
		{-5, 0},
		{60, 60 * time.Second},
	} {
		c := Config{RateLimitWindowSecs: tt.secs}
		if got := c.RateLimitWindow(); got != tt.want {
			t.Errorf("RateLimitWindow(%d) = %v, want %v", tt.secs, got, tt.want)
		}
	}
}

func TestRateLimitEnabled(t *testing.T) {
	for _, tt := range []struct {
		reqs int
		secs int
		want bool
	}{
		{30, 60, true},
		{0, 60, false},
		{30, 0, false},
		{-1, 60, false},
		{30, -1, false},
	} {
		c := Config{RateLimitRequests: tt.reqs, RateLimitWindowSecs: tt.secs}
		if got := c.RateLimitEnabled(); got != tt.want {
			t.Errorf("RateLimitEnabled(reqs=%d,secs=%d) = %v, want %v", tt.reqs, tt.secs, got, tt.want)
		}
	}
}

func TestUsingSubscription(t *testing.T) {
	for _, tt := range []struct {
		name   string
		oauth  string
		apiKey string
		want   bool
	}{
		{name: "oauth only", oauth: "tok", want: true},
		{name: "both set", oauth: "tok", apiKey: "sk-ant", want: false},
		{name: "api key only", apiKey: "sk-ant", want: false},
		{name: "neither", want: false},
		{name: "whitespace-only oauth", oauth: "   ", want: false},
		{name: "oauth + whitespace-only key", oauth: "tok", apiKey: "  ", want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := Config{ClaudeCodeOAuthToken: tt.oauth, AnthropicAPIKey: tt.apiKey}
			if got := c.UsingSubscription(); got != tt.want {
				t.Errorf("UsingSubscription(oauth=%q,apiKey=%q) = %v, want %v", tt.oauth, tt.apiKey, got, tt.want)
			}
		})
	}
}

func TestCostCapEnabled(t *testing.T) {
	for _, tt := range []struct {
		name   string
		cap    float64
		oauth  string
		apiKey string
		want   bool
	}{
		// Pure cap behaviour (no auth tokens set: conservative, cap enforced).
		{name: "positive cap", cap: 1000.0, want: true},
		{name: "zero cap", cap: 0, want: false},
		{name: "negative cap", cap: -1, want: false},
		// Subscription (OAuth-only): cap always disabled, even with a positive cap.
		{name: "subscription positive cap", cap: 1000.0, oauth: "tok", want: false},
		{name: "subscription zero cap", cap: 0, oauth: "tok", want: false},
		// API key set (real spend): cap follows the configured value.
		{name: "api key positive cap", cap: 1000.0, apiKey: "sk-ant", want: true},
		{name: "api key zero cap", cap: 0, apiKey: "sk-ant", want: false},
		// Both tokens: API key wins/bills, so NOT subscription — cap stays enforced.
		{name: "both tokens positive cap", cap: 1000.0, oauth: "tok", apiKey: "sk-ant", want: true},
		// Neither token: conservative, cap enforced.
		{name: "neither token positive cap", cap: 1000.0, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := Config{ClaudeMaxCostPerUser: tt.cap, ClaudeCodeOAuthToken: tt.oauth, AnthropicAPIKey: tt.apiKey}
			if got := c.CostCapEnabled(); got != tt.want {
				t.Errorf("CostCapEnabled(cap=%v,oauth=%q,apiKey=%q) = %v, want %v", tt.cap, tt.oauth, tt.apiKey, got, tt.want)
			}
		})
	}
}

func TestEffectiveCostCapUSD(t *testing.T) {
	// On a subscription the effective cap is 0 (disabled) regardless of the
	// configured value.
	sub := Config{ClaudeMaxCostPerUser: 1000.0, ClaudeCodeOAuthToken: "tok"}
	if got := sub.EffectiveCostCapUSD(); got != 0 {
		t.Errorf("EffectiveCostCapUSD() on subscription = %v, want 0", got)
	}
	// On an API key the effective cap equals ClaudeMaxCostPerUser.
	apiKey := Config{ClaudeMaxCostPerUser: 1000.0, AnthropicAPIKey: "sk-ant"}
	if got := apiKey.EffectiveCostCapUSD(); got != 1000.0 {
		t.Errorf("EffectiveCostCapUSD() on api key = %v, want 1000", got)
	}
	// A non-positive configured cap is 0 (disabled) even off a subscription.
	off := Config{ClaudeMaxCostPerUser: 0, AnthropicAPIKey: "sk-ant"}
	if got := off.EffectiveCostCapUSD(); got != 0 {
		t.Errorf("EffectiveCostCapUSD() with zero cap = %v, want 0", got)
	}
}

func TestCostStoreFile(t *testing.T) {
	// Explicit path wins.
	c := Config{CostStorePath: "/var/lib/duck/c.json", ApprovedDirectory: "/workspace"}
	if got := c.CostStoreFile(); got != "/var/lib/duck/c.json" {
		t.Errorf("CostStoreFile() = %q, want explicit path", got)
	}
	// Otherwise derive from APPROVED_DIRECTORY.
	c = Config{ApprovedDirectory: "/workspace"}
	if got := c.CostStoreFile(); got != "/workspace/costs.json" {
		t.Errorf("CostStoreFile() = %q, want /workspace/costs.json", got)
	}
}

func TestStarNudgeStoreFile(t *testing.T) {
	// Explicit path wins.
	c := Config{StarNudgeStorePath: "/var/lib/duck/s.json", ApprovedDirectory: "/workspace"}
	if got := c.StarNudgeStoreFile(); got != "/var/lib/duck/s.json" {
		t.Errorf("StarNudgeStoreFile() = %q, want explicit path", got)
	}
	// Otherwise derive from APPROVED_DIRECTORY.
	c = Config{ApprovedDirectory: "/workspace"}
	if got := c.StarNudgeStoreFile(); got != "/workspace/star_nudge.json" {
		t.Errorf("StarNudgeStoreFile() = %q, want /workspace/star_nudge.json", got)
	}
}

func TestStarNudgeRepoParts(t *testing.T) {
	for _, tt := range []struct {
		name      string
		repo      string
		wantOwner string
		wantRepo  string
		wantOK    bool
	}{
		{name: "valid", repo: "duckbugio/flock", wantOwner: "duckbugio", wantRepo: "flock", wantOK: true},
		{name: "trims spaces", repo: " duckbugio / flock ", wantOwner: "duckbugio", wantRepo: "flock", wantOK: true},
		{name: "empty", repo: "", wantOK: false},
		{name: "no slash", repo: "flock", wantOK: false},
		{name: "too many parts", repo: "a/b/c", wantOK: false},
		{name: "blank owner", repo: "/flock", wantOK: false},
		{name: "blank repo", repo: "duckbugio/", wantOK: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := Config{StarNudgeRepo: tt.repo}
			owner, repo, ok := c.StarNudgeRepoParts()
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && (owner != tt.wantOwner || repo != tt.wantRepo) {
				t.Errorf("parts = %q/%q, want %q/%q", owner, repo, tt.wantOwner, tt.wantRepo)
			}
		})
	}
}

func TestStarNudgeEnabled(t *testing.T) {
	base := Config{GitHost: "github.com", GitToken: "tok", StarNudgeRepo: "duckbugio/flock"}
	if !base.StarNudgeEnabled() {
		t.Errorf("StarNudgeEnabled() = false, want true when fully configured")
	}
	// Host match is case-insensitive.
	c := base
	c.GitHost = "GitHub.com"
	if !c.StarNudgeEnabled() {
		t.Errorf("StarNudgeEnabled() = false for case-variant host, want true")
	}
	for _, tt := range []struct {
		name   string
		mutate func(*Config)
	}{
		{"gitea host", func(c *Config) { c.GitHost = "git.example.com" }},
		{"empty host", func(c *Config) { c.GitHost = "" }},
		{"no token", func(c *Config) { c.GitToken = "" }},
		{"bad repo", func(c *Config) { c.StarNudgeRepo = "flock" }},
	} {
		c := base
		tt.mutate(&c)
		if c.StarNudgeEnabled() {
			t.Errorf("StarNudgeEnabled() = true for %q, want false", tt.name)
		}
	}
}

func TestAIBackendName(t *testing.T) {
	for _, tt := range []struct {
		name      string
		backend   string
		want      string
		wantKnown bool
	}{
		{name: "empty defaults claude", want: "claude", wantKnown: true},
		{name: "claude", backend: "claude", want: "claude", wantKnown: true},
		{name: "codex", backend: "codex", want: "codex", wantKnown: true},
		{name: "openai-compatible", backend: "openai-compatible", want: "openai-compatible", wantKnown: true},
		{name: "case and whitespace", backend: "  CoDeX  ", want: "codex", wantKnown: true},
		{name: "unknown falls back", backend: "llama", want: "claude", wantKnown: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := Config{AIBackend: tt.backend}
			got, known := c.AIBackendName()
			if got != tt.want || known != tt.wantKnown {
				t.Fatalf("AIBackendName(%q) = %q,%v; want %q,%v", tt.backend, got, known, tt.want, tt.wantKnown)
			}
		})
	}
}

func TestCodexConfigDefaults(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "token")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if got, ok := cfg.AIBackendName(); got != "claude" || !ok {
		t.Fatalf("AIBackendName default = %q,%v; want claude,true", got, ok)
	}
	if cfg.CodexBin != "codex" {
		t.Errorf("CodexBin default = %q, want codex", cfg.CodexBin)
	}
	if cfg.CodexModel != "gpt-5.5" {
		t.Errorf("CodexModel default = %q, want gpt-5.5", cfg.CodexModel)
	}
	if cfg.CodexHome != "/home/claude/.codex" {
		t.Errorf("CodexHome default = %q, want /home/claude/.codex", cfg.CodexHome)
	}
	if cfg.CodexAuthMode != "subscription" {
		t.Errorf("CodexAuthMode default = %q, want subscription", cfg.CodexAuthMode)
	}
	if !cfg.CodexRequireAuth {
		t.Error("CodexRequireAuth default = false, want true")
	}
	if cfg.CodexSandbox != "workspace-write" {
		t.Errorf("CodexSandbox default = %q, want workspace-write", cfg.CodexSandbox)
	}
	if cfg.CodexApprovalPolicy != "never" {
		t.Errorf("CodexApprovalPolicy default = %q, want never", cfg.CodexApprovalPolicy)
	}
}

func TestValidateCodexSubscriptionRejectsAPIKey(t *testing.T) {
	c := Config{
		AIBackend:        "codex",
		CodexAuthMode:    "subscription",
		CodexAPIKey:      "sk-test",
		CodexRequireAuth: false,
	}
	if err := c.ValidateCodex(); !errors.Is(err, ErrCodexSubscriptionWithAPIKey) {
		t.Fatalf("ValidateCodex() = %v, want ErrCodexSubscriptionWithAPIKey", err)
	}
}

func TestValidateCodexBillingRequiresExplicitAck(t *testing.T) {
	c := Config{
		AIBackend:     "codex",
		CodexAuthMode: "billing",
		CodexAPIKey:   "sk-test",
	}
	if err := c.ValidateCodex(); !errors.Is(err, ErrCodexBillingAckRequired) {
		t.Fatalf("ValidateCodex() = %v, want ErrCodexBillingAckRequired", err)
	}

	c.CodexBillingAck = true
	if err := c.ValidateCodex(); err != nil {
		t.Fatalf("ValidateCodex() with ack = %v, want nil", err)
	}
}

func TestValidateCodexBillingRequiresAPIKey(t *testing.T) {
	c := Config{
		AIBackend:        "codex",
		CodexAuthMode:    "billing",
		CodexBillingAck:  true,
		CodexRequireAuth: false,
	}
	if err := c.ValidateCodex(); !errors.Is(err, ErrCodexBillingAPIKeyRequired) {
		t.Fatalf("ValidateCodex() = %v, want ErrCodexBillingAPIKeyRequired", err)
	}
}

func TestValidateCodexSubscriptionAuthSources(t *testing.T) {
	home := t.TempDir()
	c := Config{
		AIBackend:        "codex",
		CodexAuthMode:    "subscription",
		CodexHome:        home,
		CodexRequireAuth: true,
	}
	if err := c.ValidateCodex(); !errors.Is(err, ErrCodexSubscriptionAuthRequired) {
		t.Fatalf("ValidateCodex() without auth = %v, want ErrCodexSubscriptionAuthRequired", err)
	}

	c.CodexAccessToken = "access-token"
	if err := c.ValidateCodex(); err != nil {
		t.Fatalf("ValidateCodex() with access token = %v, want nil", err)
	}

	c.CodexAccessToken = ""
	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}
	if err := c.ValidateCodex(); err != nil {
		t.Fatalf("ValidateCodex() with auth.json = %v, want nil", err)
	}
}

func TestOpenAICompatConfigDefaults(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "token")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.OpenAICompatAuthMode != "api_key" {
		t.Errorf("OpenAICompatAuthMode default = %q, want api_key", cfg.OpenAICompatAuthMode)
	}
	if cfg.OpenAICompatAPIKeyEnv != "OPENAI_COMPAT_API_KEY" {
		t.Errorf("OpenAICompatAPIKeyEnv default = %q, want OPENAI_COMPAT_API_KEY", cfg.OpenAICompatAPIKeyEnv)
	}
	if cfg.OpenAICompatTimeoutSeconds != 300 {
		t.Errorf("OpenAICompatTimeoutSeconds default = %d, want 300", cfg.OpenAICompatTimeoutSeconds)
	}
}

func TestValidateOpenAICompatRequiresBaseURLAndModel(t *testing.T) {
	c := Config{
		AIBackend:                  "openai-compatible",
		OpenAICompatAuthMode:       "api_key",
		OpenAICompatAPIKey:         "sk-test",
		OpenAICompatBillingAck:     true,
		OpenAICompatTimeoutSeconds: 300,
	}
	if err := c.ValidateOpenAICompat(); !errors.Is(err, ErrOpenAICompatBaseURLRequired) {
		t.Fatalf("ValidateOpenAICompat() = %v, want ErrOpenAICompatBaseURLRequired", err)
	}
	c.OpenAICompatBaseURL = "https://example.test/v1"
	if err := c.ValidateOpenAICompat(); !errors.Is(err, ErrOpenAICompatModelRequired) {
		t.Fatalf("ValidateOpenAICompat() = %v, want ErrOpenAICompatModelRequired", err)
	}
}

func TestValidateOpenAICompatBillingRequiresAckAndKey(t *testing.T) {
	c := Config{
		AIBackend:            "openai-compatible",
		OpenAICompatBaseURL:  "https://example.test/v1",
		OpenAICompatModel:    "qwen-plus",
		OpenAICompatAuthMode: "api_key",
	}
	if err := c.ValidateOpenAICompat(); !errors.Is(err, ErrOpenAICompatAPIKeyRequired) {
		t.Fatalf("ValidateOpenAICompat() = %v, want ErrOpenAICompatAPIKeyRequired", err)
	}

	c.OpenAICompatAPIKey = "sk-test"
	if err := c.ValidateOpenAICompat(); !errors.Is(err, ErrOpenAICompatBillingAckRequired) {
		t.Fatalf("ValidateOpenAICompat() = %v, want ErrOpenAICompatBillingAckRequired", err)
	}

	c.OpenAICompatBillingAck = true
	if err := c.ValidateOpenAICompat(); err != nil {
		t.Fatalf("ValidateOpenAICompat() with ack = %v, want nil", err)
	}
}

func TestValidateOpenAICompatRejectsInsecurePublicURL(t *testing.T) {
	base := Config{
		AIBackend: AIBackendOpenAICompat, OpenAICompatModel: "model",
		OpenAICompatAPIKey: "test-key", OpenAICompatBillingAck: true,
	}
	for _, value := range []string{
		"not-a-url", "http://api.example.test/v1", "https://api.example.test/v1?",
		"https://api.example.test/v1#", "https://user:pass@api.example.test/v1",
	} {
		c := base
		c.OpenAICompatBaseURL = value
		if err := c.ValidateOpenAICompat(); err == nil {
			t.Errorf("accepted insecure URL %q", value)
		}
	}
	for _, value := range []string{
		"http://localhost:8080/v1", "http://127.0.0.1:8080/v1", "http://[::1]:8080/v1",
		"http://vllm:8000/v1", "http://host.docker.internal:8000/v1",
		"http://10.0.0.5:8000/v1", "http://[fd00::5]:8000/v1",
		"http://vllm.default.svc.cluster.local:8000/v1", "http://gateway.internal:8000/v1",
		"http://model.localdomain:8000/v1", "http://model.local:8000/v1",
	} {
		c := base
		c.OpenAICompatBaseURL = value
		if err := c.ValidateOpenAICompat(); err != nil {
			t.Errorf("rejected internal URL %q: %v", value, err)
		}
	}
}

//nolint:gosec // fake credential env var is required for auth validation coverage.
func TestValidateOpenAICompatAcceptsAPIKeyFromNamedEnv(t *testing.T) {
	t.Setenv("DASHSCOPE_API_KEY", "dashscope-key")
	c := Config{
		AIBackend:              "openai-compatible",
		OpenAICompatBaseURL:    "https://dashscope-intl.aliyuncs.com/compatible-mode/v1",
		OpenAICompatModel:      "qwen-plus",
		OpenAICompatAuthMode:   "api_key",
		OpenAICompatAPIKeyEnv:  "DASHSCOPE_API_KEY",
		OpenAICompatBillingAck: true,
	}
	if err := c.ValidateOpenAICompat(); err != nil {
		t.Fatalf("ValidateOpenAICompat() with env key = %v, want nil", err)
	}
}

func TestAutoApproveScopeLevel(t *testing.T) {
	for in, want := range map[string]string{
		"":         "off",
		"off":      "off",
		"trivial":  "trivial",
		"Standard": "standard",
		"ALL":      "all",
		"typo":     "off", // fail-safe: never silently skip the approval gate
	} {
		c := Config{AutoApproveScope: in}
		if got := c.AutoApproveScopeLevel(); got != want {
			t.Errorf("AutoApproveScopeLevel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCIWatchEnabled(t *testing.T) {
	const giteaHostName = "git.example.com"
	base := Config{EnableCIWatch: true, GitToken: "tok", CIPollInterval: 120, GitHost: "github.com"}
	if !base.CIWatchEnabled() {
		t.Error("fully configured GitHub watch must be enabled")
	}
	gitea := base
	gitea.GitHost = giteaHostName
	gitea.GiteaAPIURL = "https://git.example.com/api/v1"
	if !gitea.CIWatchEnabled() {
		t.Error("fully configured Gitea watch must be enabled")
	}
	for _, tt := range []struct {
		name   string
		mutate func(*Config)
	}{
		{"flag off", func(c *Config) { c.EnableCIWatch = false }},
		{"no token", func(c *Config) { c.GitToken = "" }},
		{"zero interval", func(c *Config) { c.CIPollInterval = 0 }},
		{"no host api", func(c *Config) { c.GitHost = giteaHostName; c.GiteaAPIURL = "" }},
	} {
		c := base
		tt.mutate(&c)
		if c.CIWatchEnabled() {
			t.Errorf("CIWatchEnabled() = true for %q, want false", tt.name)
		}
	}
}

func TestCIPollDuration(t *testing.T) {
	if got := (Config{CIPollInterval: 0}).CIPollDuration(); got != 0 {
		t.Errorf("zero interval = %v, want 0", got)
	}
	if got := (Config{CIPollInterval: 5}).CIPollDuration(); got != 30*time.Second {
		t.Errorf("tiny interval = %v, want floored 30s", got)
	}
	if got := (Config{CIPollInterval: 120}).CIPollDuration(); got != 120*time.Second {
		t.Errorf("interval = %v, want 120s", got)
	}
}

func TestAutonomyStoreFileDefaults(t *testing.T) {
	c := Config{ApprovedDirectory: "/workspace"}
	for name, got := range map[string]string{
		"goals":    c.GoalStoreFile(),
		"ci_state": c.CIStateFile(),
		"budget":   c.AutoBudgetStoreFile(),
	} {
		if !strings.HasPrefix(got, "/workspace/") {
			t.Errorf("%s store default = %q, want under /workspace", name, got)
		}
	}
	override := Config{ApprovedDirectory: "/workspace", GoalStorePath: "/data/g.json"}
	if got := override.GoalStoreFile(); got != "/data/g.json" {
		t.Errorf("GoalStoreFile override = %q", got)
	}
}

func TestTelegramSecretaryModeUsesSelectedProvider(t *testing.T) {
	base := Config{TelegramBotToken: "123:token", SecretaryMode: "approval"}
	for _, mode := range []string{"approval", "auto"} {
		c := base
		c.SecretaryMode = mode
		if err := c.ValidateTelegram(); err != nil {
			t.Fatalf("%s mode: %v", mode, err)
		}
	}
	invalid := base
	invalid.SecretaryMode = "unknown"
	if err := invalid.ValidateTelegram(); err == nil {
		t.Fatal("Secretary Mode accepted unknown mode")
	}
}

func TestEffectiveGoalMaxAttempts(t *testing.T) {
	for in, want := range map[int]int{0: 1, -3: 1, 1: 1, 5: 5} {
		c := Config{GoalMaxAttempts: in}
		if got := c.EffectiveGoalMaxAttempts(); got != want {
			t.Errorf("EffectiveGoalMaxAttempts(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestDuckBugMCPEnabled(t *testing.T) {
	if (Config{}).DuckBugMCPEnabled() {
		t.Error("no token must disable the DuckBug MCP")
	}
	on := Config{DuckBugMCPToken: "sk-duck-api01-x", DuckBugMCPURL: "https://duckbug.io/api/mcp"} //nolint:gosec // test fixture
	if !on.DuckBugMCPEnabled() {
		t.Error("token + url must enable the DuckBug MCP")
	}
	noURL := Config{DuckBugMCPToken: "sk-duck-api01-x", DuckBugMCPURL: " "} //nolint:gosec // test fixture
	if noURL.DuckBugMCPEnabled() {
		t.Error("a blank URL must disable the DuckBug MCP")
	}
}

func TestOwnerConfiguration(t *testing.T) {
	c := Config{
		BotRole: BotRoleAssistant, BotOwnerInstructions: "Use the FAQ.\nAnswer in Russian.",
		AssistantTemplatePath: "/assistant", TeamTemplatePath: "/developer",
	}
	if err := c.ValidateBotInstructions(); err != nil {
		t.Fatal(err)
	}
	if c.WorkspaceTemplatePath() != "/assistant" {
		t.Fatal("assistant template not selected")
	}
	revision := c.AgentSessionRevision()
	c.BotOwnerInstructions += "\nAsk before acting."
	if revision == c.AgentSessionRevision() {
		t.Fatal("instruction changes reused old sessions")
	}
	c.BotRole = BotRoleDeveloper
	if c.WorkspaceTemplatePath() != "/developer" {
		t.Fatal("developer template not selected")
	}
	for _, text := range []string{strings.Repeat("x", 8193), "hidden\x00instruction", "carriage\rreturn"} {
		c.BotOwnerInstructions = text
		if c.ValidateBotInstructions() == nil {
			t.Fatal("unsafe instructions accepted")
		}
	}
	c.BotOwnerInstructions = ""
	c.BotRole = "unknown"
	if c.ValidateBotInstructions() == nil {
		t.Fatal("unknown role accepted")
	}
	if (Config{}).AgentSessionRevision() != "" {
		t.Fatal("legacy session keys changed")
	}
}

func TestKnowledgeAccessChangesSessionRevision(t *testing.T) {
	c := Config{DuckBugMCPToken: "first-token", DuckBugMCPURL: "https://duckbug.io/api/mcp"}
	first := c.AgentSessionRevision()
	c.DuckBugMCPToken = "rotated-token"
	if first == c.AgentSessionRevision() {
		t.Fatal("credential rotation reused knowledge history")
	}
	if strings.Contains(c.AgentSessionRevision(), "token") {
		t.Fatal("revision exposes credentials")
	}
}

func TestProviderChangeDoesNotReuseForeignSessionIDs(t *testing.T) {
	c := Config{BotRole: BotRoleAssistant}
	claude := c.AgentSessionRevision()
	c.AIBackend = AIBackendCodex
	if claude == c.AgentSessionRevision() {
		t.Fatal("provider switch reused foreign model session")
	}
	if c.WorkspaceInstructionsName() != "AGENTS.md" {
		t.Fatal("Codex agreement not selected")
	}
}
