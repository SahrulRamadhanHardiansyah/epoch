package detector

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"epoch/internal/models"
)

// ScanResult is everything the discovery engine found in one pass.
type ScanResult struct {
	Databases     []models.DetectedDB `json:"databases"`
	Tools         []models.ToolInfo   `json:"tools"`
	Stacks        []StackInfo         `json:"stacks"`
	DockerVersion string              `json:"dockerVersion"`
	DockerError   string              `json:"dockerError"`
	ScannedAt     string              `json:"scannedAt"`
	DurationMs    int64               `json:"durationMs"`
}

// Scan aggregates Docker, loopback port and stack discovery. tracked is used to
// flag databases that are already managed by Epoch.
func Scan(ctx context.Context, tracked []models.Connection) ScanResult {
	start := time.Now()
	result := ScanResult{
		Databases: []models.DetectedDB{},
		Tools:     []models.ToolInfo{},
		Stacks:    []StackInfo{},
		ScannedAt: time.Now().UTC().Format(time.RFC3339),
	}

	// Docker first: it owns the loopback port mappings we see later.
	containers, dockerErr := ListContainers(ctx)
	if dockerErr == nil {
		if v, err := DockerAvailable(ctx); err == nil {
			result.DockerVersion = v
		}
	}
	if dockerErr != nil {
		result.DockerError = dockerErr.Error()
	}

	claimed := map[string]bool{} // host:port claimed by docker
	containerDetected := make([]models.DetectedDB, 0, len(containers))
	for i := range containers {
		c := containers[i]
		Enrich(ctx, &c)
		hostPort := c.HostPort
		notes := ""
		if hostPort == 0 {
			notes = "Container port is not published to the host; Epoch will operate through docker exec."
		} else {
			claimed[fmt.Sprintf("127.0.0.1:%d", hostPort)] = true
		}
		det := models.DetectedDB{
			Key:             "docker:" + c.Name,
			Engine:          c.Engine,
			SourceType:      models.SourceDocker,
			Source:          models.DiscoveryDocker,
			Name:            c.Name,
			Host:            "127.0.0.1",
			Port:            hostPort,
			Username:        c.Username,
			DockerContainer: c.Name,
			Image:           c.Image,
			Status:          c.Status,
			Version:         c.Version,
			Databases:       c.Databases,
			Notes:           notes,
		}
		if det.Username == "" {
			if c.Engine == models.EnginePostgres {
				det.Username = "postgres"
			} else {
				det.Username = "root"
			}
		}
		det.Database = firstDatabase(c.Databases, c.Engine)
		det.SuggestedName = suggestName(det)
		containerDetected = append(containerDetected, det)
	}

	// Loopback ports not already explained by Docker.
	locals := DetectLocalServices(ctx)
	for _, svc := range locals {
		key := fmt.Sprintf("127.0.0.1:%d", svc.Port)
		if claimed[key] {
			continue
		}
		det := models.DetectedDB{
			Key:        "local:" + itoa(svc.Port),
			Engine:     svc.Engine,
			SourceType: models.SourceLocal,
			Source:     models.DiscoveryPort,
			Name:       fmt.Sprintf("%s on port %d", svc.Engine.DisplayName(), svc.Port),
			Host:       svc.Host,
			Port:       svc.Port,
			Username:   defaultUser(svc.Engine),
			Status:     "listening",
			Version:    svc.Version,
			Notes:      svc.Notes,
		}
		det.SuggestedName = suggestName(det)
		containerDetected = append(containerDetected, det)
	}

	for i := range containerDetected {
		containerDetected[i].AlreadyTracked = isTracked(containerDetected[i], tracked)
	}

	sort.SliceStable(containerDetected, func(i, j int) bool {
		a, b := containerDetected[i], containerDetected[j]
		if a.SourceType != b.SourceType {
			return a.SourceType == models.SourceDocker
		}
		if a.Engine != b.Engine {
			return a.Engine < b.Engine
		}
		return a.Name < b.Name
	})
	result.Databases = containerDetected
	result.Stacks = DetectStacks()

	// Binary inventory is the slowest probe; run it last and in parallel with
	// nothing else so the UI can stream discovery in two stages if needed.
	result.Tools = ToolInventory(ctx)
	result.DurationMs = time.Since(start).Milliseconds()
	return result
}

func firstDatabase(databases []string, engine models.Engine) string {
	preferred := map[models.Engine][]string{
		models.EngineMySQL:    {"app", "laravel", "wordpress", "db", "test"},
		models.EnginePostgres: {"postgres", "app"},
	}
	for _, candidate := range preferred[engine] {
		for _, db := range databases {
			if strings.EqualFold(db, candidate) {
				return db
			}
		}
	}
	if len(databases) > 0 {
		return databases[0]
	}
	return ""
}

func defaultUser(engine models.Engine) string {
	if engine == models.EnginePostgres {
		return "postgres"
	}
	if engine == models.EngineSQLite {
		return ""
	}
	return "root"
}

func suggestName(d models.DetectedDB) string {
	if d.SourceType == models.SourceDocker {
		if d.Database != "" {
			return d.Name + " · " + d.Database
		}
		return d.Name
	}
	if d.Port > 0 {
		return fmt.Sprintf("%s :%d", d.Engine.DisplayName(), d.Port)
	}
	return d.Name
}

func isTracked(d models.DetectedDB, tracked []models.Connection) bool {
	for _, c := range tracked {
		if d.SourceType == models.SourceDocker && c.DockerContainer != "" &&
			strings.EqualFold(c.DockerContainer, d.DockerContainer) {
			return true
		}
		if c.Engine == d.Engine && c.Port == d.Port && c.Port > 0 &&
			strings.EqualFold(c.Host, d.Host) {
			return true
		}
	}
	return false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := [12]byte{}
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}
