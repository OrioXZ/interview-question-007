package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type queueReply struct {
	Number   string    `json:"queue_number"`
	IssuedAt time.Time `json:"issued_at"`
	Error    string    `json:"error"`
}

func openQueueTestServer(t *testing.T, dbPath string) (*httptest.Server, *gorm.DB, func()) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	migration := filepath.Join("..", "..", "migrations", "010_queue.sql")
	sql, err := os.ReadFile(migration)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(string(sql)).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	RegisterQueueRoutes(router, db)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return server, db, func() {
		server.Close()
		if err := sqlDB.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func callQueue(server *httptest.Server, endpoint string) (int, queueReply, error) {
	method := http.MethodPost
	if endpoint == "current" {
		method = http.MethodGet
	}
	req, err := http.NewRequest(method, server.URL+"/queue/"+endpoint, nil)
	if err != nil {
		return 0, queueReply{}, err
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		return 0, queueReply{}, err
	}
	defer resp.Body.Close()
	var reply queueReply
	err = json.NewDecoder(resp.Body).Decode(&reply)
	return resp.StatusCode, reply, err
}

func expectQueue(t *testing.T, server *httptest.Server, endpoint string, status int, number string) queueReply {
	t.Helper()
	code, reply, err := callQueue(server, endpoint)
	if err != nil || code != status || reply.Number != number {
		t.Fatalf("%s: HTTP %d, reply %+v, err %v; want HTTP %d, queue %q", endpoint, code, reply, err, status, number)
	}
	if code >= 400 && (reply.Error == "" || !reply.IssuedAt.IsZero()) {
		t.Fatalf("%s: expected an error response without an issue time, got %+v", endpoint, reply)
	}
	if number == "00" && !reply.IssuedAt.IsZero() {
		t.Fatalf("%s: empty queue has an issue time: %v", endpoint, reply.IssuedAt)
	}
	return reply
}

func TestQueueProgressionAndPersistence(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "queue.db")
	server, _, closeServer := openQueueTestServer(t, dbPath)
	expectQueue(t, server, "current", 200, "00")
	var lastIssuedAt time.Time
	for i := 0; i < 260; i++ {
		number := fmt.Sprintf("%c%d", 'A'+i/10, i%10)
		before := time.Now().UTC().Truncate(time.Second)
		reply := expectQueue(t, server, "next", 200, number)
		if reply.IssuedAt.Before(before) || reply.IssuedAt.After(time.Now().UTC()) {
			t.Fatalf("invalid issue time for %s: %v", number, reply.IssuedAt)
		}
		lastIssuedAt = reply.IssuedAt
	}
	expectQueue(t, server, "next", 400, "")
	if reply := expectQueue(t, server, "current", 200, "Z9"); !reply.IssuedAt.Equal(lastIssuedAt) {
		t.Fatalf("current issue time = %v, want %v", reply.IssuedAt, lastIssuedAt)
	}
	closeServer()

	server, _, _ = openQueueTestServer(t, dbPath)
	if reply := expectQueue(t, server, "current", 200, "Z9"); !reply.IssuedAt.Equal(lastIssuedAt) {
		t.Fatalf("issue time after reopening database = %v, want %v", reply.IssuedAt, lastIssuedAt)
	}
	expectQueue(t, server, "clear", 200, "00")
	expectQueue(t, server, "current", 200, "00")
	expectQueue(t, server, "next", 200, "A0")
	t.Log("00 → A0 → A1, A9 → B0, Z8 → Z9, full queue, database reopen, and clear → 00 → A0 passed")
}

