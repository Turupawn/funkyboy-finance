package scanner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Pool struct {
	PoolID    string   `json:"pool"`
	Chain     string   `json:"chain"`
	Project   string   `json:"project"`
	Symbol    string   `json:"symbol"`
	TVL       float64  `json:"tvlUsd"`
	APY       float64  `json:"apy"`
	APYBase   *float64 `json:"apyBase"`
	APYReward *float64 `json:"apyReward"`
	Stablecoin bool   `json:"stablecoin"`
	ILRisk    string   `json:"ilRisk"`
	Exposure  string   `json:"exposure"`
	PoolMeta  *string  `json:"poolMeta"`

	UnderlyingTokens []string `json:"underlyingTokens"`
}

type YieldInfo struct {
	APY     float64 // current APY for this token's native yield
	Project string  // e.g. "lido", "ether.fi-stake"
	PoolID  string

	// Best opportunities for idle capital
	Opportunities []Opportunity
}

type Opportunity struct {
	Project string
	APY     float64
	TVL     float64
	PoolMeta string
}

// yieldBearing maps token symbols to their native yield project on DefiLlama
var yieldBearing = map[string]string{
	"stETH":     "lido",
	"wstETH":    "lido",
	"STETH":     "lido",
	"WSTETH":    "lido",
	"weETH":     "ether.fi-stake",
	"WEETH":     "ether.fi-stake",
	"pufETH":    "puffer-finance",
	"PUFETH":    "puffer-finance",
	"steakUSDC": "steakhouse",
}

// idleTokenBase maps idle tokens to what pool symbol to search for opportunities
var idleTokenBase = map[string]string{
	"ETH":  "ETH",
	"WETH": "WETH",
	"USDC": "USDC",
	"USDT": "USDT",
	"DAI":  "DAI",
}

type poolCache struct {
	pools   []Pool
	fetched time.Time
}

func (s *Scanner) enrichYields(ctx context.Context, positions []Position) {
	pools, err := s.fetchPools(ctx)
	if err != nil {
		s.log.Warn("failed to fetch yields", "err", err)
		return
	}

	ethPools := filterEthereumPools(pools)
	s.log.Info("yield pools loaded", "ethereum_pools", len(ethPools))

	for i := range positions {
		pos := &positions[i]
		sym := strings.ToUpper(pos.Symbol)

		// Check if yield-bearing token
		if project, ok := yieldBearing[pos.Symbol]; ok {
			if pool := findNativePool(ethPools, project, sym); pool != nil {
				pos.YieldInfo = &YieldInfo{
					APY:     pool.APY,
					Project: pool.Project,
					PoolID:  pool.PoolID,
				}
			}
		}

		// Check if idle token — find best opportunities
		if baseSymbol, ok := idleTokenBase[sym]; ok {
			opps := findOpportunities(ethPools, baseSymbol, 3)
			if len(opps) > 0 {
				if pos.YieldInfo == nil {
					pos.YieldInfo = &YieldInfo{}
				}
				pos.YieldInfo.Opportunities = opps
			}
		}
	}
}

