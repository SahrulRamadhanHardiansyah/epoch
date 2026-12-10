package engine

import (
	"strings"
	"testing"

	"epoch/internal/models"
)

func containArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

func mysqlConn(source models.SourceType, container string) models.Connection {
	return models.Connection{
		Engine:          models.EngineMySQL,
		SourceType:      source,
		Host:            "127.0.0.1",
		Port:            3307,
		Username:        "root",
		Database:        "inventaris_aset_db",
		DockerContainer: container,
	}
}

func TestMySQLDumpSpecUsesDockerExec(t *testing.T) {
	spec, err := dumpSpecFor(mysqlConn(models.SourceDocker, "mysql_db"), "root")
	if err != nil {
		t.Fatalf("dumpSpecFor: %v", err)
	}
	if spec.program != "docker" {
		t.Fatalf("program = %q, want docker", spec.program)
	}
	if len(spec.args) < 4 || spec.args[0] != "exec" {
		t.Fatalf("args should start with exec: %v", spec.args)
	}
	if !containArg(spec.args, "MYSQL_PWD=root") {
		t.Fatalf("password is not passed through the environment flag: %v", spec.args)
	}
	if !containArg(spec.args, "mysql_db") {
		t.Fatalf("container name missing from args: %v", spec.args)
	}
	for _, flag := range []string{"--single-transaction", "--skip-lock-tables", "--hex-blob"} {
		if !containArg(spec.args, flag) {
			t.Fatalf("expected %s in args: %v", flag, spec.args)
		}
	}
	if spec.args[len(spec.args)-1] != "inventaris_aset_db" {
		t.Fatalf("database must be the last argument, got %q", spec.args[len(spec.args)-1])
	}
	// docker exec path must not leak the password into argv as --password=...
	for _, arg := range spec.args {
		if strings.HasPrefix(arg, "--password=") {
			t.Fatalf("plaintext password leaked into argv: %v", spec.args)
		}
	}
}

func TestMySQLDumpSpecRequiresContainerName(t *testing.T) {
	if _, err := dumpSpecFor(mysqlConn(models.SourceDocker, ""), "root"); err == nil {
		t.Fatal("expected an error when the docker container name is missing")
	}
}

func TestPostgresDumpSpecUsesDockerExec(t *testing.T) {
	conn := models.Connection{
		Engine:          models.EnginePostgres,
		SourceType:      models.SourceDocker,
		Host:            "127.0.0.1",
		Port:            5432,
		Username:        "postgres",
		Database:        "postgres_db",
		DockerContainer: "postgres",
	}
	spec, err := dumpSpecFor(conn, "root")
	if err != nil {
		t.Fatalf("dumpSpecFor: %v", err)
	}
	if spec.program != "docker" || !containArg(spec.args, "PGPASSWORD=root") {
		t.Fatalf("unexpected postgres docker spec: %+v", spec)
	}
	if !containArg(spec.args, "--no-owner") {
		t.Fatalf("expected --no-owner in args: %v", spec.args)
	}
}

func TestDumpSpecRejectsUnsupportedEngine(t *testing.T) {
	if _, err := dumpSpecFor(models.Connection{Engine: models.EngineSQLite, FilePath: "x.db"}, ""); err == nil {
		t.Fatal("sqlite should not go through the client-binary dump path")
	}
}

func TestDumpSpecLocalMySQLWithoutBinaryExplainsTheFix(t *testing.T) {
	spec, err := dumpSpecFor(mysqlConn(models.SourceLocal, ""), "root")
	if err != nil {
		// No client tools on PATH: the message must tell the user what to install.
		if !strings.Contains(err.Error(), "mysqldump") ||
			!strings.Contains(err.Error(), "docker exec") {
			t.Fatalf("missing-binary error is not actionable: %v", err)
		}
		return
	}
	if spec.program == "docker" {
		t.Fatalf("local connection should not use docker: %+v", spec)
	}
	if !containArg(spec.args, "--host=127.0.0.1") || !containArg(spec.args, "--port=3307") {
		t.Fatalf("local spec is missing host/port: %v", spec.args)
	}
	if spec.env["MYSQL_PWD"] != "root" {
		t.Fatalf("password not passed via environment: %+v", spec.env)
	}
}
