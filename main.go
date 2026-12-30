package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"fmt"
	_ "github.com/mattn/go-sqlite3"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type Job struct {
	ID                                     int64
	Path, Name, Dest, State, File, Message string
	Here                                   bool
	Size, Done, Total, Start, End          int64
	Parts                                  []string
	password                               string
	cancel                                 context.CancelFunc
}

var db *sql.DB
var mu sync.Mutex
var jobs []*Job
var wake = make(chan bool, 1)

func signal() {
	select {
	case wake <- true:
	default:
	}
}
func (j *Job) save() {
	b, _ := json.Marshal(j)
	if _, e := db.Exec("insert or replace into jobs values(?,?)", j.ID, b); e != nil {
		log.Fatal(e)
	}
}
func worker() {
	for range wake {
		for {
			mu.Lock()
			var j *Job
			for _, a := range jobs {
				if a.State == "Queued" {
					j = a
					break
				}
			}
			if j == nil {
				mu.Unlock()
				break
			}
			ctx, c := context.WithTimeout(context.Background(), 48*time.Hour)
			j.cancel = c
			j.State = "Inspecting"
			j.Start = time.Now().UnixMilli()
			j.save()
			mu.Unlock()
			err := extract(ctx, j)
			mu.Lock()
			j.End = time.Now().UnixMilli()
			j.State = "Completed"
			if err != nil {
				j.State = "Failed"
				j.Message = err.Error()
				if err == locked {
					j.State = "Waiting for password"
				}
				if ctx.Err() == context.Canceled {
					j.State = "Cancelled"
					j.Message = ""
				}
			}
			c()
			j.cancel = nil
			j.password = ""
			j.save()
			mu.Unlock()
		}
	}
}
func initQueue(file string) {
	var e error
	db, e = sql.Open("sqlite3", file+"?_journal_mode=WAL&_synchronous=FULL")
	if e != nil {
		log.Fatal(e)
	}
	if _, e = db.Exec("create table if not exists jobs(id integer primary key,data blob)"); e != nil {
		log.Fatal(e)
	}
	rows, e := db.Query("select data from jobs order by id")
	if e != nil {
		log.Fatal(e)
	}
	for rows.Next() {
		var b []byte
		j := new(Job)
		if rows.Scan(&b) != nil || json.Unmarshal(b, j) != nil {
			log.Fatal("invalid queue")
		}
		jobs = append(jobs, j)
	}
	if e = rows.Err(); e != nil {
		log.Fatal(e)
	}
	rows.Close()
	for _, j := range jobs {
		if j.End == 0 && j.State != "Queued" {
			j.State = "Interrupted"
			j.End = time.Now().UnixMilli()
			j.save()
		}
	}
	go worker()
	signal()
}

var sessions = map[string]time.Time{}
var failures []time.Time
var secret string

