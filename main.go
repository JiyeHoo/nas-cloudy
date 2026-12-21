package main

import (
	"compress/gzip"
	"context"
	"encoding/binary"

	"embed"

	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"syscall"
	"time"
)

//go:embed web/*.html web/*.js web/*.png web/vendor
var website embed.FS

//go:embed web/cloudy.wasm.gz
var wasmGzip string

func main() {
	host := flag.String("host", "127.0.0.1", "loopback address")
	port := flag.Int("port", 3146, "HTTP port")
	mount := flag.String("mount", "/", "Relay mount prefix")
	home := flag.String("home", "", "private directory for NetEase sessions")
	workspace := flag.String("workspace", "", "NAS application data directory")
	preview := flag.Bool("preview-storage", false, "allow an explicitly selected local preview workspace on the system disk")
	source := flag.String("source", "", "path to the corresponding source archive")
	flag.Parse()
	if ip := net.ParseIP(*host); ip == nil || !ip.IsLoopback() || *port < 1 || *port > 65535 {
		log.Fatal("服务必须绑定本机回环地址与有效端口")
	}
	if *home == "" || *workspace == "" {
		log.Fatal("请指定 --home 私有配置目录和 --workspace 授权数据目录")
	}
	prefix := strings.TrimSuffix(*mount, "/")
	if prefix != "" && (!strings.HasPrefix(prefix, "/") || path.Clean(prefix) != prefix || strings.ContainsAny(prefix, "?#%\\")) {
		log.Fatal("挂载路径无效")
	}
	if runtime.GOOS == "linux" && !*preview {
		service, err := lockNASService(fmt.Sprintf("@nas-cloudy.service.uid-%d", os.Geteuid()))
		if err != nil {
			log.Fatal(err)
		}
		defer service.Close()
	}
	if err := os.MkdirAll(*home, 0700); err != nil {
		log.Fatal(err)
	}
	instance, err := lockInstance(*home)
	if err != nil {
		log.Fatal(err)
	}
	defer instance.Close()
	if *source == "" {
		exe, err := os.Executable()
		if err != nil {
			log.Fatal(err)
		}
		*source = filepath.Join(filepath.Dir(exe), "source.tar.gz")
	}
	music, err := NewMusicAPI(*home, prefix+"/")
	if err != nil {
		log.Fatal(err)
	}
	files, err := openLibrary(*workspace, *home, prefix+"/", *preview)
	if err != nil {
		log.Fatal(err)
	}
	if files.root != nil {
		defer files.root.Close()
	}
	mux := http.NewServeMux()
	music.Mount(mux)
	files.routes(mux, music.OpenDownload)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "ok") })
	mux.HandleFunc("GET /source.tar.gz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="nas-cloudy-source.tar.gz"`)
		http.ServeFile(w, r, *source)
	})
	assets, err := fs.Sub(website, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/api/", http.NotFoundHandler())
	mux.HandleFunc("GET /cloudy.wasm", browserProgram)
	mux.Handle("/", http.FileServerFS(assets))
	var handler http.Handler = mux
	if prefix != "" {
		mounted := http.NewServeMux()
		mounted.Handle(prefix+"/", http.StripPrefix(prefix, mux))
		handler = mounted
	}
	server := &http.Server{Addr: net.JoinHostPort(*host, strconv.Itoa(*port)), Handler: sameOrigin(handler), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		grace, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = server.Shutdown(grace)
	}()
	log.Printf("Cloudy 已启动 http://%s%s/", server.Addr, prefix)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// The private home stays with an installation across port changes and upgrades.
// Lock its inode so path aliases identify the same instance. The kernel releases
// the lock when the service exits, including after a crash.
func lockInstance(home string) (*os.File, error) {
	dir, err := os.Open(home)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		dir.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New("Cloudy 已在此应用目录运行")
		}
		return nil, fmt.Errorf("无法锁定 Cloudy 应用目录: %w", err)
	}
	return dir, nil
}

// Linux releases the abstract socket name when its owner exits. It is shared
// across Relay app IDs and ports in this NAS container, without a stale PID
// file or a second TCP port to reserve.
func lockNASService(name string) (*net.UnixConn, error) {
	addr := &net.UnixAddr{Name: name, Net: "unixgram"}
	conn, err := net.ListenUnixgram(addr.Net, addr)
	if errors.Is(err, syscall.EADDRINUSE) {
		return nil, errors.New("此 NAS 已有 Cloudy 服务在运行")
	}
	if err != nil {
		return nil, fmt.Errorf("无法锁定 NAS 上的 Cloudy 服务: %w", err)
	}
	return conn, nil
}

func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			origin := r.Header.Get("Origin")
			parsed, err := url.Parse(origin)
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" || (origin != "" && (err != nil || !strings.EqualFold(parsed.Host, r.Host))) {
				http.Error(w, "请求来源无效", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Browsers normally request gzip. Older clients can read the same program
// as an uncompressed stream without retaining the full module in NAS RAM.
func browserProgram(w http.ResponseWriter, r *http.Request) {
	trailer := []byte(wasmGzip[len(wasmGzip)-8:])
	size := binary.LittleEndian.Uint32(trailer[4:])
	etag := fmt.Sprintf("W/\"%x\"", trailer)
	w.Header().Set("Content-Type", "application/wasm")
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Vary", "Accept-Encoding")
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	for _, coding := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		if strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			http.ServeContent(w, r, "cloudy.wasm", time.Time{}, strings.NewReader(wasmGzip))
			return
		}
	}
	w.Header().Set("Content-Length", strconv.FormatUint(uint64(size), 10))
	if r.Method == http.MethodHead {
		return
	}
	reader, err := gzip.NewReader(strings.NewReader(wasmGzip))
	if err != nil {
		http.Error(w, "播放器程序无法解压", 500)
		return
	}
	defer reader.Close()
	_, _ = io.Copy(w, reader)
}
