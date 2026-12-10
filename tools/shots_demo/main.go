// Command shots_demo builds a THROWAWAY SQLite database plus an isolated Epoch
// data dir for screenshots. It exists so UI capture can mutate a disposable
// engine instead of a real MySQL server. Development tool, never shipped.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"epoch/internal/config"
	"epoch/internal/engine"
	"epoch/internal/models"
	"epoch/internal/store"
)

func main() {
	root := os.Getenv("EPOCH_DATA_DIR")
	if root == "" {
		fatal("EPOCH_DATA_DIR must be set")
	}
	dbFile := filepath.Join(root, "demo-shop.sqlite")
	must("clean", os.MkdirAll(root, 0o755))
	_ = os.Remove(dbFile)

	seedDatabase(dbFile)

	password, err := config.Encrypt("")
	must("encrypt", err)
	st, err := store.Open(filepath.Join(root, "epoch.db"))
	must("open store", err)
	defer st.Close()

	conn, err := st.SaveConnection(models.ConnectionConfig{
		Name:       "demo-shop",
		Engine:     models.EngineSQLite,
		SourceType: models.SourceLocal,
		FilePath:   dbFile,
	}, password)
	must("save connection", err)
	if _, err := st.EnsureDefaultBranch(conn.ID); err != nil {
		must("branch", err)
	}

	eng := engine.New(st)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	first, err := eng.CreateSnapshot(ctx, conn.ID, "Baseline before pricing rework")
	must("snapshot 1", err)
	fmt.Printf("snapshot %s: %d tables, %d rows\n", first.ShortID, first.TableCount, first.RowCount)

	time.Sleep(1200 * time.Millisecond)
	mutateDatabase(dbFile)

	second, err := eng.CreateSnapshot(ctx, conn.ID, "Apply voucher rules and restock")
	must("snapshot 2", err)
	fmt.Printf("snapshot %s: %d tables, %d rows\n", second.ShortID, second.TableCount, second.RowCount)

	if _, err := st.CreateBranch(conn.ID, "experiment/reporting", first.ID); err != nil {
		must("branch", err)
	}
	fmt.Println("seeded", root)
}

func seedDatabase(path string) {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	must("open sqlite", err)
	defer db.Close()
	_, err = db.Exec(`
		CREATE TABLE customers (
			id INTEGER PRIMARY KEY, name TEXT NOT NULL, email TEXT,
			loyalty_points INTEGER NOT NULL DEFAULT 0, created_at TEXT
		);
		CREATE TABLE products (
			id INTEGER PRIMARY KEY, sku TEXT NOT NULL, name TEXT NOT NULL,
			category_id INTEGER REFERENCES categories(id), price_cents INTEGER NOT NULL,
			stock INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE categories (
			id INTEGER PRIMARY KEY, name TEXT NOT NULL, slug TEXT NOT NULL
		);
		CREATE TABLE orders (
			id INTEGER PRIMARY KEY, customer_id INTEGER NOT NULL REFERENCES customers(id),
			status TEXT NOT NULL, total_cents INTEGER NOT NULL, placed_at TEXT
		);
		CREATE TABLE order_items (
			id INTEGER PRIMARY KEY, order_id INTEGER NOT NULL REFERENCES orders(id),
			product_id INTEGER NOT NULL REFERENCES products(id), quantity INTEGER NOT NULL,
			unit_cents INTEGER NOT NULL
		);
		CREATE TABLE vouchers (
			id INTEGER PRIMARY KEY, code TEXT NOT NULL, percent_off INTEGER NOT NULL,
			expires_at TEXT
		);
		CREATE TABLE audit_log (
			id INTEGER PRIMARY KEY, actor TEXT, action TEXT, at TEXT
		);
		CREATE INDEX idx_orders_customer ON orders(customer_id);
		CREATE INDEX idx_items_order ON order_items(order_id);

		INSERT INTO categories (id, name, slug) VALUES
			(1,'Hardware','hardware'),(2,'Software','software'),
			(3,'Accessories','accessories'),(4,'Services','services');

		INSERT INTO customers (id, name, email, loyalty_points, created_at) VALUES
			(1,'Rina Wijaya','rina@example.com',120,'2026-01-04'),
			(2,'Budi Santoso','budi@example.com',40,'2026-01-11'),
			(3,'Sari Dewi','sari@example.com',310,'2026-02-02'),
			(4,'Agus Pratama','agus@example.com',15,'2026-02-19'),
			(5,'Maya Putri','maya@example.com',260,'2026-03-08'),
			(6,'Dimas Nugroho','dimas@example.com',0,'2026-03-27');

		INSERT INTO products (id, sku, name, category_id, price_cents, stock) VALUES
			(1,'HW-100','Mechanical Keyboard',1,890000,24),
			(2,'HW-101','27" Monitor',1,2450000,8),
			(3,'HW-102','USB-C Dock',1,1290000,15),
			(4,'SW-200','Epoch Pro License',2,450000,999),
			(5,'AC-300','Braided Cable',3,89000,120),
			(6,'AC-301','Laptop Sleeve',3,215000,42),
			(7,'SV-400','Onsite Setup',4,750000,5);

		INSERT INTO orders (id, customer_id, status, total_cents, placed_at) VALUES
			(1,1,'paid',1134000,'2026-03-02'),
			(2,2,'paid',89000,'2026-03-05'),
			(3,3,'pending',2450000,'2026-03-09'),
			(4,1,'paid',430000,'2026-03-12'),
			(5,5,'refunded',890000,'2026-03-15'),
			(6,4,'paid',215000,'2026-03-18');

		INSERT INTO order_items (id, order_id, product_id, quantity, unit_cents) VALUES
			(1,1,1,1,890000),(2,1,6,2,215000),(3,2,5,1,89000),
			(4,3,2,1,2450000),(5,4,6,2,215000),(6,5,1,1,890000),(7,6,6,1,215000);

		INSERT INTO vouchers (id, code, percent_off, expires_at) VALUES
			(1,'LAUNCH10',10,'2026-04-01'),(2,'LOYAL20',20,'2026-05-01');

		INSERT INTO audit_log (id, actor, action, at) VALUES
			(1,'system','seed','2026-03-01T08:00:00Z'),
			(2,'rina','login','2026-03-02T09:12:00Z');
	`)
	must("seed sqlite", err)
}

