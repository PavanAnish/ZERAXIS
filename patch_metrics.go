package main

import (
	"log"
	"os"
	"strings"
)

func main() {
	content, err := os.ReadFile("engines/correlation/internal/correlator/correlator.go")
	if err != nil {
		log.Fatal(err)
	}
	s := string(content)
	
	s = strings.Replace(s, `	NATSErrors          int64
}`, `	NATSErrors          int64
	RecommendationsGenerated int64
	RecommendationsSuppressed int64
}`, 1)

	s = strings.Replace(s, `	natsErrors          int64
}`, `	natsErrors          int64
	recsGenerated       int64
	recsSuppressed      int64
}`, 1)

	s = strings.Replace(s, `		NATSErrors:          m.natsErrors,
	}`, `		NATSErrors:          m.natsErrors,
		RecommendationsGenerated: m.recsGenerated,
		RecommendationsSuppressed: m.recsSuppressed,
	}`, 1)

	err = os.WriteFile("engines/correlation/internal/correlator/correlator.go", []byte(s), 0644)
	if err != nil {
		log.Fatal(err)
	}
}