func api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	fail := func(code int) { http.Error(w, http.StatusText(code), code) }
	if r.Header.Get("X-Extractarr") != "1" {
		fail(403)
		return
	}
	send := func(v any) { json.NewEncoder(w).Encode(v) }
	var q struct {
		Path, Name, Password string
		Here                 bool
		ID                   int64
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&q) != nil || strings.ContainsAny(q.Password, "\r\n\x00") {
		fail(400)
		return
	}
	mu.Lock()
	defer mu.Unlock()
	now := time.Now()
	for t, end := range sessions {
		if end.Before(now) {
			delete(sessions, t)
		}
	}
	if r.URL.Path == "/api/login" {
		for len(failures) > 0 && now.Sub(failures[0]) > time.Minute {
			failures = failures[1:]
		}
		if len(failures) >= 10 {
			fail(429)
			return
		}
		if subtle.ConstantTimeCompare([]byte(secret), []byte(q.Password)) != 1 {
			failures = append(failures, now)
			fail(401)
			return
		}
		t := fmt.Sprintf("%x", rand.Text())
		sessions[t] = now.Add(12 * time.Hour)
		http.SetCookie(w, &http.Cookie{Name: "session", Value: t, Path: "/", HttpOnly: true, Secure: os.Getenv("ALLOW_HTTP") != "true", SameSite: http.SameSiteStrictMode})
		send(true)
		return
	}
	cookie, e := r.Cookie("session")
	if e != nil || sessions[cookie.Value].IsZero() {
		fail(401)
		return
	}
	switch r.URL.Path {
	case "/api/logout":
		delete(sessions, cookie.Value)
		send(true)
	case "/api/jobs":
		data, _ := json.Marshal(jobs)
		mu.Unlock()
		defer mu.Lock()
		w.Write(data)
	case "/api/files":
		mu.Unlock()
		defer mu.Lock()
		if q.Path == "" {
			var list []*Entry
			for _, p := range roots {
				list = append(list, &Entry{Name: p, Dir: true})
			}
			send(map[string]any{"items": list})
			return
		}
		f, e := directory(q.Path)
		if e != nil {
			fail(400)
			return
		}
		defer f.Close()
		ls, e := browse(f)
		if e != nil {
			fail(400)
			return
		}
		send(map[string]any{"items": ls, "free": free(f)})
	case "/api/add":
		if !safe(q.Name) {
			fail(400)
			return
		}
		f, e := directory(q.Path)
		if e != nil {
			fail(400)
			return
		}
		f.Close()
		j := &Job{ID: time.Now().UnixMicro(), Path: q.Path, Name: q.Name, Here: q.Here, password: q.Password, State: "Queued", Dest: q.Path}
		if !q.Here {
			b, x, _, _ := identify(q.Name)
			if x == "" || !safe(b) {
				fail(400)
				return
			}
			j.Dest += "/" + b
		}
		jobs = append(jobs, j)
		j.save()
		signal()
		send(j.ID)
	case "/api/control":
		for _, j := range jobs {
			if j.ID != q.ID {
				continue
			}
			if q.Name == "cancel" {
				if j.State == "Publishing" {
					fail(409)
					return
				}
				if j.cancel != nil {
					j.cancel()
				} else if j.State == "Queued" || j.State == "Waiting for password" {
					j.State = "Cancelled"
					j.password = ""
					j.End = now.UnixMilli()
					j.save()
				}
			} else if q.Name == "retry" && j.End != 0 && j.State != "Completed" {
				j.State = "Queued"
				j.Start = 0
				j.End = 0
				j.Done = 0
				j.Total = 0
				j.File = ""
				j.Message = ""
				j.password = q.Password
				j.save()
				signal()
			} else {
				fail(409)
				return
			}
			send(true)
			return
		}
		fail(404)
	default:
		fail(404)
	}
}

// Each stream is bounded by the server write timeout. EventSource reconnects
// with the session cookie and receives a fresh snapshot.
func events(w http.ResponseWriter, r *http.Request) {
	cookie, e := r.Cookie("session")
	if e != nil {
		http.Error(w, "Unauthorized", 401)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("Cache-Control", "no-store")
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		mu.Lock()
		valid := sessions[cookie.Value].After(time.Now())
		data, _ := json.Marshal(jobs)
		mu.Unlock()
		if !valid {
			return
		}
		if _, e = fmt.Fprintf(w, "retry: 1000\ndata: %s\n\n", data); e != nil {
			return
		}
		if http.NewResponseController(w).Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "health" {
		resp, e := http.Get("http://127.0.0.1:8080/health")
		if e != nil || resp.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	secret = os.Getenv("ADMIN_PASSWORD")
	os.Unsetenv("ADMIN_PASSWORD")
	if len(secret) < 12 {
		log.Fatal("ADMIN_PASSWORD requires 12+ characters")
	}
	roots = strings.Split(os.Getenv("ROOTS"), ",")
	for _, p := range roots {
		if strings.HasPrefix(p, "/config/") || !strings.HasPrefix(p, "/") || p == "/" || strings.HasSuffix(p, "/") || strings.Contains(p, "..") || p == "/config" {
			log.Fatal("invalid root")
		}
		f, e := os.Open(p)
		if e != nil {
			log.Fatal(e)
		}
		f.Close()
	}
	initQueue("/config/jobs.db")
	http.HandleFunc("GET /api/events", events)
	http.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	http.Handle("POST /api/", http.NewCrossOriginProtection().Handler(http.HandlerFunc(api)))
	http.Handle("/", http.FileServer(http.Dir("/app/dist")))
	s := &http.Server{Addr: ":8080", ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
		http.DefaultServeMux.ServeHTTP(w, r)
	})}
	log.Fatal(s.ListenAndServe())
}