// mutateDatabase produces schema + row changes for the diff screenshot:
// 1 added table, 1 dropped table, 1 added column, 2 column changes,
// 1 removed index, plus row adds/edits/deletes.
func mutateDatabase(path string) {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	must("open sqlite", err)
	defer db.Close()
	_, err = db.Exec(`
		DROP TABLE vouchers;
		DROP INDEX idx_orders_customer;
		CREATE TABLE price_history (
			id INTEGER PRIMARY KEY, product_id INTEGER NOT NULL REFERENCES products(id),
			old_cents INTEGER NOT NULL, new_cents INTEGER NOT NULL, changed_at TEXT
		);
		ALTER TABLE products ADD COLUMN reorder_level INTEGER NOT NULL DEFAULT 5;
		ALTER TABLE products ADD COLUMN supplier_code TEXT;
		ALTER TABLE customers ADD COLUMN marketing_opt_in INTEGER NOT NULL DEFAULT 0;

		INSERT INTO customers (id, name, email, loyalty_points, created_at, marketing_opt_in) VALUES
			(7,'Nadia Kusuma','nadia@example.com',50,'2026-03-30',1),
			(8,'Yoga Saputra','yoga@example.com',0,'2026-03-31',0);

		UPDATE products SET price_cents = 2590000, stock = 6 WHERE id = 2;
		UPDATE products SET price_cents = 79000 WHERE id = 5;
		UPDATE customers SET loyalty_points = 290 WHERE id = 5;

		DELETE FROM products WHERE id = 7;
		DELETE FROM order_items WHERE id = 4;

		INSERT INTO orders (id, customer_id, status, total_cents, placed_at) VALUES
			(7,7,'paid',1358000,'2026-03-30'),(8,8,'pending',88000,'2026-03-31');
		INSERT INTO order_items (id, order_id, product_id, quantity, unit_cents) VALUES
			(8,7,3,1,1290000),(9,7,5,2,79000),(10,8,5,1,79000);
		INSERT INTO price_history (id, product_id, old_cents, new_cents, changed_at) VALUES
			(1,2,2450000,2590000,'2026-03-30'),(2,5,89000,79000,'2026-03-30');
		INSERT INTO audit_log (id, actor, action, at) VALUES
			(3,'yoga','signup','2026-03-31T10:00:00Z');
		INSERT INTO categories (id, name, slug) VALUES (5,'Bundles','bundles');
		UPDATE order_items SET quantity = 3 WHERE id = 2;
	`)
	must("mutate sqlite", err)
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func must(what string, err error) {
	if err != nil {
		fatal(what + ": " + err.Error())
	}
}
