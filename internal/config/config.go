package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type Token struct {
	Symbol   string `json:"symbol"`
	Address  string `json:"address"`
	Decimals int    `json:"decimals"`
}

type Config struct {
	Codename  string   `json:"codename"`
	Addresses []string `json:"addresses"`
	Chain     string   `json:"chain"`
	Tokens    []Token  `json:"tokens"`

	RPCURL string
	Port   string
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	cfg.RPCURL = envOr("ETH_RPC_URL", "")
	cfg.Port = envOr("PORT", "8080")

	// Addresses from env override finance.json
	if addrs := os.Getenv("ADDRESSES"); addrs != "" {
		cfg.Addresses = nil
		for _, a := range strings.Split(addrs, ",") {
			a = strings.TrimSpace(a)
			if a != "" {
				cfg.Addresses = append(cfg.Addresses, a)
			}
		}
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func (c *Config) validate() error {
	if c.RPCURL == "" {
		return fmt.Errorf("ETH_RPC_URL is required")
	}
	if len(c.Addresses) == 0 {
		return fmt.Errorf("at least one address is required (set ADDRESSES env var)")
	}
	// Normalize addresses to lowercase
	for i, addr := range c.Addresses {
		c.Addresses[i] = strings.ToLower(addr)
	}
	for i, t := range c.Tokens {
		c.Tokens[i].Address = strings.ToLower(t.Address)
	}
	return nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
