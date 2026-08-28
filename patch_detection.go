package main

import (
	"fmt"
	"log"
	"os"
	"strings"
)

func main() {
	content, err := os.ReadFile("engines/detection/main.go")
	if err != nil {
		log.Fatal(err)
	}

	insertionPoint := "rules := []models.Rule{"
	newRules := `rules := []models.Rule{
		{
			RuleID: "rule-pkg-mgr-exec", RuleVersion: 1, Name: "PACKAGE_MANAGER_EXECUTION", Severity: "MEDIUM", Confidence: "HIGH", Enabled: true,
			RequiredEventTypes: []string{"PROCESS_EXECUTION"},
			Conditions: ` + "`" + `has(event.metadata.process) && event.metadata.process in ["apt", "apt-get", "apk", "yum", "dnf", "rpm", "dpkg"]` + "`" + `,
			GroupByFields: []string{"asset_id", "container_id", "image_digest"},
		},
		{
			RuleID: "rule-unexpected-shell", RuleVersion: 1, Name: "UNEXPECTED_SHELL", Severity: "HIGH", Confidence: "HIGH", Enabled: true,
			RequiredEventTypes: []string{"PROCESS_EXECUTION"},
			Conditions: ` + "`" + `has(event.metadata.process) && event.metadata.process in ["sh", "bash", "ash", "zsh"]` + "`" + `,
			GroupByFields: []string{"asset_id", "container_id", "image_digest"},
		},
		{
			RuleID: "rule-sensitive-file-write", RuleVersion: 1, Name: "SENSITIVE_FILE_WRITE", Severity: "HIGH", Confidence: "HIGH", Enabled: true,
			RequiredEventTypes: []string{"FILE_ACTIVITY"},
			Conditions: ` + "`" + `has(event.metadata.operation) && event.metadata.operation == "WRITE" && has(event.metadata.path) && (event.metadata.path.startsWith("/etc/") || event.metadata.path.startsWith("/var/run/"))` + "`" + `,
			GroupByFields: []string{"asset_id", "container_id", "image_digest"},
		},
		{
			RuleID: "rule-writable-dir-exec", RuleVersion: 1, Name: "WRITABLE_DIRECTORY_EXECUTION", Severity: "HIGH", Confidence: "HIGH", Enabled: true,
			RequiredEventTypes: []string{"PROCESS_EXECUTION"},
			Conditions: ` + "`" + `has(event.metadata.path) && (event.metadata.path.startsWith("/tmp/") || event.metadata.path.startsWith("/dev/shm/"))` + "`" + `,
			GroupByFields: []string{"asset_id", "container_id", "image_digest"},
		},`

	newContent := strings.Replace(string(content), insertionPoint, newRules, 1)

	err = os.WriteFile("engines/detection/main.go", []byte(newContent), 0644)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Successfully patched main.go")
}
