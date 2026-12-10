package detector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"epoch/internal/executil"
	"epoch/internal/models"
)

// Container is a running Docker container that looks like a database.
type Container struct {
	ID            string
	Name          string
	Image         string
	State         string
	Status        string
	PortsRaw      string
	Engine        models.Engine
	HostPort      int
	ContainerPort int
	Version       string
	Password      string
	Username      string
	Databases     []string
	HealthStatus  string
	Host          string
}

var (
	linkPattern = regexp.MustCompile(`^(?:.*:)?(\d+)->(\d+)/(?:tcp|udp)$`)
	publishedRe = regexp.MustCompile(`^(\d+)/(?:tcp|udp)$`)
)

// DockerAvailable checks the daemon and returns its version.
func DockerAvailable(ctx context.Context) (string, error) {
	probeCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	res, err := executil.Run(probeCtx, "docker", []string{"version", "--format", "{{.Server.Version}}"}, nil, nil)
	if err != nil {
		msg := executil.ErrorText(res, err)
		if strings.Contains(strings.ToLower(msg), "cannot connect") ||
			strings.Contains(strings.ToLower(msg), "is the docker daemon running") ||
			strings.Contains(strings.ToLower(msg), "error during connect") {
			return "", errors.New("Docker Desktop is installed but the engine is not running")
		}
		return "", fmt.Errorf("docker unavailable: %s", msg)
	}
	return strings.TrimSpace(res.Stdout), nil
}

// ListContainers returns running database containers.
func ListContainers(ctx context.Context) ([]Container, error) {
	if _, err := DockerAvailable(ctx); err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := executil.Run(cctx, "docker", []string{"ps", "--format", "{{json .}}"}, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("docker ps: %s", executil.ErrorText(res, err))
	}
	var out []Container
	for _, line := range strings.Split(strings.TrimSpace(res.Stdout), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var raw struct {
			ID      string `json:"ID"`
			Names   string `json:"Names"`
			Image   string `json:"Image"`
			State   string `json:"State"`
			Status  string `json:"Status"`
			Ports   string `json:"Ports"`
			Command string `json:"Command"`
		}
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			continue
		}
		engine := engineFromImage(raw.Image + " " + raw.Command)
		if engine == "" {
			continue
		}
		name := strings.TrimPrefix(strings.Split(raw.Names, ",")[0], "/")
		c := Container{
			ID:           raw.ID,
			Name:         name,
			Image:        raw.Image,
			State:        raw.State,
			Status:       raw.Status,
			PortsRaw:     raw.Ports,
			Engine:       engine,
			Host:         "127.0.0.1",
			HealthStatus: healthFromStatus(raw.Status),
		}
		c.ContainerPort, c.HostPort = pickPorts(raw.Ports, engine)
		out = append(out, c)
	}
	return out, nil
}

// Enrich fills version, credentials and database list for a container using
// `docker inspect`/`docker exec`. Failures are non-fatal: discovery still works
// with the user typing credentials.
func Enrich(ctx context.Context, c *Container) {
	env := containerEnv(ctx, c.Name)
	if c.Engine == models.EnginePostgres {
		c.Username = "postgres"
		c.Password = env["POSTGRES_PASSWORD"]
	} else {
		c.Username = "root"
		if v := env["MYSQL_ROOT_PASSWORD"]; v != "" {
			c.Password = v
		} else if v := env["MARIADB_ROOT_PASSWORD"]; v != "" {
			c.Password = v
		} else if v := env["MYSQL_PASSWORD"]; v != "" && env["MYSQL_USER"] != "" {
			c.Password = v
			c.Username = env["MYSQL_USER"]
		}
	}
	c.Version, c.Databases = probeContainer(ctx, *c)
}

// containerEnv parses the container's environment into a map.
func containerEnv(ctx context.Context, name string) map[string]string {
	cctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	res, err := executil.Run(cctx, "docker",
		[]string{"inspect", "--format", "{{json .Config.Env}}", name}, nil, nil)
	if err != nil {
		return map[string]string{}
	}
	list, err := parseEnvJSON(res.Stdout)
	if err != nil {
		return map[string]string{}
	}
	return envMap(list)
}

// parseEnvJSON decodes the `{{json .Config.Env}}` payload from docker inspect.
func parseEnvJSON(stdout string) ([]string, error) {
	var list []string
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &list); err != nil {
		return nil, err
	}
	return list, nil
}

// envMap turns KEY=VALUE entries into a map. Values may contain '=' (base64
// passwords do), so only the first separator counts; entries without a key are
// dropped instead of producing an empty name.
func envMap(list []string) map[string]string {
	out := make(map[string]string, len(list))
	for _, kv := range list {
		if i := strings.IndexByte(kv, '='); i > 0 {
			out[kv[:i]] = kv[i+1:]
		}
	}
	return out
}

