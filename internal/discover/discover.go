package discover

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"
)

type Token struct {
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Decimals int    `json:"decimals"`
}

type Config struct {
	Codename string  `json:"codename"`
	Chain    string  `json:"chain"`
	Tokens   []Token `json:"tokens"`
}

// Run scans all addresses for ERC20 tokens and writes finance.json to outPath.
func Run(rpcURL string, addresses []string, outPath string, log *slog.Logger) error {
	client := &http.Client{Timeout: 30 * time.Second}
	seen := make(map[string]Token)

	for _, addr := range addresses {
		addr = strings.TrimSpace(addr)
		if addr == "" {
			continue
		}

		log.Info("discovering tokens", "address", addr[:10]+"...")

		balances, err := getTokenBalances(client, rpcURL, addr)
		if err != nil {
			log.Warn("balance fetch failed", "address", addr[:10], "err", err)
			continue
		}

		for _, tb := range balances {
			bal := new(big.Int)
			bal.SetString(strings.TrimPrefix(tb.TokenBalance, "0x"), 16)
			if bal.Sign() == 0 {
				continue
			}

			lower := strings.ToLower(tb.ContractAddress)
			if _, exists := seen[lower]; exists {
				continue
			}

			meta, err := getTokenMetadata(client, rpcURL, tb.ContractAddress)
			if err != nil || meta.Decimals == 0 || meta.Symbol == "" {
				continue
			}

			seen[lower] = Token{
				Symbol:   meta.Symbol,
				Name:     meta.Name,
				Address:  tb.ContractAddress,
				Decimals: meta.Decimals,
			}
			log.Info("found token", "symbol", meta.Symbol, "name", meta.Name)
		}
	}

	var tokens []Token
	for _, t := range seen {
		tokens = append(tokens, t)
	}

	cfg := Config{
		Codename: "FUNKYBOY-FINANCE",
		Chain:    "ethereum",
		Tokens:   tokens,
	}

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}

	if err := os.WriteFile(outPath, out, 0644); err != nil {
		return fmt.Errorf("write %s: %w", outPath, err)
	}

	log.Info("finance.json generated", "tokens", len(tokens), "path", outPath)
	return nil
}

type tokenBalance struct {
	ContractAddress string `json:"contractAddress"`
	TokenBalance    string `json:"tokenBalance"`
}

func getTokenBalances(client *http.Client, rpcURL, addr string) ([]tokenBalance, error) {
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "alchemy_getTokenBalances",
		"params":  []any{addr, "erc20"},
	})

	resp, err := client.Post(rpcURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var rpcResp struct {
		Result struct {
			TokenBalances []tokenBalance `json:"tokenBalances"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rpcResp); err != nil {
		return nil, err
	}
	if rpcResp.Error != nil {
		return nil, fmt.Errorf("rpc: %s", rpcResp.Error.Message)
	}

	return rpcResp.Result.TokenBalances, nil
}

type tokenMetadata struct {
	Symbol   string
	Name     string
	Decimals int
}

func getTokenMetadata(client *http.Client, rpcURL, contractAddr string) (*tokenMetadata, error) {
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "alchemy_getTokenMetadata",
		"params":  []any{contractAddr},
	})

	resp, err := client.Post(rpcURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var rpcResp struct {
		Result struct {
			Symbol   string `json:"symbol"`
			Decimals int    `json:"decimals"`
			Name     string `json:"name"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rpcResp); err != nil {
		return nil, err
	}

	return &tokenMetadata{
		Symbol:   rpcResp.Result.Symbol,
		Name:     rpcResp.Result.Name,
		Decimals: rpcResp.Result.Decimals,
	}, nil
}
