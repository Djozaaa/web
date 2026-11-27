// Клієнт-навантажувач: N клієнтів одночасно роблять по M викликів /inc.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

func get(c *http.Client, url string) string {
	resp, err := c.Get(url)
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		log.Fatalf("%s -> %d %s", url, resp.StatusCode, b)
	}
	return strings.TrimSpace(string(b))
}

func main() {
	base := flag.String("url", "http://localhost:8080", "базова адреса")
	clients := flag.Int("clients", 1, "кількість одночасних клієнтів")
	n := flag.Int("n", 10000, "кількість викликів /inc на клієнта")
	flag.Parse()

	tr := &http.Transport{MaxIdleConnsPerHost: *clients, MaxConnsPerHost: *clients}
	hc := &http.Client{Transport: tr}

	get(hc, *base+"/reset")

	var ready, done sync.WaitGroup
	start := make(chan struct{})
	ready.Add(*clients)
	done.Add(*clients)
	for i := 0; i < *clients; i++ {
		go func() {
			defer done.Done()
			cl := &http.Client{Transport: tr}
			ready.Done()
			<-start // всі клієнти стартують одночасно
			for j := 0; j < *n; j++ {
				get(cl, *base+"/inc")
			}
		}()
	}
	ready.Wait()
	t0 := time.Now()
	close(start)
	done.Wait()
	el := time.Since(t0).Seconds()

	total := *clients * *n
	final, _ := strconv.Atoi(get(hc, *base+"/count"))
	status := "OK"
	if final != total {
		status = "LOST UPDATE!"
	}
	// формат: clients total seconds rps final status
	fmt.Printf("%d\t%d\t%.3f\t%.0f\t%d\t%s\n", *clients, total, el, float64(total)/el, final, status)
	if final != total {
		os.Exit(1)
	}
}
