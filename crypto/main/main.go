package main

import (
	"encoding/json"
	"flag"
	"os"
	"strings"

	"github.com/akakou/benchzkban/crypto"
)

func main() {
	path := flag.String("path", "./", "directory for benchmark results")
	classic := flag.Bool("classic", false, "run the Classic ablation instead of zk-BAN Sync/Auth/Update")
	flag.Parse()
	var results string
	if *classic {
		results = crypto.BenchmarkClassic(*path)
	} else {
		results = crypto.Benchmark(*path)
	}
	for _, line := range strings.Split(strings.TrimSpace(results), "\n") {
		var result struct {
			Error string `json:"error"`
		}
		if json.Unmarshal([]byte(line), &result) != nil || result.Error != "" {
			os.Exit(1)
		}
	}
}