func TestQueueExistingIssueTime(t *testing.T) {
	server, db, _ := openQueueTestServer(t, filepath.Join(t.TempDir(), "queue.db"))
	if err := db.Exec("INSERT OR REPLACE INTO queue_state (id, current_number, updated_at) VALUES (1, ?, ?)",
		"A4", "2026-12-02 18:30:00").Error; err != nil {
		t.Fatal(err)
	}
	reply := expectQueue(t, server, "current", 200, "A4")
	want := time.Date(2026, time.December, 2, 18, 30, 0, 0, time.UTC)
	if !reply.IssuedAt.Equal(want) {
		t.Fatalf("existing issue time = %v, want %v", reply.IssuedAt, want)
	}
}

func TestQueueConcurrentNext(t *testing.T) {
	for range 2 {
		server, _, _ := openQueueTestServer(t, filepath.Join(t.TempDir(), "queue.db"))
		expectQueue(t, server, "current", 200, "00")

		type result struct {
			status int
			reply  queueReply
			err    error
		}
		start := make(chan struct{})
		results := make(chan result, 100)
		for range 100 {
			go func() {
				<-start
				status, reply, err := callQueue(server, "next")
				results <- result{status, reply, err}
			}()
		}
		close(start)

		seen := make(map[string]bool, 100)
		for range 100 {
			got := <-results
			number := got.reply.Number
			if got.err != nil || got.status != 200 || seen[number] || got.reply.IssuedAt.IsZero() {
				t.Errorf("unexpected issue response: %+v", got)
			}
			seen[number] = true
		}
		for i := range 100 {
			number := fmt.Sprintf("%c%d", 'A'+i/10, i%10)
			if !seen[number] {
				t.Errorf("missing queue %s", number)
			}
		}
		expectQueue(t, server, "current", 200, "J9")
		t.Log("100 concurrent POSTs; expected A0–J9 exactly once and current J9")
	}
}

func TestQueueConcurrentNextAndClear(t *testing.T) {
	server, db, _ := openQueueTestServer(t, filepath.Join(t.TempDir(), "queue.db"))
	for range 20 {
		if err := db.Exec("UPDATE queue_state SET current_number = 'A5' WHERE id = 1").Error; err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		start := make(chan struct{})
		var next, cleared queueReply
		var nextCode, clearCode int
		var nextErr, clearErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			nextCode, next, nextErr = callQueue(server, "next")
		}()
		go func() {
			defer wg.Done()
			<-start
			clearCode, cleared, clearErr = callQueue(server, "clear")
		}()
		close(start)
		wg.Wait()
		if nextErr != nil || clearErr != nil || nextCode != 200 || clearCode != 200 || cleared.Number != "00" {
			t.Fatalf("next HTTP %d %+v %v; clear HTTP %d %+v %v", nextCode, next, nextErr, clearCode, cleared, clearErr)
		}
		status, current, err := callQueue(server, "current")
		if err != nil || status != 200 {
			t.Fatalf("current HTTP %d: %v", status, err)
		}
		if !(next.Number == "A6" && current.Number == "00") &&
			!(next.Number == "A0" && current.Number == "A0") {
			t.Fatalf("outcome does not match either commit order: next %q, current %q", next.Number, current.Number)
		}
	}
	t.Log("20 concurrent next/clear pairs matched a serial commit order")
}

func TestQueueDatabaseErrors(t *testing.T) {
	server, db, _ := openQueueTestServer(t, filepath.Join(t.TempDir(), "queue.db"))
	expectQueue(t, server, "next", 200, "A0")
	if err := db.Exec(`CREATE TRIGGER reject_queue_update BEFORE UPDATE ON queue_state
		BEGIN SELECT RAISE(ABORT, 'test update failure'); END;`).Error; err != nil {
		t.Fatal(err)
	}
	expectQueue(t, server, "next", 500, "")
	expectQueue(t, server, "clear", 500, "")
	expectQueue(t, server, "current", 200, "A0")
	if err := db.Exec("DROP TABLE queue_state").Error; err != nil {
		t.Fatal(err)
	}
	expectQueue(t, server, "current", 500, "")
	t.Log("failed reads and writes returned HTTP 500; failed writes preserved the queue")
}
