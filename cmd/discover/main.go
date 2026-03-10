// One-time tool: discovers all ERC20 tokens held by your addresses.
// Usage: go run ./cmd/discover
// Reads: ETH_RPC_URL and ADDRESSES from environment
// Writes: finance.json with discovered tokens
package main

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/alpacino/funkyboy-finance/internal/discover"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	rpcURL := os.Getenv("ETH_RPC_URL")
	if rpcURL == "" {
		fmt.Fprintln(os.Stderr, "ETH_RPC_URL is required")
		os.Exit(1)
	}

	addrs := os.Getenv("ADDRESSES")
	if addrs == "" {
		fmt.Fprintln(os.Stderr, "ADDRESSES is required (comma-separated)")
		os.Exit(1)
	}

	var addrList []string
	for _, a := range strings.Split(addrs, ",") {
		if a = strings.TrimSpace(a); a != "" {
			addrList = append(addrList, a)
		}
	}

	outPath := "finance.json"
	if _, err := os.Stat("/app"); err == nil {
		outPath = "/app/finance.json"
	}

	if err := discover.Run(rpcURL, addrList, outPath, log); err != nil {
		fmt.Fprintf(os.Stderr, "discover failed: %v\n", err)
		os.Exit(1)
	}
}
