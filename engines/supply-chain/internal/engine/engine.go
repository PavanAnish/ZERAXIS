package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pavanvanish/zeraxis/engines/supply-chain/internal/models"
	"github.com/pavanvanish/zeraxis/engines/supply-chain/internal/policy"
	"github.com/pavanvanish/zeraxis/engines/supply-chain/internal/repository"
	"github.com/pavanvanish/zeraxis/engines/supply-chain/internal/sbom"
	"github.com/pavanvanish/zeraxis/engines/supply-chain/internal/scanner"
)

type Engine struct {
	repo         *repository.Postgres
	scanner      scanner.Scanner
	policyConfig policy.Config
	discoveryURL string
	registryURL  string
	interval     time.Duration
}

func NewEngine(repo *repository.Postgres, scanner scanner.Scanner, policyConfig policy.Config, discoveryURL, registryURL string, interval time.Duration) *Engine {
	return &Engine{
		repo:         repo,
		scanner:      scanner,
		policyConfig: policyConfig,
		discoveryURL: discoveryURL,
		registryURL:  registryURL,
		interval:     interval,
	}
}

func (e *Engine) Run(ctx context.Context) {
	e.RunOnce(ctx)
	ticker := time.NewTicker(e.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.Info("Supply chain engine shutting down")
			return
		case <-ticker.C:
			e.RunOnce(ctx)
		}
	}
}

func (e *Engine) RunOnce(ctx context.Context) {
	start := time.Now()
	slog.Info("Starting supply chain cycle")

	assets, err := e.fetchAssets(ctx)
	if err != nil {
		slog.Error("Failed to fetch assets from discovery", "error", err)
		return
	}

	uniqueImages := make(map[string][]models.DiscoveryAsset)
	for _, asset := range assets {
		if asset.Image == "" {
			continue
		}
		// If image matches 127.0.0.1:5001, rewrite to registry:5000 so the internal scanner can reach it
		scanImage := strings.Replace(asset.Image, "127.0.0.1:5001", e.registryURL, 1)
		scanImage = strings.Replace(scanImage, "localhost:5001", e.registryURL, 1)

		uniqueImages[scanImage] = append(uniqueImages[scanImage], asset)
	}

	for imageRef, mappedAssets := range uniqueImages {
		// Only scan images that actually originate from our local registry for this lab
		if !strings.HasPrefix(imageRef, e.registryURL) {
			slog.Debug("Skipping non-registry image", "image", imageRef)
			continue
		}

		e.scanImage(ctx, imageRef, mappedAssets)
	}

	slog.Info("Supply chain cycle complete", "duration_ms", time.Since(start).Milliseconds())
}