// probeContainer asks the server for its version and databases through
// `docker exec`, using credentials discovered from the environment.
func probeContainer(ctx context.Context, c Container) (version string, databases []string) {
	cctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	switch c.Engine {
	case models.EngineMySQL:
		args := []string{"exec", "-e", "MYSQL_PWD=" + c.Password, c.Name,
			"mysql", "-u" + c.Username, "-N", "-B", "-e", "SELECT VERSION(); SHOW DATABASES;"}
		res, err := executil.Run(cctx, "docker", args, nil, nil)
		if err != nil {
			return "", nil
		}
		lines := nonEmptyLines(res.Stdout)
		if len(lines) > 0 {
			version = lines[0]
			databases = filterSystemDatabases(lines[1:], models.EngineMySQL)
		}
	case models.EnginePostgres:
		args := []string{"exec", "-e", "PGPASSWORD=" + c.Password, c.Name,
			"psql", "-U", c.Username, "-d", "postgres", "-At", "-c",
			"SELECT version(); SELECT datname FROM pg_database WHERE datistemplate = false;"}
		res, err := executil.Run(cctx, "docker", args, nil, nil)
		if err != nil {
			return "", nil
		}
		lines := nonEmptyLines(res.Stdout)
		if len(lines) > 0 {
			version = compactVersion(lines[0])
			databases = filterSystemDatabases(lines[1:], models.EnginePostgres)
		}
	}
	return version, databases
}

var versionPrefix = regexp.MustCompile(`(?i)^(?:postgresql|mysql|mariadb)\s+(?:ver\s+)?([0-9][0-9.]*)`)

func compactVersion(raw string) string {
	raw = strings.TrimSpace(raw)
	if m := versionPrefix.FindStringSubmatch(raw); len(m) == 2 {
		return m[1]
	}
	if i := strings.IndexByte(raw, ' '); i > 0 {
		first := raw[:i]
		if len(first) < 32 {
			return first
		}
	}
	return raw
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func filterSystemDatabases(names []string, engine models.Engine) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		lower := strings.ToLower(n)
		switch engine {
		case models.EngineMySQL:
			if lower == "information_schema" || lower == "performance_schema" ||
				lower == "mysql" || lower == "sys" {
				continue
			}
		case models.EnginePostgres:
			if lower == "template0" || lower == "template1" {
				continue
			}
		}
		out = append(out, n)
	}
	return out
}

// engineFromImage guesses the engine from an image name or command line.
func engineFromImage(s string) models.Engine {
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "mariadb"):
		return models.EngineMySQL
	case strings.Contains(lower, "mysql"), strings.Contains(lower, "percona"):
		return models.EngineMySQL
	case strings.Contains(lower, "postgres"), strings.Contains(lower, "postgis"),
		strings.Contains(lower, "pgvector"), strings.Contains(lower, "timescale"):
		return models.EnginePostgres
	}
	return ""
}

func healthFromStatus(status string) string {
	lower := strings.ToLower(status)
	// "unhealthy" contains "healthy"; check the negative form first.
	switch {
	case strings.Contains(lower, "unhealthy"):
		return "unhealthy"
	case strings.Contains(lower, "healthy"):
		return "healthy"
	case strings.Contains(lower, "up"):
		return "running"
	}
	return "unknown"
}

// pickPorts chooses the host/container port pair for an engine.
func pickPorts(ports string, engine models.Engine) (containerPort, hostPort int) {
	target := 3306
	if engine == models.EnginePostgres {
		target = 5432
	}
	fallbackContainer, fallbackHost := target, 0
	for _, token := range strings.Split(ports, ",") {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		if m := linkPattern.FindStringSubmatch(token); len(m) == 3 {
			host, _ := strconv.Atoi(m[1])
			ctr, _ := strconv.Atoi(m[2])
			if ctr == target {
				return ctr, host
			}
			// Keep the first published pair, but prefer a standard database port
			// over a side-channel one (MySQL X protocol publishes 33060 too).
			if fallbackHost == 0 {
				fallbackContainer, fallbackHost = ctr, host
			} else if !isDatabasePort(fallbackContainer) && isDatabasePort(ctr) {
				fallbackContainer, fallbackHost = ctr, host
			}
		} else if m := publishedRe.FindStringSubmatch(token); len(m) == 2 {
			ctr, _ := strconv.Atoi(m[1])
			if ctr == target {
				return ctr, 0
			}
		}
	}
	return fallbackContainer, fallbackHost
}

// isDatabasePort reports whether the container port is a common engine default.
func isDatabasePort(port int) bool {
	return port == 3306 || port == 5432 || port == 5433
}
