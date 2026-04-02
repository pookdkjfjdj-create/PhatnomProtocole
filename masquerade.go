package protocol

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
)

// Masquerade проверяет первые байты соединения.
// Если это наш GOST-клиент — передаёт управление handleGOST.
// Если обычный HTTPS браузер — проксирует на настоящий сайт (masqueradeHost).
// Таким образом DPI видит реальный веб-сервер.

type PeekConn struct {
	net.Conn
	reader *bufio.Reader
}

func NewPeekConn(conn net.Conn) *PeekConn {
	return &PeekConn{
		Conn:   conn,
		reader: bufio.NewReader(conn),
	}
}

func (p *PeekConn) Read(b []byte) (int, error) {
	return p.reader.Read(b)
}

// Peek читает первый байт не потребляя его
func (p *PeekConn) PeekByte() (byte, error) {
	b, err := p.reader.Peek(1)
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

// Dispatcher решает что делать с соединением
func Dispatcher(
	conn net.Conn,
	expectedUUID [16]byte,
	masqueradeHost string,
	handleGOST func(net.Conn, [16]byte),
) {
	pc := NewPeekConn(conn)

	// Первый байт нашего протокола всегда 0x01 (версия).
	// HTTP-запросы начинаются с ASCII букв (G, P, H и т.д. >= 0x41).
	// TLS ClientHello начинается с 0x16.
	// Это позволяет различить их.
	first, err := pc.PeekByte()
	if err != nil {
		conn.Close()
		return
	}

	switch first {
	case 0x01:
		// наш протокол
		handleGOST(pc, expectedUUID)

	default:
		// всё остальное — пересылаем на masquerade сайт
		if masqueradeHost != "" {
			forwardToMasquerade(pc, masqueradeHost)
		} else {
			// возвращаем минимальный HTTP 200 чтобы не выглядеть подозрительно
			conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n"))
			conn.Close()
		}
	}
}

// forwardToMasquerade проксирует соединение на настоящий веб-сайт.
// DPI видит реальный TLS-сайт, ничего подозрительного.
func forwardToMasquerade(conn net.Conn, host string) {
	defer conn.Close()

	// Читаем HTTP-запрос
	req, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return
	}

	// Подключаемся к настоящему сайту
	target, err := url.Parse(fmt.Sprintf("https://%s", host))
	if err != nil {
		return
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: false},
		DialContext: func(ctx interface{ Done() <-chan struct{} }, network, addr string) (net.Conn, error) {
			return net.Dial(network, addr)
		},
	}

	// Простой ResponseWriter-обёртка поверх net.Conn
	rw := &connResponseWriter{conn: conn}
	req.URL.Host = host
	req.URL.Scheme = "https"
	req.Host = host

	proxy.ServeHTTP(rw, req)
}

// connResponseWriter — минимальный http.ResponseWriter поверх net.Conn
type connResponseWriter struct {
	conn    net.Conn
	headers http.Header
	written bool
}

func (w *connResponseWriter) Header() http.Header {
	if w.headers == nil {
		w.headers = make(http.Header)
	}
	return w.headers
}

func (w *connResponseWriter) WriteHeader(code int) {
	if w.written {
		return
	}
	w.written = true
	fmt.Fprintf(w.conn, "HTTP/1.1 %d %s\r\n", code, http.StatusText(code))
	w.headers.Write(w.conn)
	fmt.Fprint(w.conn, "\r\n")
}

func (w *connResponseWriter) Write(b []byte) (int, error) {
	if !w.written {
		w.WriteHeader(http.StatusOK)
	}
	return w.conn.Write(b)
}

// Flush — заглушка для совместимости с некоторыми прокси
func (w *connResponseWriter) Flush() {}

var _ io.Writer = (*connResponseWriter)(nil)
