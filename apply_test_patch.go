package main

import (
	"fmt"
	"log"
	"os"
	"regexp"
)

func main() {
	content, err := os.ReadFile("engines/correlation/internal/correlator/correlator_test.go")
	if err != nil {
		log.Fatal(err)
	}
	
	newTest := `func TestConcurrentFindingFlood(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping concurrent flood test (-short)")
	}
	repo := testRepo(t)
	c := newCorr(repo)

	// Fire 100 concurrent findings for the same asset exact same time
	assetID := uuid.New().String()
	defer cleanup(t, repo.DB(), assetID)

	var wg sync.WaitGroup
	startChan := make(chan struct{})

	for j := 0; j < 100; j++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			f := makeFinding(assetID, "sha256:concurrent", "HIGH")
			<-startChan // wait for synchronized start
			c.HandleFinding(context.Background(), f)
		}(j)
	}
	
	close(startChan) // FIRE ALL AT ONCE
	wg.Wait()
	
	time.Sleep(200 * time.Millisecond)

	n := countIncidents(t, repo.DB(), assetID, "sha256:concurrent")
	if n != 1 {
		t.Errorf("expected EXACTLY 1 incident despite 100 concurrent attempts, got %d", n)
	}
	
	var findingsCount int
	err := repo.DB().QueryRowContext(context.Background(), "SELECT finding_count FROM incidents WHERE asset_id = $1", assetID).Scan(&findingsCount)
	if err != nil {
		t.Fatalf("could not count findings: %v", err)
	}
	
	if findingsCount != 100 {
		t.Errorf("expected EXACTLY 100 finding links in the incident, got %d", findingsCount)
	}
}`

	re := regexp.MustCompile(`(?s)func TestConcurrentFindingFlood\(t \*testing\.T\) \{.*?return s\[rand\.Intn\(len\(s\)\)\]\n\}`)
	
	newContent := re.ReplaceAllString(string(content), newTest)
	
	if newContent == string(content) {
		log.Fatal("No replacement made, regex didn't match")
	}
	
	err = os.WriteFile("engines/correlation/internal/correlator/correlator_test.go", []byte(newContent), 0644)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Successfully patched correlator_test.go")
}
