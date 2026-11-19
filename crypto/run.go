package crypto

import (
	"encoding/json"
	"fmt"
	"strings"

	_ "golang.org/x/mobile/bind"
)

func BenchmarkClassic(path string) string {
	var results strings.Builder
	for _, count := range classicRevocationCounts {
		result, err := benchmarkAblation(path, count, 1)
		if err == nil {
			err = appendClassicResult(path, result)
		}
		if err != nil {
			failure, _ := json.Marshal(struct {
				Revocations int    `json:"revocations"`
				Error       string `json:"error"`
			}{count, err.Error()})
			results.Write(failure)
			results.WriteByte('\n')
			fmt.Println(string(failure))
			break
		}
		results.WriteString(result)
		results.WriteByte('\n')
	}
	return results.String()
}