func (e *Engine) scanImage(ctx context.Context, imageRef string, assets []models.DiscoveryAsset) {
	slog.Info("Processing image", "image", imageRef, "asset_count", len(assets))

	// Derive an image ID from the reference (in a real system we'd use the actual digest,
	// here we simulate by hashing the reference since the scanner will pull latest)
	h := sha256.Sum256([]byte(imageRef))
	imageID := hex.EncodeToString(h[:])

	img := models.Image{
		ImageID:       imageID,
		Repository:    imageRef, // keeping it simple
		Tag:           "latest",
		Digest:        imageID,
		DiscoveredAt:  time.Now(),
		LastScannedAt: time.Now(),
	}

	if err := e.repo.UpsertImage(ctx, img); err != nil {
		slog.Error("Failed to upsert image", "image", imageRef, "error", err)
		return
	}

	for _, asset := range assets {
		if err := e.repo.UpsertAssetImage(ctx, asset.AssetID, imageID); err != nil {
			slog.Error("Failed to map asset to image", "asset", asset.AssetID, "error", err)
		}
	}

	scan := models.Scan{
		ScanID:    uuid.New().String(),
		ImageID:   imageID,
		ScanType:  "full",
		Status:    "running",
		StartedAt: time.Now(),
	}
	e.repo.CreateScan(ctx, scan)

	// Generate SBOM
	slog.Info("Running Syft", "image", imageRef)
	sbomData, err := e.scanner.RunSyft(ctx, imageRef)
	if err != nil {
		slog.Error("Syft failed", "image", imageRef, "error", err)
		e.repo.CompleteScan(ctx, scan.ScanID, "failed", err.Error())
		return
	}

	cdx, err := sbom.ParseCycloneDX(sbomData)
	if err != nil {
		slog.Error("Failed to parse CycloneDX", "error", err)
		e.repo.CompleteScan(ctx, scan.ScanID, "failed", "sbom parse error")
		return
	}

	docDigest := sha256.Sum256(sbomData)
	sbomModel := models.SBOM{
		SBOMID:         uuid.New().String(),
		ImageID:        imageID,
		ScanID:         scan.ScanID,
		Format:         "cyclonedx",
		GeneratedAt:    time.Now(),
		Tool:           "syft",
		DocumentDigest: hex.EncodeToString(docDigest[:]),
		PackageCount:   len(cdx.Components),
		RawSBOM:        sbomData,
	}
	e.repo.CreateSBOM(ctx, sbomModel)

	for _, comp := range cdx.Components {
		pkgIDHash := sha256.Sum256([]byte(comp.Name + comp.Version + comp.Type))
		pkgID := hex.EncodeToString(pkgIDHash[:])

		pkg := models.Package{
			PackageID:   pkgID,
			Name:        comp.Name,
			Version:     comp.Version,
			PackageType: comp.Type,
			PURL:        comp.PURL,
		}
		e.repo.UpsertPackage(ctx, pkg)
		e.repo.LinkSBOMPackage(ctx, sbomModel.SBOMID, pkgID)
	}

	// Vulnerability Scan using Trivy on the generated SBOM
	slog.Info("Running Trivy", "image", imageRef)
	
	// Create a temporary file to hold the SBOM for Trivy
	tmpFile, err := os.CreateTemp("", "sbom-*.json")
	if err != nil {
		slog.Error("Failed to create temp file for SBOM", "error", err)
		e.repo.CompleteScan(ctx, scan.ScanID, "failed", err.Error())
		return
	}
	defer os.Remove(tmpFile.Name())
	
	if _, err := tmpFile.Write(sbomData); err != nil {
		slog.Error("Failed to write temp SBOM", "error", err)
		e.repo.CompleteScan(ctx, scan.ScanID, "failed", err.Error())
		return
	}
	tmpFile.Close()

	trivyData, err := e.scanner.RunTrivy(ctx, tmpFile.Name())
	if err != nil {
		slog.Error("Trivy failed", "image", imageRef, "error", err)
		e.repo.CompleteScan(ctx, scan.ScanID, "failed", err.Error())
		return
	}

	report, err := sbom.ParseTrivy(trivyData)
	if err != nil {
		slog.Error("Failed to parse Trivy", "error", err)
		e.repo.CompleteScan(ctx, scan.ScanID, "failed", "trivy parse error")
		return
	}

	var crit, high, med, low int
	for _, res := range report.Results {
		for _, v := range res.Vulnerabilities {
			pkgIDHash := sha256.Sum256([]byte(v.PkgName + v.InstalledVersion + res.Class)) // Simplified match
			pkgID := hex.EncodeToString(pkgIDHash[:])

			// Also try to ensure the package exists just in case Syft didn't find it but Trivy did
			e.repo.UpsertPackage(ctx, models.Package{
				PackageID:   pkgID,
				Name:        v.PkgName,
				Version:     v.InstalledVersion,
				PackageType: res.Class,
			})

			vulnIDHash := sha256.Sum256([]byte(v.VulnerabilityID + pkgID + imageID))
			vulnModel := models.Vulnerability{
				VulnID:                  hex.EncodeToString(vulnIDHash[:]),
				VulnerabilityIdentifier: v.VulnerabilityID,
				PackageID:               pkgID,
				ImageID:                 imageID,
				ScanID:                  scan.ScanID,
				Severity:                v.Severity,
				InstalledVersion:        v.InstalledVersion,
				FixedVersion:            v.FixedVersion,
				Title:                   v.Title,
				Description:             v.Description,
				Source:                  "trivy",
				DetectedAt:              time.Now(),
				Status:                  "active",
			}
			e.repo.UpsertVulnerability(ctx, vulnModel)

			switch strings.ToUpper(v.Severity) {
			case "CRITICAL":
				crit++
			case "HIGH":
				high++
			case "MEDIUM":
				med++
			case "LOW":
				low++
			}
		}
	}

	// Policy Decision
	action, reason := e.policyConfig.Evaluate(crit, high, med, low)
	decision := models.PolicyDecision{
		DecisionID:    uuid.New().String(),
		ImageID:       imageID,
		ScanID:        scan.ScanID,
		PolicyVersion: "1.0",
		Result:        string(action),
		Reason:        reason,
		CriticalCount: crit,
		HighCount:     high,
		MediumCount:   med,
		LowCount:      low,
		EvaluatedAt:   time.Now(),
	}
	e.repo.CreatePolicyDecision(ctx, decision)

	e.repo.CompleteScan(ctx, scan.ScanID, "completed", "")
	slog.Info("Image scan completed successfully", "image", imageRef, "vulnerabilities", crit+high+med+low, "decision", action)
}

func (e *Engine) fetchAssets(ctx context.Context) ([]models.DiscoveryAsset, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", e.discoveryURL+"/api/v1/assets", nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("discovery API returned %d", resp.StatusCode)
	}

	var assets []models.DiscoveryAsset
	if err := json.NewDecoder(resp.Body).Decode(&assets); err != nil {
		return nil, err
	}
	return assets, nil
}
