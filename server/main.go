// Web-counter: сервер з двома ендпоінтами /inc та /count.
// Режими зберігання: mem (атомарний лічильник у памʼяті) і disk (файл + fsync).
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof" // профілювання: /debug/pprof/profile?seconds=N
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Counter interface {
	Inc() (int64, error)
	Get() (int64, error)
	Reset() error
}

// ---------- in-memory ----------

type memCounter struct{ v atomic.Int64 }

func (c *memCounter) Inc() (int64, error) { return c.v.Add(1), nil }
func (c *memCounter) Get() (int64, error) { return c.v.Load(), nil }
func (c *memCounter) Reset() error        { c.v.Store(0); return nil }

// ---------- disk ----------

// Значення зберігається у файлі як десяткове число фіксованої ширини (20 символів),
// тому кожен запис перезаписує рівно ті самі байти (без truncate).
const width = 20

type diskCounter struct {
	mu sync.Mutex // read-modify-write має бути атомарним => немає lost-update
	f  *os.File
}

func newDiskCounter(path string) (*diskCounter, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	c := &diskCounter{f: f}
	if st, _ := f.Stat(); st.Size() < width {
		if err := c.write(0); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (c *diskCounter) read() (int64, error) {
	buf := make([]byte, width)
	if _, err := c.f.ReadAt(buf, 0); err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(buf)), 10, 64)
}

func (c *diskCounter) write(v int64) error {
	s := fmt.Sprintf("%0*d", width, v)
	if _, err := c.f.WriteAt([]byte(s), 0); err != nil {
		return err
	}
	return c.f.Sync() // fsync: гарантовано на диску, а не в page cache
}

func (c *diskCounter) Inc() (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, err := c.read()
	if err != nil {
		return 0, err
	}
	v++
	return v, c.write(v)
}

func (c *diskCounter) Get() (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.read()
}

func (c *diskCounter) Reset() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.write(0)
}

func main() {
	mode := flag.String("mode", "mem", "mem | disk")
	addr := flag.String("addr", ":8080", "адреса сервера")
	file := flag.String("file", "counter.dat", "файл лічильника (режим disk)")
	flag.Parse()

	var c Counter
	switch *mode {
	case "mem":
		c = &memCounter{}
	case "disk":
		dc, err := newDiskCounter(*file)
		if err != nil {
			log.Fatal(err)
		}
		c = dc
	default:
		log.Fatalf("невідомий режим %q", *mode)
	}

	mux := http.DefaultServeMux // там вже зареєстровані /debug/pprof/*
	mux.HandleFunc("/inc", func(w http.ResponseWriter, r *http.Request) {
		if _, err := c.Inc(); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/count", func(w http.ResponseWriter, r *http.Request) {
		v, err := c.Get()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		fmt.Fprintf(w, "%d\n", v)
	})
	// службовий ендпоінт для скидання між експериментами
	mux.HandleFunc("/reset", func(w http.ResponseWriter, r *http.Request) {
		if err := c.Reset(); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Write([]byte("ok\n"))
	})

	mux.HandleFunc("/debug/wallprof", wallProfile)

	log.Printf("mode=%s listening on %s", *mode, *addr)
	// net/http обслуговує кожне зʼєднання в окремій горутині (багатопоточність)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

// wallProfile — простий wall-clock профайлер (off-CPU + on-CPU).
// CPU-профіль Go не бачить час очікування fsync (потік заблокований, CPU не споживає),
// тому кожні 10 мс знімаємо стеки всіх горутин, що виконують наш обробник, і
// віддаємо їх у "folded" форматі для flamegraph.pl.
func wallProfile(w http.ResponseWriter, r *http.Request) {
	sec, _ := strconv.Atoi(r.URL.Query().Get("seconds"))
	if sec <= 0 {
		sec = 10
	}
	folded := map[string]int{}
	buf := make([]byte, 1<<22)
	end := time.Now().Add(time.Duration(sec) * time.Second)
	for time.Now().Before(end) {
		n := runtime.Stack(buf, true)
		for _, g := range strings.Split(string(buf[:n]), "\n\n") {
			lines := strings.Split(g, "\n")
			var frames []string
			for i := 1; i < len(lines); i++ { // lines[0] = "goroutine N [state]:"
				l := lines[i]
				if strings.HasPrefix(l, "\t") || l == "" || strings.HasPrefix(l, "created by") {
					continue
				}
				if k := strings.LastIndex(l, "("); k > 0 {
					l = l[:k]
				}
				frames = append(frames, l)
			}
			joined := strings.Join(frames, ";")
			// беремо лише горутини, що обробляють /inc або /count
			if !strings.Contains(joined, "main.main.func") {
				continue
			}
			// стек у Go йде від листка до кореня — розвертаємо
			for i, j := 0, len(frames)-1; i < j; i, j = i+1, j-1 {
				frames[i], frames[j] = frames[j], frames[i]
			}
			folded[strings.Join(frames, ";")]++
		}
		time.Sleep(10 * time.Millisecond)
	}
	keys := make([]string, 0, len(folded))
	for k := range folded {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(w, "%s %d\n", k, folded[k])
	}
}
