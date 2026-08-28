package main

import (
	"log"
	"os"
	"strings"
)

func main() {
	content, err := os.ReadFile("engines/correlation/internal/correlator/risk.go")
	if err != nil {
		log.Fatal(err)
	}
	s := string(content)
	
	s = strings.Replace(s, `	// Phase 6.4: Generate Recommendations
	recs := recommender.GenerateRecommendations(inc)
	for _, rec := range recs {`, 
`	// Phase 6.4: Generate Recommendations
	recs := recommender.GenerateRecommendations(inc)
	if len(recs) == 0 {
		c.m.inc(&c.m.recsSuppressed)
	} else {
		for range recs {
			c.m.inc(&c.m.recsGenerated)
		}
	}
	
	for _, rec := range recs {`, 1)

	err = os.WriteFile("engines/correlation/internal/correlator/risk.go", []byte(s), 0644)
	if err != nil {
		log.Fatal(err)
	}
}