func (s *Scanner) fetchPools(ctx context.Context) ([]Pool, error) {
	// Cache pools for 30 minutes (the response is big)
	if s.poolCache != nil && time.Since(s.poolCache.fetched) < 30*time.Minute {
		return s.poolCache.pools, nil
	}

	req, err := http.NewRequestWithContext(ctx, "GET", "https://yields.llama.fi/pools", nil)
	if err != nil {
		return nil, err
	}

	resp, err := s.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("yields request: %w", err)
	}
	defer resp.Body.Close()

	var result struct {
		Status string `json:"status"`
		Data   []Pool `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode yields: %w", err)
	}

	s.poolCache = &poolCache{pools: result.Data, fetched: time.Now()}
	s.log.Info("fetched yield pools", "total", len(result.Data))

	return result.Data, nil
}

func filterEthereumPools(pools []Pool) []Pool {
	var eth []Pool
	for _, p := range pools {
		if p.Chain == "Ethereum" {
			eth = append(eth, p)
		}
	}
	return eth
}

func findNativePool(pools []Pool, project, symbol string) *Pool {
	for _, p := range pools {
		if p.Project == project && (strings.ToUpper(p.Symbol) == symbol || strings.Contains(strings.ToUpper(p.Symbol), symbol)) {
			return &p
		}
	}
	return nil
}

func findOpportunities(pools []Pool, symbol string, limit int) []Opportunity {
	var candidates []Pool
	for _, p := range pools {
		// Match pools where this token can be deposited
		// Single exposure, no IL risk, reasonable TVL
		if p.Exposure != "single" || p.ILRisk == "yes" {
			continue
		}
		if p.TVL < 1_000_000 { // min $1M TVL
			continue
		}
		if p.APY <= 0 || p.APY > 100 { // filter suspicious APYs
			continue
		}
		if strings.ToUpper(p.Symbol) == symbol || containsSymbol(p.Symbol, symbol) {
			candidates = append(candidates, p)
		}
	}

	// Sort by APY descending
	for i := 0; i < len(candidates); i++ {
		for j := i + 1; j < len(candidates); j++ {
			if candidates[j].APY > candidates[i].APY {
				candidates[i], candidates[j] = candidates[j], candidates[i]
			}
		}
	}

	var opps []Opportunity
	seen := make(map[string]bool)
	for _, p := range candidates {
		if seen[p.Project] {
			continue // one per project
		}
		seen[p.Project] = true

		meta := ""
		if p.PoolMeta != nil {
			meta = *p.PoolMeta
		}
		opps = append(opps, Opportunity{
			Project:  p.Project,
			APY:      p.APY,
			TVL:      p.TVL,
			PoolMeta: meta,
		})
		if len(opps) >= limit {
			break
		}
	}
	return opps
}

// TopYield represents a top yield opportunity for the /yields command
type TopYield struct {
	Project  string
	Symbol   string
	APY      float64
	TVL      float64
	PoolMeta string
	Stable   bool
}

// TopYields returns the best yields on Ethereum right now, grouped by category
func (s *Scanner) TopYields(ctx context.Context) (stables []TopYield, eth []TopYield, other []TopYield, err error) {
	pools, err := s.fetchPools(ctx)
	if err != nil {
		return nil, nil, nil, err
	}

	ethPools := filterEthereumPools(pools)

	// Filter: single exposure, no IL, min TVL, sane APY
	var clean []Pool
	for _, p := range ethPools {
		if p.Exposure != "single" || p.ILRisk == "yes" {
			continue
		}
		if p.TVL < 5_000_000 {
			continue
		}
		if p.APY <= 0.1 || p.APY > 50 {
			continue
		}
		clean = append(clean, p)
	}

	// Sort by APY descending
	for i := 0; i < len(clean); i++ {
		for j := i + 1; j < len(clean); j++ {
			if clean[j].APY > clean[i].APY {
				clean[i], clean[j] = clean[j], clean[i]
			}
		}
	}

	// Categorize
	stableSeen := make(map[string]bool)
	ethSeen := make(map[string]bool)
	otherSeen := make(map[string]bool)

	isETHLike := func(sym string) bool {
		s := strings.ToUpper(sym)
		return s == "ETH" || s == "WETH" || s == "STETH" || s == "WSTETH" ||
			s == "WEETH" || s == "RETH" || s == "CBETH" || s == "METH" ||
			s == "PUFETH" || s == "EETH" || s == "SWETH"
	}

	for _, p := range clean {
		meta := ""
		if p.PoolMeta != nil {
			meta = *p.PoolMeta
		}
		ty := TopYield{
			Project:  p.Project,
			Symbol:   p.Symbol,
			APY:      p.APY,
			TVL:      p.TVL,
			PoolMeta: meta,
			Stable:   p.Stablecoin,
		}

		if p.Stablecoin {
			if !stableSeen[p.Project] && len(stables) < 10 {
				stableSeen[p.Project] = true
				stables = append(stables, ty)
			}
		} else if isETHLike(p.Symbol) {
			if !ethSeen[p.Project] && len(eth) < 10 {
				ethSeen[p.Project] = true
				eth = append(eth, ty)
			}
		} else {
			if !otherSeen[p.Project] && len(other) < 5 {
				otherSeen[p.Project] = true
				other = append(other, ty)
			}
		}
	}

	return stables, eth, other, nil
}

func containsSymbol(poolSymbol, target string) bool {
	parts := strings.FieldsFunc(strings.ToUpper(poolSymbol), func(r rune) bool {
		return r == '-' || r == '/' || r == ' '
	})
	for _, p := range parts {
		if p == target {
			return true
		}
	}
	return false
}
