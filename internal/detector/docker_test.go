package detector

import (
	"reflect"
	"testing"

	"epoch/internal/models"
)

func TestPickPorts(t *testing.T) {
	tests := []struct {
		name          string
		ports         string
		engine        models.Engine
		wantContainer int
		wantHost      int
	}{
		{
			name:          "published mysql on the standard container port",
			ports:         "0.0.0.0:3307->3306/tcp",
			engine:        models.EngineMySQL,
			wantContainer: 3306,
			wantHost:      3307,
		},
		{
			name:          "mysql with several published ports keeps the engine port",
			ports:         "33060/tcp, 0.0.0.0:3307->3306/tcp",
			engine:        models.EngineMySQL,
			wantContainer: 3306,
			wantHost:      3307,
		},
		{
			name:          "ipv6 style host prefix",
			ports:         ":::3306->3306/tcp",
			engine:        models.EngineMySQL,
			wantContainer: 3306,
			wantHost:      3306,
		},
		{
			name:          "postgres default port",
			ports:         "0.0.0.0:5432->5432/tcp",
			engine:        models.EnginePostgres,
			wantContainer: 5432,
			wantHost:      5432,
		},
		{
			name:          "postgres on a non standard container port falls back",
			ports:         "0.0.0.0:15432->6432/tcp",
			engine:        models.EnginePostgres,
			wantContainer: 6432,
			wantHost:      15432,
		},
		{
			name:          "container without a published host port",
			ports:         "3306/tcp",
			engine:        models.EngineMySQL,
			wantContainer: 3306,
			wantHost:      0,
		},
		{
			name:          "no port mapping at all",
			ports:         "",
			engine:        models.EngineMySQL,
			wantContainer: 3306,
			wantHost:      0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			container, host := pickPorts(tc.ports, tc.engine)
			if container != tc.wantContainer || host != tc.wantHost {
				t.Fatalf("pickPorts(%q, %q) = (%d, %d), want (%d, %d)",
					tc.ports, tc.engine, container, host, tc.wantContainer, tc.wantHost)
			}
		})
	}
}

func TestEngineFromImage(t *testing.T) {
	tests := []struct {
		input string
		want  models.Engine
	}{
		{"mysql:8.0", models.EngineMySQL},
		{"mariadb:10.11", models.EngineMySQL},
		{"percona:8.0", models.EngineMySQL},
		{"postgres:15", models.EnginePostgres},
		{"postgis/postgis:16-3.4", models.EnginePostgres},
		{"pgvector/pgvector:pg16", models.EnginePostgres},
		{"timescale/timescaledb:latest-pg16", models.EnginePostgres},
		{"mysqld --default-authentication-plugin=mysql_native_password", models.EngineMySQL},
		{"docker-db-web", ""},
		{"adminer", ""},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			if got := engineFromImage(tc.input); got != tc.want {
				t.Fatalf("engineFromImage(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestParseEnvJSON(t *testing.T) {
	stdout := `["MYSQL_ROOT_PASSWORD=root","MYSQL_DATABASE=inventaris_aset_db","MYSQL_PASSWORD=c2VjcmV0==","EMPTY=","NO_KEY"]`
	list, err := parseEnvJSON(stdout)
	if err != nil {
		t.Fatalf("parseEnvJSON: %v", err)
	}
	got := envMap(list)
	want := map[string]string{
		"MYSQL_ROOT_PASSWORD": "root",
		"MYSQL_DATABASE":      "inventaris_aset_db",
		"MYSQL_PASSWORD":      "c2VjcmV0==",
		"EMPTY":               "",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("envMap = %#v, want %#v", got, want)
	}
}

func TestParseEnvJSONRejectsGarbage(t *testing.T) {
	for _, input := range []string{"", "not json", `{"a":"b"}`, `[1,2]`} {
		if _, err := parseEnvJSON(input); err == nil {
			t.Fatalf("parseEnvJSON(%q) accepted malformed input", input)
		}
	}
}

func TestFilterSystemDatabases(t *testing.T) {
	mysql := filterSystemDatabases(
		[]string{"information_schema", "performance_schema", "mysql", "sys", "inventaris_aset_db"},
		models.EngineMySQL,
	)
	if !reflect.DeepEqual(mysql, []string{"inventaris_aset_db"}) {
		t.Fatalf("mysql filtering = %v", mysql)
	}

	pg := filterSystemDatabases([]string{"template0", "template1", "postgres_db"}, models.EnginePostgres)
	if !reflect.DeepEqual(pg, []string{"postgres_db"}) {
		t.Fatalf("postgres filtering = %v", pg)
	}
}

func TestCompactVersion(t *testing.T) {
	tests := map[string]string{
		"8.0.43": "8.0.43",
		"PostgreSQL 15.4 (Debian 15.4-2.pgdg120+1)":   "15.4",
		"mysql  Ver 8.0.36 for Linux on x86_64":       "8.0.36",
		"MariaDB 10.11.6-MariaDB-1:10.11.6+maria~ubu": "10.11.6",
	}
	for input, want := range tests {
		if got := compactVersion(input); got != want {
			t.Fatalf("compactVersion(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestHealthFromStatus(t *testing.T) {
	tests := map[string]string{
		"Up 5 hours (healthy)":     "healthy",
		"Up 2 minutes (unhealthy)": "unhealthy",
		"Up 5 hours":               "running",
		"Exited (0) 2 hours ago":   "unknown",
	}
	for input, want := range tests {
		if got := healthFromStatus(input); got != want {
			t.Fatalf("healthFromStatus(%q) = %q, want %q", input, got, want)
		}
	}
}
